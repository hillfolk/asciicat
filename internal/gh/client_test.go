package gh

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
)

func reply(out string) *cmdrun.Fake {
	return &cmdrun.Fake{Reply: func([]string) ([]byte, error) { return []byte(out), nil }}
}

var failErr = &cmdrun.Error{Name: "gh", ExitCode: 1, Stderr: "nope"}

var failing = &cmdrun.Fake{Reply: func([]string) ([]byte, error) { return nil, failErr }}

func TestRepoDecodes(t *testing.T) {
	f := reply(`{"nameWithOwner":"o/r","defaultBranchRef":{"name":"main"},"mergeCommitAllowed":false,"squashMergeAllowed":true,"rebaseMergeAllowed":true}`)
	c := &Client{R: f}
	got, err := c.Repo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, Repo{"o/r", "main", []MergeMethod{"squash", "rebase"}}, got)
	assert.Equal(t, [][]string{{"gh", "repo", "view", "--json", "nameWithOwner,defaultBranchRef,mergeCommitAllowed,squashMergeAllowed,rebaseMergeAllowed"}}, f.Calls())
}

func TestRepoSanitizes(t *testing.T) {
	c := &Client{R: reply(`{"nameWithOwner":"o/\u001b[2Jr","defaultBranchRef":{"name":"ma\u001bin"}}`)}
	got, err := c.Repo(context.Background())
	require.NoError(t, err)
	assert.NotContains(t, string(got.NameWithOwner), "\x1b")
	assert.NotContains(t, string(got.DefaultBranch), "\x1b")
}

func TestRepoErrorPropagates(t *testing.T) {
	want := &cmdrun.Error{Name: "gh", ExitCode: 1}
	c := &Client{R: &cmdrun.Fake{Reply: func([]string) ([]byte, error) { return nil, want }}}
	_, err := c.Repo(context.Background())
	assert.Same(t, want, err)
}

func TestPreflight(t *testing.T) {
	fail := func(code int) error { return &cmdrun.Error{ExitCode: code} }
	cases := []struct {
		name   string
		failAt string // "gh --version" etc; "" means nothing fails
		err    error
		want   PreflightProblem
		nCalls int
	}{
		{"all ok", "", nil, ProblemNone, 4},
		{"no gh", "gh --version", fail(-1), ProblemNoGH, 1},
		{"gh exits 1 is not missing", "gh --version", fail(1), ProblemNone, 4},
		{"no git repo", "git rev-parse", fail(1), ProblemNoGitRepo, 2},
		{"no auth", "gh auth", fail(1), ProblemNoAuth, 3},
		{"no remote", "gh repo", fail(1), ProblemNoRemote, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &cmdrun.Fake{Reply: func(call []string) ([]byte, error) {
				if tc.failAt != "" && len(call) > 1 && call[0]+" "+call[1] == tc.failAt {
					return nil, tc.err
				}
				return nil, nil
			}}
			got, detail, err := Preflight(context.Background(), f)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			assert.Empty(t, detail, "no stderr, no detail")
			assert.Len(t, f.Calls(), tc.nCalls)
		})
	}
}

func TestPreflightNonCmdrunErrorIsProblem(t *testing.T) {
	f := &cmdrun.Fake{Reply: func(call []string) ([]byte, error) { return nil, errors.New("boom") }}
	got, detail, err := Preflight(context.Background(), f)
	require.NoError(t, err)
	assert.Equal(t, ProblemNoGitRepo, got)
	assert.Equal(t, "boom", detail)
}

func TestPreflightReturnsStderrDetail(t *testing.T) {
	f := &cmdrun.Fake{Reply: func(call []string) ([]byte, error) {
		if call[0] == "gh" && call[1] == "auth" {
			return nil, &cmdrun.Error{Name: "gh", Args: call[1:], ExitCode: 1,
				Stderr: "\nerror connecting to api.github.com\x1b[31m\ncheck your internet connection\n"}
		}
		return nil, nil
	}}
	got, detail, err := Preflight(context.Background(), f)
	require.NoError(t, err)
	assert.Equal(t, ProblemNoAuth, got, "the classification is kept")
	assert.Equal(t, "error connecting to api.github.com^[[31m", detail, "first stderr line, cleaned")
}

func TestPreflightTimeoutIsNotAProblem(t *testing.T) {
	for _, failAt := range []string{"gh --version", "git rev-parse", "gh auth", "gh repo"} {
		t.Run(failAt, func(t *testing.T) {
			timeout := &cmdrun.Error{ExitCode: -1, Cause: context.DeadlineExceeded}
			f := &cmdrun.Fake{Reply: func(call []string) ([]byte, error) {
				if call[0]+" "+call[1] == failAt {
					return nil, timeout
				}
				return nil, nil
			}}
			got, _, err := Preflight(context.Background(), f)
			assert.Equal(t, ProblemNone, got)
			assert.ErrorIs(t, err, context.DeadlineExceeded)
		})
	}
}

func TestDecodeErrorNamesCommand(t *testing.T) {
	c := &Client{R: reply(`not json`)}
	_, err := c.Repo(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gh repo view: ")
}

func TestPreflightMessages(t *testing.T) {
	assert.Equal(t, "gh CLI를 찾을 수 없습니다. 설치: https://cli.github.com", ProblemNoGH.Message())
	assert.Equal(t, "git 레포 안에서 실행하세요.", ProblemNoGitRepo.Message())
	assert.Equal(t, "gh 로그인이 필요합니다. 실행: gh auth login", ProblemNoAuth.Message())
	assert.Equal(t, "이 레포에 연결된 깃허브 원격이 없습니다. 실행: gh repo create 또는 git remote add origin <url>", ProblemNoRemote.Message())
	assert.Empty(t, ProblemNone.Message())
}
