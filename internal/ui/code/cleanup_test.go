package code

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

const worktreeOut = "worktree d\nHEAD 1111111111\nbranch refs/heads/main\n\n" +
	"worktree /other/wt\nHEAD 2222222222\nbranch refs/heads/wt\n\n" +
	"worktree /locked/wt\nHEAD 3333333333\nbranch refs/heads/lk\nlocked\n\n" +
	"worktree /gone/wt\nHEAD 4444444444\ndetached\nprunable gone\n"

// cleanupEnv answers the cleanup-related git calls on top of the default fixture.
func cleanupEnv(t *testing.T, merged string) *env {
	t.Helper()
	e := newEnv(t)
	old := e.reply
	e.setReply(func(call string) (string, error) {
		switch {
		case strings.Contains(call, "worktree list"):
			return worktreeOut, nil
		case strings.Contains(call, "symbolic-ref"):
			return "origin/main\n", nil
		case strings.Contains(call, "branch --merged"):
			return merged, nil
		case strings.Contains(call, "show-ref --heads"):
			return "aaa111 refs/heads/main\nbbb222 refs/heads/feat/x\nccc333 refs/heads/squashed\nddd444 refs/heads/moved\n", nil
		case strings.Contains(call, "pr list --state merged"):
			return `[{"headRefName":"squashed","headRefOid":"ccc333"},{"headRefName":"moved","headRefOid":"old000"}]`, nil
		case strings.Contains(call, "for-each-ref"):
			return refs() + "refs/heads/squashed" + us + "" + us + " " + us + "" + us + "s\n" + "refs/heads/moved" + us + "" + us + " " + us + "" + us + "m\n" + "refs/heads/develop" + us + "" + us + " " + us + "" + us + "d\n", nil
		case strings.Contains(call, "branch -d"), strings.Contains(call, "branch -D"):
			return "Deleted branch x (was abc1234).\n", nil
		}
		return old(call)
	})
	e.load(t)
	return e
}

// confirm runs the confirmation found in msgs as if the user answered yes.
func (e *env) confirm(t *testing.T, msgs []tea.Msg) []tea.Msg {
	t.Helper()
	req, ok := find[kit.ConfirmRequest](msgs)
	require.True(t, ok, "a confirmation is asked first")
	return drain(t, e.t, req.Run(0, false))
}

func statusOf(msgs []tea.Msg) (text string, err error) {
	for _, m := range msgs {
		if s, ok := m.(kit.StatusMsg); ok {
			text, err = s.Text, s.Err
		}
	}
	return text, err
}

func (e *env) selectWorktree(t *testing.T, path string) {
	t.Helper()
	drain(t, e.t, e.t.setSection(secWorktree)) // a fresh list: the cursor starts at the top
	for i := 0; i < len(e.t.worktrees); i++ {
		if r, ok := e.t.list.Selected(); ok && r.ID == path {
			return
		}
		e.press(t, "j")
	}
	t.Fatalf("worktree %s not found", path)
}

func TestDeleteBranchAsksThenDeletesAndReloads(t *testing.T) {
	e := cleanupEnv(t, "")
	e.selectBranch(t, "feat/x")
	msgs := e.press(t, "d")
	assert.Zero(t, e.count("branch -d"), "nothing is deleted before the confirmation")
	req, _ := find[kit.ConfirmRequest](msgs)
	assert.Contains(t, req.Prompt, "feat/x")
	assert.Equal(t, tabName, req.Tab)

	before := e.count("for-each-ref")
	text, err := statusOf(e.confirm(t, msgs))
	require.NoError(t, err)
	assert.Contains(t, text, "abc1234", "the deleted tip is reported so the branch can be restored")
	assert.Equal(t, 1, e.count("branch -d -- feat/x"))
	assert.Greater(t, e.count("for-each-ref"), before, "the list reloads")
}

func TestForceDeleteUsesCapitalD(t *testing.T) {
	e := cleanupEnv(t, "")
	e.selectBranch(t, "feat/x")
	msgs := e.press(t, "D")
	req, _ := find[kit.ConfirmRequest](msgs)
	assert.Contains(t, req.Prompt, "강제")
	e.confirm(t, msgs)
	assert.Equal(t, 1, e.count("branch -D -- feat/x"))
}

func TestDeleteRefusedForCurrentRemoteAndWorktreeBranch(t *testing.T) {
	e := cleanupEnv(t, "")
	for _, name := range []string{"main", "wt", "origin/only-remote"} {
		e.selectBranch(t, name)
		for _, k := range []string{"d", "D"} {
			msgs := e.press(t, k)
			_, asked := find[kit.ConfirmRequest](msgs)
			assert.False(t, asked, "%s %s", k, name)
			_, err := statusOf(msgs)
			assert.Error(t, err, "%s %s", k, name)
		}
	}
	assert.Zero(t, e.count("branch -d")+e.count("branch -D"))
}

func TestDeleteFailureIsShown(t *testing.T) {
	e := cleanupEnv(t, "")
	old := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "branch -d") {
			return "", &cmdrun.Error{Stderr: "error: the branch 'feat/x' is not fully merged\nhint: x", Cause: errors.New("exit 1")}
		}
		return old(call)
	})
	e.selectBranch(t, "feat/x")
	_, err := statusOf(e.confirm(t, e.press(t, "d")))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not fully merged")
}

func TestMergedBranchesAreLabelled(t *testing.T) {
	// merged by git: the base, a protected name, one held by a worktree, an
	// unknown name and one real candidate.
	e := cleanupEnv(t, "main\ndevelop\nwt\nghost\nfeat/x\n")
	kinds := map[string]mergedKind{}
	for _, b := range e.t.branches {
		kinds[b.Name] = e.t.merged.kind(b)
	}
	assert.Equal(t, mergedByGit, kinds["feat/x"])
	assert.Equal(t, mergedByPR, kinds["squashed"], "tip equals the merged pull request's head")
	assert.Equal(t, notMerged, kinds["moved"], "the branch moved on after its pull request merged")
	assert.Equal(t, notMerged, kinds["main"])
	assert.Equal(t, notMerged, kinds["develop"])
	assert.Equal(t, notMerged, kinds["wt"])
	v := e.view(140, 20)
	assert.Contains(t, v, "PR 머지됨")
	assert.Contains(t, v, "머지됨")
}

func TestCleanupMarksMergedThenBulkDeletes(t *testing.T) {
	e := cleanupEnv(t, "main\ndevelop\nwt\nfeat/x\n")
	msgs := e.press(t, "c")
	_, asked := find[kit.ConfirmRequest](msgs)
	assert.False(t, asked, "c only selects")
	assert.Zero(t, e.count("branch -d")+e.count("branch -D"))
	var marked []string
	for _, r := range e.t.list.Marked() {
		marked = append(marked, r.ID)
	}
	assert.ElementsMatch(t, []string{"feat/x", "squashed"}, marked)

	msgs = e.press(t, "d")
	req, ok := find[kit.ConfirmRequest](msgs)
	require.True(t, ok)
	assert.Contains(t, req.Prompt, "2건")
	assert.Contains(t, req.Prompt, "feat/x")
	assert.Contains(t, req.Prompt, "squashed")
	assert.Zero(t, e.count("branch -d")+e.count("branch -D"), "nothing is deleted before the confirmation")

	before := e.count("for-each-ref")
	text, err := statusOf(e.confirm(t, msgs))
	require.NoError(t, err)
	assert.Contains(t, text, "성공 2")
	assert.Equal(t, 1, e.count("branch -d -- feat/x"), "merged by git: the safe delete")
	assert.Equal(t, 1, e.count("branch -D -- squashed"), "held by a merged pull request: nothing is lost")
	assert.Equal(t, 2, e.count("branch -d")+e.count("branch -D"))
	assert.Greater(t, e.count("for-each-ref"), before, "the list reloads")
	assert.False(t, e.t.bulk.Running())
	assert.Empty(t, e.t.list.Marked())
}

func TestBulkDeleteOfHandPickedBranches(t *testing.T) {
	e := cleanupEnv(t, "")
	old := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "branch -d -- moved") {
			return "", &cmdrun.Error{Stderr: "error: the branch 'moved' is not fully merged", Cause: errors.New("exit 1")}
		}
		return old(call)
	})
	for _, name := range []string{"main", "feat/x", "moved"} { // list order; main is current: left out
		e.selectBranch(t, name)
		e.press(t, " ")
	}
	msgs := e.press(t, "d")
	req, ok := find[kit.ConfirmRequest](msgs)
	require.True(t, ok)
	assert.Contains(t, req.Prompt, "2건")
	assert.Contains(t, req.Prompt, "해당 없음 1건")
	text, err := statusOf(e.confirm(t, msgs))
	assert.Contains(t, text, "성공 1, 실패 1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "moved: error: the branch 'moved' is not fully merged")
	assert.Zero(t, e.count("-- main"))
	assert.Zero(t, e.count("branch -D"), "d never forces an unmerged branch")

	// D forces what is still marked
	msgs = e.press(t, "D")
	req, _ = find[kit.ConfirmRequest](msgs)
	assert.Contains(t, req.Prompt, "강제")
	e.confirm(t, msgs)
	assert.Equal(t, 1, e.count("branch -D -- moved"))
}

func TestCleanupWithNothingMergedSelectsNothing(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	msgs := e.press(t, "c")
	text, err := statusOf(msgs)
	require.NoError(t, err)
	assert.Equal(t, textNothingMerged, text)
	assert.Empty(t, e.t.list.Marked())
}

func TestSingleDeleteOfPRMergedBranchForces(t *testing.T) {
	e := cleanupEnv(t, "")
	e.selectBranch(t, "squashed")
	msgs := e.press(t, "d")
	req, _ := find[kit.ConfirmRequest](msgs)
	assert.Contains(t, req.Prompt, "잃는 커밋이 없습니다")
	e.confirm(t, msgs)
	assert.Equal(t, 1, e.count("branch -D -- squashed"))
}

func TestMergedLookupSurvivesGitHubFailure(t *testing.T) {
	e := newEnv(t)
	old := e.reply
	e.setReply(func(call string) (string, error) {
		switch {
		case strings.Contains(call, "pr list --state merged"):
			return "", errors.New("offline")
		case strings.Contains(call, "branch --merged"):
			return "feat/x\n", nil
		}
		return old(call)
	})
	msgs := drain(t, e.t, e.t.Activate())
	_, err := statusOf(msgs)
	assert.NoError(t, err, "a GitHub failure is not reported: it only loses the PR-merged labels")
	b, _ := e.t.branchByName("feat/x")
	assert.Equal(t, mergedByGit, e.t.merged.kind(b))
}

func TestMarksOnlyInBranchSection(t *testing.T) {
	e := cleanupEnv(t, "")
	e.press(t, "l") // changed files
	e.press(t, " ")
	assert.Empty(t, e.t.list.Marked())
}

func TestWorktreeSectionListsAndDescribes(t *testing.T) {
	e := cleanupEnv(t, "")
	e.selectWorktree(t, "/other/wt")
	v := e.view(140, 20)
	assert.Contains(t, v, "워크트리 (4)")
	assert.Contains(t, v, "* d")
	assert.Contains(t, v, "lk · 잠김")
	assert.Contains(t, v, "· 폴더 없음")
	assert.Contains(t, v, "커밋하지 않은 변경 없음")
	assert.Equal(t, 1, e.count("-C /other/wt status --short"))
}

func TestRemoveWorktreeAsksThenRemoves(t *testing.T) {
	e := cleanupEnv(t, "")
	e.selectWorktree(t, "/other/wt")
	msgs := e.press(t, "d")
	assert.Zero(t, e.count("worktree remove"))
	before := e.count("worktree list")
	_, err := statusOf(e.confirm(t, msgs))
	require.NoError(t, err)
	assert.Equal(t, 1, e.count("worktree remove -- /other/wt"))
	assert.Zero(t, e.count("--force"))
	assert.Greater(t, e.count("worktree list"), before, "the list reloads")
}

func TestRemoveRefusedForMainLockedStaleAndForced(t *testing.T) {
	e := cleanupEnv(t, "")
	for _, c := range []struct{ path, key string }{{"d", "d"}, {"/locked/wt", "d"}, {"/gone/wt", "d"}, {"/other/wt", "D"}} {
		e.selectWorktree(t, c.path)
		msgs := e.press(t, c.key)
		_, asked := find[kit.ConfirmRequest](msgs)
		assert.False(t, asked, c.path)
		_, err := statusOf(msgs)
		assert.Error(t, err, c.path)
	}
	assert.Zero(t, e.count("worktree remove"))
}

func TestPruneAsksOnlyWhenSomethingIsStale(t *testing.T) {
	e := cleanupEnv(t, "")
	e.selectWorktree(t, "/other/wt")
	msgs := e.press(t, "c")
	req, ok := find[kit.ConfirmRequest](msgs)
	require.True(t, ok)
	assert.Contains(t, req.Prompt, "1개")
	e.confirm(t, msgs)
	assert.Equal(t, 1, e.count("worktree prune"))

	plain := newEnv(t) // no worktrees at all
	plain.load(t)
	for plain.t.section != secWorktree {
		plain.press(t, "l")
	}
	msgs = plain.press(t, "c")
	_, asked := find[kit.ConfirmRequest](msgs)
	assert.False(t, asked)
	assert.Zero(t, plain.count("worktree prune"))
}

func TestCleanupKeysDoNothingInOtherSections(t *testing.T) {
	e := cleanupEnv(t, "feat/x\n")
	e.press(t, "l") // changed files
	for _, k := range []string{"d", "D", "c"} {
		_, asked := find[kit.ConfirmRequest](e.press(t, k))
		assert.False(t, asked, k)
	}
	assert.Zero(t, e.count("branch -d")+e.count("branch -D")+e.count("worktree remove")+e.count("worktree prune"))
}

func TestShortPath(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	assert.Equal(t, "~/w/a", shortPath("/home/u/w/a"))
	assert.Equal(t, "~", shortPath("/home/u"))
	assert.Equal(t, "/home/user2/w", shortPath("/home/user2/w"))
	assert.Equal(t, "/tmp/w", shortPath("/tmp/w"))
}
