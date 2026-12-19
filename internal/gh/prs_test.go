package gh

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const wantPRFields = "number,title,state,isDraft,author,headRefName,baseRefName,updatedAt,url,reviewDecision,statusCheckRollup"

func TestListPRsArgs(t *testing.T) {
	cases := []struct {
		f    PRFilter
		args string
	}{
		{PRsOpen, "pr list --state open --limit 50 --json " + wantPRFields},
		{PRsMine, "pr list --state open --author @me --limit 50 --json " + wantPRFields},
		{PRsReviewRequested, "pr list --state open --search review-requested:@me --limit 50 --json " + wantPRFields},
		{PRsClosed, "pr list --state closed --limit 50 --json " + wantPRFields},
	}
	for _, tc := range cases {
		f := reply(`[]`)
		_, err := (&Client{R: f}).ListPRs(context.Background(), tc.f)
		require.NoError(t, err)
		assert.Equal(t, [][]string{call(tc.args)}, f.Calls())
	}
}

func TestListPRsDecodes(t *testing.T) {
	c := &Client{R: reply(fixture(t, "pr_list.json"))}
	got, err := c.ListPRs(context.Background(), PRsOpen)
	require.NoError(t, err)
	require.Len(t, got, 2)
	p := got[0]
	assert.Equal(t, 15386, p.Number)
	assert.Equal(t, "octocat", string(p.Author))
	assert.NotEmpty(t, p.Head)
	assert.NotEmpty(t, p.Base)
	assert.NotEmpty(t, p.URL)
	assert.Equal(t, "OPEN", string(p.State))
	assert.Equal(t, ChecksPass, p.Checks) // recorded checks are all COMPLETED/SKIPPED
	require.NotEmpty(t, p.CheckRuns)
	assert.Equal(t, "label-external", string(p.CheckRuns[0].Name))
	assert.Equal(t, "COMPLETED", string(p.CheckRuns[0].Status))
}

func TestViewPRArgsAndDecode(t *testing.T) {
	f := reply(fixture(t, "pr_view.json"))
	got, err := (&Client{R: f}).ViewPR(context.Background(), 42)
	require.NoError(t, err)
	assert.Equal(t, [][]string{call("pr view 42 --json " + wantPRFields + ",body,comments,files,additions,deletions")}, f.Calls())
	assert.Equal(t, 15386, got.Number)
	assert.NotContains(t, string(got.Title), "\x1b")
	assert.NotEmpty(t, got.Body)
	require.NotEmpty(t, got.Comments)
	assert.Equal(t, "octocat", string(got.Comments[0].Author))
	require.NotEmpty(t, got.Files)
	assert.NotEmpty(t, got.Files[0].Path)
	assert.Positive(t, got.Additions+got.Deletions)
}

func TestPRActionArgs(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		do   func(c *Client) error
		args string
	}{
		{"checkout", func(c *Client) error { return c.CheckoutPR(ctx, 42) }, "pr checkout 42"},
		{"merge delete", func(c *Client) error { return c.MergePR(ctx, 42, "squash", true) }, "pr merge 42 --squash --delete-branch"},
		{"merge keep", func(c *Client) error { return c.MergePR(ctx, 42, "rebase", false) }, "pr merge 42 --rebase"},
		{"merge merge", func(c *Client) error { return c.MergePR(ctx, 42, "merge", false) }, "pr merge 42 --merge"},
		{"comment", func(c *Client) error { return c.CommentPR(ctx, 42, "/tmp/p") }, "pr comment 42 --body-file /tmp/p"},
		{"open pr", func(c *Client) error { return c.OpenInBrowser(ctx, "pr", "42") }, "pr view 42 --web"},
		{"open issue", func(c *Client) error { return c.OpenInBrowser(ctx, "issue", "7") }, "issue view 7 --web"},
		{"open run", func(c *Client) error { return c.OpenInBrowser(ctx, "run", "99") }, "run view 99 --web"},
		{"open repo", func(c *Client) error { return c.OpenInBrowser(ctx, "repo", "") }, "browse"},
	}
	for _, tc := range cases {
		f := reply("")
		require.NoError(t, tc.do(&Client{R: f}), tc.name)
		assert.Equal(t, [][]string{call(tc.args)}, f.Calls(), tc.name)
	}
}

func TestMergePRRejectsUnknownMethod(t *testing.T) {
	f := reply("")
	assert.Error(t, (&Client{R: f}).MergePR(context.Background(), 1, "yolo", false))
	assert.Empty(t, f.Calls())
}

func TestOpenInBrowserRejectsUnknownKind(t *testing.T) {
	f := reply("")
	assert.Error(t, (&Client{R: f}).OpenInBrowser(context.Background(), "gist", "1"))
	assert.Empty(t, f.Calls())
}

func TestDiffPR(t *testing.T) {
	f := reply("diff --git a/x b/x\n+\x1b[31mred\n")
	got, err := (&Client{R: f}).DiffPR(context.Background(), 42)
	require.NoError(t, err)
	assert.Equal(t, [][]string{call("pr diff 42 --color never")}, f.Calls())
	assert.NotContains(t, string(got), "\x1b")
	assert.True(t, strings.HasPrefix(string(got), "diff --git"))
}

func TestChecksRollup(t *testing.T) {
	cases := []struct {
		name   string
		rollup string
		want   CheckState
	}{
		{"empty", `[]`, ChecksNone},
		{"null", `null`, ChecksNone},
		{"success only", `[{"name":"a","status":"COMPLETED","conclusion":"SUCCESS"}]`, ChecksPass},
		{"skipped and neutral pass", `[{"name":"a","status":"COMPLETED","conclusion":"SKIPPED"},{"name":"b","status":"COMPLETED","conclusion":"NEUTRAL"}]`, ChecksPass},
		{"in progress", `[{"name":"a","status":"COMPLETED","conclusion":"SUCCESS"},{"name":"b","status":"IN_PROGRESS","conclusion":""}]`, ChecksPending},
		{"queued", `[{"name":"a","status":"QUEUED","conclusion":""}]`, ChecksPending},
		{"failure", `[{"name":"a","status":"COMPLETED","conclusion":"FAILURE"},{"name":"b","status":"COMPLETED","conclusion":"SUCCESS"}]`, ChecksFail},
		{"failure beats in progress", `[{"name":"a","status":"COMPLETED","conclusion":"FAILURE"},{"name":"b","status":"IN_PROGRESS","conclusion":""}]`, ChecksFail},
		{"timed out", `[{"name":"a","status":"COMPLETED","conclusion":"TIMED_OUT"}]`, ChecksFail},
		{"cancelled", `[{"name":"a","status":"COMPLETED","conclusion":"CANCELLED"}]`, ChecksFail},
		{"startup failure", `[{"name":"a","status":"COMPLETED","conclusion":"STARTUP_FAILURE"}]`, ChecksFail},
		{"action required", `[{"name":"a","status":"COMPLETED","conclusion":"ACTION_REQUIRED"}]`, ChecksFail},
		{"context success", `[{"context":"ci/x","state":"SUCCESS"}]`, ChecksPass},
		{"context pending", `[{"context":"ci/x","state":"PENDING"}]`, ChecksPending},
		{"context expected", `[{"context":"ci/x","state":"EXPECTED"}]`, ChecksPending},
		{"context error", `[{"context":"ci/x","state":"ERROR"}]`, ChecksFail},
		{"context failure", `[{"context":"ci/x","state":"FAILURE"}]`, ChecksFail},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`[{"number":1,"title":"t","statusCheckRollup":%s}]`, tc.rollup)
			got, err := (&Client{R: reply(body)}).ListPRs(context.Background(), PRsOpen)
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, tc.want, got[0].Checks)
		})
	}
}

func TestCheckNameFallsBackToContext(t *testing.T) {
	body := `[{"number":1,"statusCheckRollup":[{"context":"ci/x","state":"SUCCESS"},{"name":"build","status":"COMPLETED","conclusion":"SUCCESS"}]}]`
	got, err := (&Client{R: reply(body)}).ListPRs(context.Background(), PRsOpen)
	require.NoError(t, err)
	assert.Equal(t, "ci/x", string(got[0].CheckRuns[0].Name))
	assert.Equal(t, "build", string(got[0].CheckRuns[1].Name))
}
