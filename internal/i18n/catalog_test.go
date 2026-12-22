package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func hasHangul(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	return false
}

// i18nCall reports the i18n function n calls, "" when it is another call.
func i18nCall(n ast.Node) string {
	call, ok := n.(*ast.CallExpr)
	if !ok {
		return ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "i18n" {
		return ""
	}
	return sel.Sel.Name
}

// TestEverySourceMessageIsTranslated walks the non-test source: a Korean
// string literal inside a function must be handed straight to this package,
// and every Korean literal must have an English entry. Package-level tables
// hold the Korean keys and are translated where they are read.
func TestEverySourceMessageIsTranslated(t *testing.T) {
	root := filepath.Join("..", "..")
	seen := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == "i18n" || n == "bin" || n == "dist" || (strings.HasPrefix(n, ".") && n != "..") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		require.NoError(t, err)
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, n)
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || !hasHangul(lit.Value) {
				return true
			}
			seen++
			ko, err := strconv.Unquote(lit.Value)
			require.NoError(t, err)
			at := fset.Position(lit.Pos()).String()
			fn := i18nCall(stack[len(stack)-2])
			inFunc := false
			for _, s := range stack {
				switch s.(type) {
				case *ast.FuncDecl, *ast.FuncLit:
					inFunc = true
				}
			}
			if inFunc && fn == "" {
				t.Errorf("%s: %q is not passed to i18n", at, ko)
			}
			if _, ok := en[ko]; !ok {
				t.Errorf("%s: no English text for %q", at, ko)
			}
			return true
		})
		return nil
	})
	require.NoError(t, err)
	assert.Greater(t, seen, 200, "the walk found the source")
}

var verbRe = regexp.MustCompile(`%(\[\d+\])?[-+# 0]*\d*(\.\d+)?[a-zA-Z%]`)

// verbs lists the format verbs of s by argument, so "%[2]s %[1]d" and
// "%d %s" compare equal.
func verbs(s string) []string {
	var out []string
	next := 1
	for _, m := range verbRe.FindAllStringSubmatch(s, -1) {
		v := m[0]
		if v == "%%" {
			continue
		}
		arg := next
		if m[1] != "" {
			arg, _ = strconv.Atoi(strings.Trim(m[1], "[]"))
		}
		next = arg + 1
		out = append(out, strconv.Itoa(arg)+v[len(v)-1:])
	}
	sort.Strings(out)
	return out
}

func TestTranslationsKeepTheFormatVerbs(t *testing.T) {
	for ko, text := range en {
		_, key, ok := strings.Cut(ko, "|")
		if !ok || !hasHangul(key) {
			key = ko
		}
		assert.Equal(t, verbs(key), verbs(text), "%q -> %q", ko, text)
		assert.NotEmpty(t, text, ko)
		assert.False(t, hasHangul(text), "%q is still Korean: %q", ko, text)
		assert.Equal(t, strings.Count(key, "\n"), strings.Count(text, "\n"), "line count of %q", ko)
	}
}

func TestLookup(t *testing.T) {
	t.Cleanup(func() { Set(Ko) })
	sentinel := Err("준비 중입니다")

	assert.Equal(t, "브랜치", T("브랜치"))
	assert.Equal(t, "준비 중입니다", sentinel.Error())

	Set(En)
	assert.Equal(t, "Branches", T("브랜치"))
	assert.Equal(t, "branch", TC("hint", "브랜치"))
	assert.Equal(t, "Files", TC("hint", "파일"), "no context entry: the plain one")
	assert.Equal(t, "Pushed main", F("%s 를 push 했습니다", "main"))
	assert.Equal(t, "Still preparing", sentinel.Error(), "a sentinel made earlier follows the language")
	assert.Equal(t, "번역 없는 문구", T("번역 없는 문구"), "an unknown message stays as written")
}

func TestParse(t *testing.T) {
	for in, want := range map[string]Lang{"ko": Ko, "KO": Ko, "ko_KR.UTF-8": Ko, "ko-KR": Ko, "en": En, "en_US.UTF-8": En, "en-GB": En, " english ": En} {
		got, ok := Parse(in)
		assert.True(t, ok, in)
		assert.Equal(t, want, got, in)
	}
	for _, in := range []string{"", "C", "POSIX", "ja_JP.UTF-8", "fr", "korea-town"} {
		_, ok := Parse(in)
		assert.False(t, ok, in)
	}
}

func TestFromEnv(t *testing.T) {
	env := func(kv ...string) func(string) string {
		m := map[string]string{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return func(k string) string { return m[k] }
	}
	sys := func(s string) func() string { return func() string { return s } }

	assert.Equal(t, En, FromEnv(env(), sys("")), "nothing known")
	assert.Equal(t, Ko, FromEnv(env("LANG", "ko_KR.UTF-8"), sys("")))
	assert.Equal(t, En, FromEnv(env("LANG", "en_US.UTF-8"), sys("")))
	assert.Equal(t, Ko, FromEnv(env("LANG", "en_US.UTF-8"), sys("ko-KR")), "an English LANG on a Korean system")
	assert.Equal(t, En, FromEnv(env("LANG", "en_US.UTF-8"), sys("ja-JP")))
	assert.Equal(t, En, FromEnv(env("LC_ALL", "en_US.UTF-8", "LANG", "ko_KR.UTF-8"), sys("")), "LC_ALL decides before LANG")
	assert.Equal(t, En, FromEnv(env(EnvLang, "en", "LANG", "ko_KR.UTF-8"), sys("ko-KR")), "ASCIICAT_LANG wins")
	assert.Equal(t, Ko, FromEnv(env(EnvLang, "ko", "LANG", "en_US.UTF-8"), sys("")))
	assert.Equal(t, Ko, FromEnv(env(EnvLang, "klingon", "LANG", "ko_KR.UTF-8"), sys("")), "an unknown ASCIICAT_LANG is ignored")
	assert.Equal(t, Ko, FromEnv(env("LANG", "ko_KR.UTF-8"), nil))
}

func TestFirstAppleLanguage(t *testing.T) {
	assert.Equal(t, "ko-KR", firstAppleLanguage("(\n    \"ko-KR\",\n    \"en-US\"\n)\n"))
	assert.Equal(t, "en", firstAppleLanguage("(en)"))
	assert.Equal(t, "zh-Hans-CN", firstAppleLanguage("(\"zh-Hans-CN\")"))
	assert.Equal(t, "", firstAppleLanguage(""))
}
