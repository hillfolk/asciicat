package gh

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const wantRunFields = "databaseId,number,displayTitle,workflowName,headBranch,event,status,conclusion,createdAt"

func TestListRunsArgs(t *testing.T) {
	base := "run list --limit 50 --json " + wantRunFields
	cases := []struct {
		name   string
		f      RunFilter
		branch string
		args   string
	}{
		{"all", RunsAll, "", base},
		{"branch", RunsBranch, "dev", base + " --branch dev"},
		{"branch empty is all", RunsBranch, "", base},
		{"failed", RunsFailed, "", base + " --status failure"},
	}
	for _, tc := range cases {
		f := reply(`[]`)
		_, err := (&Client{R: f}).ListRuns(context.Background(), tc.f, tc.branch)
		require.NoError(t, err, tc.name)
		assert.Equal(t, [][]string{call(tc.args)}, f.Calls(), tc.name)
	}
}

func TestListRunsDecodes(t *testing.T) {
	got, err := (&Client{R: reply(fixture(t, "run_list.json"))}).ListRuns(context.Background(), RunsAll, "")
	require.NoError(t, err)
	require.Len(t, got, 2)
	r := got[0]
	assert.Equal(t, int64(50488711907), r.ID)
	assert.Equal(t, 2888, r.Number)
	assert.Equal(t, "Dependabot PR Triage Scheduler", string(r.Title))
	assert.Equal(t, "Dependabot PR Triage Scheduler", string(r.Workflow))
	assert.Equal(t, "trunk", string(r.Branch))
	assert.Equal(t, "schedule", string(r.Event))
	assert.Equal(t, "completed", string(r.Status))
	assert.Equal(t, "success", string(r.Conclusion))
	assert.False(t, r.CreatedAt.IsZero())
}

func TestRunActive(t *testing.T) {
	assert.True(t, Run{Status: "in_progress"}.Active())
	assert.True(t, Run{Status: "queued"}.Active())
	assert.False(t, Run{Status: "completed"}.Active())
}

func TestRunJobs(t *testing.T) {
	f := reply(fixture(t, "run_jobs.json"))
	got, err := (&Client{R: f}).RunJobs(context.Background(), 9)
	require.NoError(t, err)
	assert.Equal(t, [][]string{call("run view 9 --json jobs")}, f.Calls())
	require.Len(t, got, 1)
	assert.Equal(t, Job{ID: 155786400139, Name: "dispatch", Status: "completed", Conclusion: "success"}, got[0])
}

func TestRunLogArgs(t *testing.T) {
	for _, tc := range []struct {
		failed bool
		args   string
	}{
		{false, "run view 9 --log --job 3"},
		{true, "run view 9 --log-failed --job 3"},
	} {
		f := reply("line\n")
		got, truncated, err := (&Client{R: f}).RunLog(context.Background(), 9, 3, tc.failed)
		require.NoError(t, err)
		assert.Equal(t, [][]string{call(tc.args)}, f.Calls())
		assert.False(t, truncated)
		assert.Equal(t, "line", string(got))
	}
}

func TestRunLogTruncates(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 25000; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	got, truncated, err := (&Client{R: reply(b.String())}).RunLog(context.Background(), 9, 3, false)
	require.NoError(t, err)
	assert.True(t, truncated)
	lines := strings.Split(string(got), "\n")
	assert.Len(t, lines, MaxLogLines)
	assert.Equal(t, "line 5001", lines[0])
	assert.Equal(t, "line 25000", lines[len(lines)-1])
}

func TestRunLogExactlyMaxIsNotTruncated(t *testing.T) {
	got, truncated, err := (&Client{R: reply(strings.Repeat("x\n", MaxLogLines))}).RunLog(context.Background(), 9, 3, false)
	require.NoError(t, err)
	assert.False(t, truncated)
	assert.Len(t, strings.Split(string(got), "\n"), MaxLogLines)
}

func TestRunLogSanitizes(t *testing.T) {
	got, _, err := (&Client{R: reply("\x1b[31mred\x1b[0m\n")}).RunLog(context.Background(), 9, 3, false)
	require.NoError(t, err)
	assert.NotContains(t, string(got), "\x1b")
	assert.Contains(t, string(got), "red")
}

func TestRunActionArgs(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		do   func(c *Client) error
		args string
	}{
		{"rerun failed", func(c *Client) error { return c.RerunRun(ctx, 9, true) }, "run rerun 9 --failed"},
		{"rerun all", func(c *Client) error { return c.RerunRun(ctx, 9, false) }, "run rerun 9"},
		{"cancel", func(c *Client) error { return c.CancelRun(ctx, 9) }, "run cancel 9"},
		{"workflow run", func(c *Client) error { return c.RunWorkflow(ctx, 5, "dev") }, "workflow run 5 --ref dev"},
	}
	for _, tc := range cases {
		f := reply("")
		require.NoError(t, tc.do(&Client{R: f}), tc.name)
		assert.Equal(t, [][]string{call(tc.args)}, f.Calls(), tc.name)
	}
}

func TestListWorkflows(t *testing.T) {
	f := reply(fixture(t, "run_workflows.json"))
	got, err := (&Client{R: f}).ListWorkflows(context.Background())
	require.NoError(t, err)
	assert.Equal(t, [][]string{call("workflow list --json id,name,path,state")}, f.Calls())
	require.Len(t, got, 3)
	assert.Equal(t, Workflow{ID: 354871894, Name: "Acceptance Tests", Path: ".github/workflows/acceptance.yml"}, got[0])
}

func TestListWorkflowsSkipsDisabled(t *testing.T) {
	body := `[{"id":1,"name":"a","path":"a.yml","state":"active"},{"id":2,"name":"b","path":"b.yml","state":"disabled_manually"}]`
	got, err := (&Client{R: reply(body)}).ListWorkflows(context.Background())
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, int64(1), got[0].ID)
}

func TestRunsSanitizeAndPropagateErrors(t *testing.T) {
	got, err := (&Client{R: reply(`[{"databaseId":1,"displayTitle":"a\u001b[2Jb"}]`)}).ListRuns(context.Background(), RunsAll, "")
	require.NoError(t, err)
	assert.NotContains(t, string(got[0].Title), "\x1b")

	c := &Client{R: failing}
	ctx := context.Background()
	_, err = c.ListRuns(ctx, RunsAll, "")
	assert.Same(t, failErr, err)
	_, err = c.RunJobs(ctx, 1)
	assert.Same(t, failErr, err)
	_, _, err = c.RunLog(ctx, 1, 2, false)
	assert.Same(t, failErr, err)
	_, err = c.ListWorkflows(ctx)
	assert.Same(t, failErr, err)
	assert.Same(t, failErr, c.CancelRun(ctx, 1))
}
