package code

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// allMerged is a `git branch --merged` answer that covers every fixture
// branch: feat/x, the worktree branches wt and lk, and the protected ones.
const allMerged = "main\ndevelop\nwt\nlk\nfeat/x\n"

func menuFor(t *testing.T, e *env) kit.ConfirmRequest {
	t.Helper()
	req, ok := find[kit.ConfirmRequest](e.press(t, "b"))
	require.True(t, ok, "b opens the bulk menu")
	return req
}

func TestBulkMenuListsWhatCanBeCleaned(t *testing.T) {
	e := cleanupEnv(t, allMerged)
	req := menuFor(t, e)
	require.Len(t, req.Choices, 3)
	assert.Equal(t, "머지된 브랜치 2개 삭제", req.Choices[0])
	assert.Equal(t, "머지된 워크트리 1개 제거", req.Choices[1])
	assert.Equal(t, "폴더 없는 워크트리 기록 1개 정리", req.Choices[2])
	assert.Equal(t, "제거한 워크트리의 브랜치도 삭제", req.Toggle)
	assert.Contains(t, req.Prompt, "feat/x, squashed")
	assert.Contains(t, req.Prompt, "/other/wt")
	assert.NotContains(t, req.Prompt, "/locked/wt", "a locked worktree is left alone")
	assert.NotContains(t, req.Prompt, "develop")
	assert.Equal(t, e.t.Name(), req.Tab)
	assert.Zero(t, e.count("branch -d")+e.count("branch -D")+e.count("worktree remove")+e.count("worktree prune"))
}

func TestBulkMenuWorksFromAnySection(t *testing.T) {
	e := cleanupEnv(t, allMerged)
	e.press(t, "l")
	assert.Len(t, menuFor(t, e).Choices, 3)
}

func TestBulkMenuDeletesMergedBranches(t *testing.T) {
	e := cleanupEnv(t, allMerged)
	req := menuFor(t, e)
	before := e.count("for-each-ref")
	text, err := statusOf(drain(t, e.t, req.Run(0, false)))
	require.NoError(t, err)
	assert.Contains(t, text, "성공 2")
	assert.Equal(t, 1, e.count("branch -d -- feat/x"))
	assert.Equal(t, 1, e.count("branch -D -- squashed"))
	assert.Zero(t, e.count("worktree remove"))
	assert.Greater(t, e.count("for-each-ref"), before, "the lists reload")
	assert.False(t, e.t.bulk.Running())
}

func TestBulkMenuRemovesMergedWorktrees(t *testing.T) {
	e := cleanupEnv(t, allMerged)
	req := menuFor(t, e)
	text, err := statusOf(drain(t, e.t, req.Run(1, false)))
	require.NoError(t, err)
	assert.Contains(t, text, "성공 1")
	assert.Equal(t, 1, e.count("worktree remove -- /other/wt"))
	assert.Equal(t, 1, e.count("worktree remove"))
	assert.Zero(t, e.count("branch -d")+e.count("branch -D"), "the branch stays unless asked")
}

func TestBulkMenuRemovesWorktreesWithTheirBranches(t *testing.T) {
	e := cleanupEnv(t, allMerged)
	req := menuFor(t, e)
	_, err := statusOf(drain(t, e.t, req.Run(1, true)))
	require.NoError(t, err)
	assert.Equal(t, 1, e.count("worktree remove -- /other/wt"))
	assert.Equal(t, 1, e.count("branch -d -- wt"))
}

func TestBulkMenuKeepsTheBranchWhenTheWorktreeStays(t *testing.T) {
	e := cleanupEnv(t, allMerged)
	old := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "worktree remove") {
			return "", &cmdErr{"fatal: '/other/wt' contains modified or untracked files, use --force to delete it"}
		}
		return old(call)
	})
	req := menuFor(t, e)
	text, err := statusOf(drain(t, e.t, req.Run(1, true)))
	assert.Contains(t, text, "실패 1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "modified or untracked")
	assert.Zero(t, e.count("branch -d")+e.count("branch -D"), "git refused the worktree, so its branch is kept")
}

func TestBulkMenuPrunesStaleRecords(t *testing.T) {
	e := cleanupEnv(t, allMerged)
	req := menuFor(t, e)
	text, err := statusOf(drain(t, e.t, req.Run(2, false)))
	require.NoError(t, err)
	assert.Contains(t, text, "1개")
	assert.Equal(t, 1, e.count("worktree prune"))
}

func TestBulkMenuOffersOnlyWhatExists(t *testing.T) {
	e := cleanupEnv(t, "main\n") // nothing merged by git; "squashed" still is by its PR
	req := menuFor(t, e)
	assert.Equal(t, []string{"머지된 브랜치 1개 삭제", "폴더 없는 워크트리 기록 1개 정리"}, req.Choices)
	assert.Empty(t, req.Toggle, "no worktree to remove, so no branch checkbox")
	_, err := statusOf(drain(t, e.t, req.Run(1, false)))
	require.NoError(t, err)
	assert.Equal(t, 1, e.count("worktree prune"), "the second choice is the prune, not the worktree removal")
	assert.Zero(t, e.count("worktree remove"))
}

func TestBulkMenuWithNothingToClean(t *testing.T) {
	e := newEnv(t) // no worktree list, no merged answer
	e.load(t)
	msgs := e.press(t, "b")
	_, asked := find[kit.ConfirmRequest](msgs)
	assert.False(t, asked)
	text, err := statusOf(msgs)
	require.NoError(t, err)
	assert.Equal(t, "정리할 것이 없습니다", text)
}

func TestBulkMenuWaitsForARunningBulk(t *testing.T) {
	e := cleanupEnv(t, allMerged)
	e.t.bulk.Begin()
	msgs := e.press(t, "b")
	_, asked := find[kit.ConfirmRequest](msgs)
	assert.False(t, asked)
	_, err := statusOf(msgs)
	assert.True(t, errors.Is(err, kit.ErrBulkRunning))
}

type cmdErr struct{ s string }

func (e *cmdErr) Error() string { return e.s }
