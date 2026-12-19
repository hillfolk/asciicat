package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/hillfolk/asciicat/internal/gh"
)

func TestRootSubcommands(t *testing.T) {
	names := map[string]bool{}
	for _, c := range rootCmd.Commands() {
		names[c.Name()] = true
	}
	assert.True(t, names["term"])
	assert.True(t, names["version"])
	assert.False(t, names["run"])
	assert.False(t, names["db"])
}

func TestPreflightMessageShowsDetail(t *testing.T) {
	assert.Equal(t, gh.ProblemNoAuth.Message(), preflightMessage(gh.ProblemNoAuth, ""))
	assert.Equal(t, gh.ProblemNoAuth.Message()+"\n  error connecting to api.github.com",
		preflightMessage(gh.ProblemNoAuth, "error connecting to api.github.com"))
}
