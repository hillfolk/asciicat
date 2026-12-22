package cmd

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/hillfolk/asciicat/internal/i18n"
)

func TestChooseLang(t *testing.T) {
	ko := func(k string) string { return map[string]string{"LANG": "ko_KR.UTF-8"}[k] }
	none := func() string { return "" }
	for _, tc := range []struct {
		args []string
		want i18n.Lang
		bad  string
	}{
		{nil, i18n.Ko, ""},
		{[]string{"--lang", "en"}, i18n.En, ""},
		{[]string{"--lang=en", "."}, i18n.En, ""},
		{[]string{"term", "--lang", "en"}, i18n.En, ""},
		{[]string{"--lang"}, i18n.Ko, ""}, // cobra reports the missing value
		{[]string{"--lang", "fr"}, i18n.Ko, "fr"},
		{[]string{"--", "--lang", "en"}, i18n.Ko, ""},
	} {
		got, bad := chooseLang(tc.args, ko, none)
		assert.Equal(t, tc.want, got, "%v", tc.args)
		assert.Equal(t, tc.bad, bad, "%v", tc.args)
	}
}

func TestLocalizeTranslatesHelp(t *testing.T) {
	use, short, long := rootCmd.Use, rootCmd.Short, rootCmd.Long
	usage := rootCmd.Flags().Lookup("no-mouse").Usage
	langUsage := rootCmd.PersistentFlags().Lookup("lang").Usage
	i18n.Set(i18n.En)
	t.Cleanup(func() {
		i18n.Set(i18n.Ko)
		rootCmd.Use, rootCmd.Short, rootCmd.Long = use, short, long
		rootCmd.Flags().Lookup("no-mouse").Usage = usage
		rootCmd.PersistentFlags().Lookup("lang").Usage = langUsage
		rootCmd.SetOut(nil)
	})
	localize(rootCmd)

	var out bytes.Buffer
	rootCmd.SetOut(&out)
	assert.NoError(t, rootCmd.Help())
	help := out.String()
	assert.Contains(t, help, "asciicat [path]")
	assert.Contains(t, help, "turn mouse input off")
	assert.Contains(t, help, "display language: ko or en")
	for _, r := range help {
		assert.False(t, r >= 0xAC00 && r <= 0xD7A3, "Korean left in the English help:\n%s", help)
	}
}
