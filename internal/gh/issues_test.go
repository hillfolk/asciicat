package gh

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return string(b)
}

// call builds the expected recorded call: gh followed by the space-split args.
func call(args string) []string { return append([]string{"gh"}, strings.Fields(args)...) }

const wantIssueFields = "number,title,state,author,labels,assignees,updatedAt,url"

func TestListIssuesArgs(t *testing.T) {
	cases := []struct {
		f    IssueFilter
		args string
	}{
		{IssuesOpen, "issue list --state open --limit 50 --json " + wantIssueFields},
		{IssuesMine, "issue list --state open --assignee @me --limit 50 --json " + wantIssueFields},
		{IssuesClosed, "issue list --state closed --limit 50 --json " + wantIssueFields},
	}
	for _, tc := range cases {
		f := reply(`[]`)
		_, err := (&Client{R: f}).ListIssues(context.Background(), tc.f)
		require.NoError(t, err)
		assert.Equal(t, [][]string{call(tc.args)}, f.Calls())
	}
}

func TestListIssuesDecodes(t *testing.T) {
	c := &Client{R: reply(fixture(t, "issue_list.json"))}
	got, err := c.ListIssues(context.Background(), IssuesOpen)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, 15393, got[0].Number)
	assert.Equal(t, "octocat", string(got[0].Author))
	assert.Contains(t, string(got[0].Title), "with escape")
	assert.NotEmpty(t, got[0].URL)
	assert.False(t, got[0].UpdatedAt.IsZero())
	assert.Len(t, got[1].Labels, 3)
	assert.Len(t, got[0].Labels, 1)
}

func TestViewIssueArgsAndDecode(t *testing.T) {
	f := reply(fixture(t, "issue_view.json"))
	got, err := (&Client{R: f}).ViewIssue(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, [][]string{call("issue view 7 --json " + wantIssueFields + ",body,comments")}, f.Calls())
	assert.Equal(t, 15393, got.Number)
	assert.Equal(t, "octocat", string(got.Author))
	assert.Equal(t, []string{"needs-triage"}, toStrings(got.Labels))
	assert.NotContains(t, string(got.Title), "\x1b")
}

func TestViewIssueDecodesComments(t *testing.T) {
	f := reply(`{"number":1,"title":"t","comments":[{"author":{"login":"a"},"body":"hi\u001b[2J","createdAt":"2026-01-02T03:04:05Z"}]}`)
	got, err := (&Client{R: f}).ViewIssue(context.Background(), 1)
	require.NoError(t, err)
	require.Len(t, got.Comments, 1)
	assert.Equal(t, "a", string(got.Comments[0].Author))
	assert.NotContains(t, string(got.Comments[0].Body), "\x1b")
	assert.Equal(t, 2026, got.Comments[0].CreatedAt.Year())
}

func TestIssueActionArgs(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		do   func(c *Client) error
		args string
	}{
		{"comment", func(c *Client) error { return c.CommentIssue(ctx, 7, "/tmp/p") }, "issue comment 7 --body-file /tmp/p"},
		{"close", func(c *Client) error { return c.CloseIssue(ctx, 7) }, "issue close 7"},
		{"develop", func(c *Client) error { return c.DevelopIssue(ctx, 7, "main") }, "issue develop 7 --checkout --base main"},
	}
	for _, tc := range cases {
		f := reply("")
		require.NoError(t, tc.do(&Client{R: f}), tc.name)
		assert.Equal(t, [][]string{call(tc.args)}, f.Calls(), tc.name)
	}
}

func TestEmptyList(t *testing.T) {
	c := &Client{R: reply(`[]`)}
	issues, err := c.ListIssues(context.Background(), IssuesOpen)
	require.NoError(t, err)
	assert.Empty(t, issues)
	prs, err := c.ListPRs(context.Background(), PRsOpen)
	require.NoError(t, err)
	assert.Empty(t, prs)
}

func TestListSanitizes(t *testing.T) {
	c := &Client{R: reply(fixture(t, "issue_list.json"))}
	issues, err := c.ListIssues(context.Background(), IssuesOpen)
	require.NoError(t, err)
	for _, i := range issues {
		assert.NotContains(t, string(i.Title), "\x1b")
	}
	assert.Equal(t, "Title^[[2J with escape", string(issues[0].Title))

	c = &Client{R: reply(fixture(t, "pr_list.json"))}
	prs, err := c.ListPRs(context.Background(), PRsOpen)
	require.NoError(t, err)
	for _, p := range prs {
		assert.NotContains(t, string(p.Title), "\x1b")
	}
}

func TestErrorPropagates(t *testing.T) {
	want := &cmdrun.Error{Name: "gh", Args: []string{"x"}, ExitCode: 4, Stderr: "nope"}
	c := &Client{R: &cmdrun.Fake{Reply: func([]string) ([]byte, error) { return nil, want }}}
	ctx := context.Background()
	_, err := c.ListIssues(ctx, IssuesOpen)
	assert.Same(t, want, err)
	_, err = c.ViewIssue(ctx, 1)
	assert.Same(t, want, err)
	assert.Same(t, want, c.CloseIssue(ctx, 1))
	_, err = c.ListPRs(ctx, PRsOpen)
	assert.Same(t, want, err)
	_, err = c.ViewPR(ctx, 1)
	assert.Same(t, want, err)
	_, err = c.DiffPR(ctx, 1)
	assert.Same(t, want, err)
	assert.Same(t, want, c.MergePR(ctx, 1, "squash", false))
	assert.Same(t, want, c.OpenInBrowser(ctx, "pr", "1"))
}

func toStrings[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = string(s)
	}
	return out
}
