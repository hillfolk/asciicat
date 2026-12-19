package code

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/hillfolk/asciicat/internal/gitinfo"
)

func TestTitlesShowTruncation(t *testing.T) {
	e := newEnv(t)
	e.info.StatusTruncated = true
	e.info.CommitsTruncated = true
	e.info.TrackedTruncated = true
	e.load(t)
	assert.Contains(t, e.view(120, 20), "브랜치 (4)", "branches are never capped")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "변경 파일 (5+)")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "커밋 (2+)")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "파일 (3+)")

	e2 := newEnv(t)
	e2.load(t)
	e2.press(t, "l")
	assert.Contains(t, e2.view(120, 20), "변경 파일 (5)")
	assert.NotContains(t, e2.view(120, 20), "(5+)")
}

func TestCodeTabGatherOptions(t *testing.T) {
	assert.Equal(t, gitinfo.Options{MaxCommits: 50, MaxStatus: 50, MaxTracked: 2000, SkipLangs: true, SkipWorktrees: true}, gatherOptions)
}
