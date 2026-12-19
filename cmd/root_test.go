package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
