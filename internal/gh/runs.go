package gh

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/hillfolk/asciicat/internal/safe"
)

// RunFilter selects which workflow runs ListRuns returns.
type RunFilter int

// Run filters.
const (
	RunsAll RunFilter = iota
	RunsBranch
	RunsFailed
)

// Run is a workflow run.
type Run struct {
	ID                                                 int64
	Number                                             int
	Title, Workflow, Branch, Event, Status, Conclusion safe.Line
	CreatedAt                                          time.Time
}

// Active reports whether the run has not completed yet.
func (r Run) Active() bool { return r.Status != "completed" }

// Job is one job of a workflow run.
type Job struct {
	ID                       int64
	Name, Status, Conclusion safe.Line
}

// Workflow is a repository workflow.
type Workflow struct {
	ID         int64
	Name, Path safe.Line
}

// MaxLogLines is the most log lines RunLog returns; the last ones are kept.
const MaxLogLines = 20000

const runListFields = "databaseId,number,displayTitle,workflowName,headBranch,event,status,conclusion,createdAt"

// ListRuns lists up to 50 workflow runs. An empty branch with RunsBranch behaves like RunsAll.
func (c *Client) ListRuns(ctx context.Context, f RunFilter, branch string) ([]Run, error) {
	args := []string{"run", "list", "--limit", "50", "--json", runListFields}
	switch {
	case f == RunsBranch && branch != "":
		args = append(args, "--branch", branch)
	case f == RunsFailed:
		args = append(args, "--status", "failure")
	}
	var ws []struct {
		DatabaseID   int64     `json:"databaseId"`
		Number       int       `json:"number"`
		DisplayTitle safe.Line `json:"displayTitle"`
		WorkflowName safe.Line `json:"workflowName"`
		HeadBranch   safe.Line `json:"headBranch"`
		Event        safe.Line `json:"event"`
		Status       safe.Line `json:"status"`
		Conclusion   safe.Line `json:"conclusion"`
		CreatedAt    time.Time `json:"createdAt"`
	}
	if err := c.getJSON(ctx, &ws, args...); err != nil {
		return nil, err
	}
	out := make([]Run, 0, len(ws))
	for _, w := range ws {
		out = append(out, Run{
			ID: w.DatabaseID, Number: w.Number, Title: w.DisplayTitle, Workflow: w.WorkflowName,
			Branch: w.HeadBranch, Event: w.Event, Status: w.Status, Conclusion: w.Conclusion,
			CreatedAt: w.CreatedAt,
		})
	}
	return out, nil
}

// RunJobs lists the jobs of run id.
func (c *Client) RunJobs(ctx context.Context, id int64) ([]Job, error) {
	var w struct {
		Jobs []struct {
			DatabaseID int64     `json:"databaseId"`
			Name       safe.Line `json:"name"`
			Status     safe.Line `json:"status"`
			Conclusion safe.Line `json:"conclusion"`
		} `json:"jobs"`
	}
	if err := c.getJSON(ctx, &w, "run", "view", strconv.FormatInt(id, 10), "--json", "jobs"); err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(w.Jobs))
	for _, j := range w.Jobs {
		out = append(out, Job{ID: j.DatabaseID, Name: j.Name, Status: j.Status, Conclusion: j.Conclusion})
	}
	return out, nil
}

// RunLog returns the log of one job of run id (only failed steps if failedOnly).
// Beyond MaxLogLines the last MaxLogLines lines are kept, since the cause of a
// failure is usually at the end, and truncated is true.
func (c *Client) RunLog(ctx context.Context, id, jobID int64, failedOnly bool) (text safe.Text, truncated bool, err error) {
	flag := "--log"
	if failedOnly {
		flag = "--log-failed"
	}
	out, err := c.run(ctx, "run", "view", strconv.FormatInt(id, 10), flag, "--job", strconv.FormatInt(jobID, 10))
	if err != nil {
		return "", false, err
	}
	lines := strings.Split(strings.TrimSuffix(safe.CleanText(string(out)), "\n"), "\n")
	if len(lines) > MaxLogLines {
		lines = lines[len(lines)-MaxLogLines:]
		truncated = true
	}
	return safe.Text(strings.Join(lines, "\n")), truncated, nil
}

// RerunRun reruns run id (only its failed jobs if failedOnly).
func (c *Client) RerunRun(ctx context.Context, id int64, failedOnly bool) error {
	args := []string{"run", "rerun", strconv.FormatInt(id, 10)}
	if failedOnly {
		args = append(args, "--failed")
	}
	_, err := c.run(ctx, args...)
	return err
}

// CancelRun cancels run id.
func (c *Client) CancelRun(ctx context.Context, id int64) error {
	_, err := c.run(ctx, "run", "cancel", strconv.FormatInt(id, 10))
	return err
}

// ListWorkflows lists the active workflows.
func (c *Client) ListWorkflows(ctx context.Context) ([]Workflow, error) {
	var ws []struct {
		ID    int64     `json:"id"`
		Name  safe.Line `json:"name"`
		Path  safe.Line `json:"path"`
		State string    `json:"state"`
	}
	if err := c.getJSON(ctx, &ws, "workflow", "list", "--json", "id,name,path,state"); err != nil {
		return nil, err
	}
	out := make([]Workflow, 0, len(ws))
	for _, w := range ws {
		if w.State == "active" {
			out = append(out, Workflow{ID: w.ID, Name: w.Name, Path: w.Path})
		}
	}
	return out, nil
}

// RunWorkflow dispatches workflow id on ref.
func (c *Client) RunWorkflow(ctx context.Context, id int64, ref string) error {
	_, err := c.run(ctx, "workflow", "run", strconv.FormatInt(id, 10), "--ref", ref)
	return err
}
