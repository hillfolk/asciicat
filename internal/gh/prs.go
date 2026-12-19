package gh

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/hillfolk/asciicat/internal/safe"
)

// PRFilter selects which pull requests ListPRs returns.
type PRFilter int

// Pull request filters.
const (
	PRsOpen PRFilter = iota
	PRsMine
	PRsReviewRequested
	PRsClosed
)

// CheckState is the combined state of a pull request's checks.
type CheckState int

// Check states.
const (
	ChecksNone CheckState = iota
	ChecksPending
	ChecksPass
	ChecksFail
)

// PR is a pull request. Body, Comments, Files, Additions and Deletions are filled by ViewPR only.
type PR struct {
	Number                                                int
	Title, State, Author, Head, Base, URL, ReviewDecision safe.Line
	IsDraft                                               bool
	UpdatedAt                                             time.Time
	Checks                                                CheckState
	CheckRuns                                             []Check
	Body                                                  safe.Text
	Comments                                              []Comment
	Files                                                 []PRFile
	Additions, Deletions                                  int
}

// Check is one entry of a pull request's status check rollup. For a status
// context (no check run) Name is the context, Status is empty and Conclusion is its state.
type Check struct{ Name, Status, Conclusion safe.Line }

// PRFile is a file changed by a pull request.
type PRFile struct {
	Path                 safe.Line
	Additions, Deletions int
}

const prListFields = "number,title,state,isDraft,author,headRefName,baseRefName,updatedAt,url,reviewDecision,statusCheckRollup"

type wireCheck struct {
	Name       safe.Line `json:"name"`
	Context    safe.Line `json:"context"`
	Status     safe.Line `json:"status"`
	Conclusion safe.Line `json:"conclusion"`
	State      safe.Line `json:"state"`
}

type wirePR struct {
	Number         int           `json:"number"`
	Title          safe.Line     `json:"title"`
	State          safe.Line     `json:"state"`
	IsDraft        bool          `json:"isDraft"`
	Author         wireLogin     `json:"author"`
	HeadRefName    safe.Line     `json:"headRefName"`
	BaseRefName    safe.Line     `json:"baseRefName"`
	UpdatedAt      time.Time     `json:"updatedAt"`
	URL            safe.Line     `json:"url"`
	ReviewDecision safe.Line     `json:"reviewDecision"`
	Rollup         []wireCheck   `json:"statusCheckRollup"`
	Body           safe.Text     `json:"body"`
	Comments       []wireComment `json:"comments"`
	Files          []struct {
		Path      safe.Line `json:"path"`
		Additions int       `json:"additions"`
		Deletions int       `json:"deletions"`
	} `json:"files"`
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
}

func (w wirePR) pr() PR {
	p := PR{
		Number: w.Number, Title: w.Title, State: w.State, Author: w.Author.Login,
		Head: w.HeadRefName, Base: w.BaseRefName, URL: w.URL, ReviewDecision: w.ReviewDecision,
		IsDraft: w.IsDraft, UpdatedAt: w.UpdatedAt, Checks: rollupState(w.Rollup),
		Body: w.Body, Comments: flattenComments(w.Comments),
		Additions: w.Additions, Deletions: w.Deletions,
	}
	for _, c := range w.Rollup {
		name, conclusion := c.Name, c.Conclusion
		if name == "" {
			name = c.Context
		}
		if conclusion == "" {
			conclusion = c.State
		}
		p.CheckRuns = append(p.CheckRuns, Check{Name: name, Status: c.Status, Conclusion: conclusion})
	}
	for _, f := range w.Files {
		p.Files = append(p.Files, PRFile{Path: f.Path, Additions: f.Additions, Deletions: f.Deletions})
	}
	return p
}

// rollupState combines check entries: any failure wins, then any unfinished
// entry gives pending, otherwise pass; no entries means none.
func rollupState(cs []wireCheck) CheckState {
	if len(cs) == 0 {
		return ChecksNone
	}
	pending := false
	for _, c := range cs {
		switch c.Conclusion {
		case "FAILURE", "TIMED_OUT", "CANCELLED", "ERROR", "STARTUP_FAILURE", "ACTION_REQUIRED":
			return ChecksFail
		}
		switch c.State {
		case "FAILURE", "ERROR":
			return ChecksFail
		case "PENDING", "EXPECTED":
			pending = true
		}
		if c.Status != "" && c.Status != "COMPLETED" {
			pending = true
		}
	}
	if pending {
		return ChecksPending
	}
	return ChecksPass
}

// ListPRs lists up to 50 pull requests matching f.
func (c *Client) ListPRs(ctx context.Context, f PRFilter) ([]PR, error) {
	state := []string{"--state", "open"}
	switch f {
	case PRsMine:
		state = append(state, "--author", "@me")
	case PRsReviewRequested:
		state = append(state, "--search", "review-requested:@me")
	case PRsClosed:
		state = []string{"--state", "closed"}
	}
	args := append([]string{"pr", "list"}, state...)
	args = append(args, "--limit", "50", "--json", prListFields)
	var ws []wirePR
	if err := c.getJSON(ctx, &ws, args...); err != nil {
		return nil, err
	}
	out := make([]PR, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.pr())
	}
	return out, nil
}

// ViewPR returns pull request n including body, comments, files and line counts.
func (c *Client) ViewPR(ctx context.Context, n int) (PR, error) {
	var w wirePR
	if err := c.getJSON(ctx, &w, "pr", "view", strconv.Itoa(n), "--json",
		prListFields+",body,comments,files,additions,deletions"); err != nil {
		return PR{}, err
	}
	return w.pr(), nil
}

// DiffPR returns the uncolored diff of pull request n.
func (c *Client) DiffPR(ctx context.Context, n int) (safe.Text, error) {
	out, err := c.run(ctx, "pr", "diff", strconv.Itoa(n), "--color", "never")
	if err != nil {
		return "", err
	}
	return safe.Text(safe.CleanText(string(out))), nil
}

// CheckoutPR checks out pull request n locally.
func (c *Client) CheckoutPR(ctx context.Context, n int) error {
	_, err := c.run(ctx, "pr", "checkout", strconv.Itoa(n))
	return err
}

// MergePR merges pull request n with method m, optionally deleting its branch.
func (c *Client) MergePR(ctx context.Context, n int, m MergeMethod, deleteBranch bool) error {
	switch m {
	case "merge", "squash", "rebase":
	default:
		return fmt.Errorf("unknown merge method %q", m)
	}
	args := []string{"pr", "merge", strconv.Itoa(n), "--" + string(m)}
	if deleteBranch {
		args = append(args, "--delete-branch")
	}
	_, err := c.run(ctx, args...)
	return err
}

// CommentPR posts the contents of bodyFile as a comment on pull request n.
func (c *Client) CommentPR(ctx context.Context, n int, bodyFile string) error {
	_, err := c.run(ctx, "pr", "comment", strconv.Itoa(n), "--body-file", bodyFile)
	return err
}

// OpenInBrowser opens an issue, pr, run (by id) or the repo in the web browser.
func (c *Client) OpenInBrowser(ctx context.Context, kind string, id string) error {
	var args []string
	switch kind {
	case "issue", "pr", "run":
		args = []string{kind, "view", id, "--web"}
	case "repo":
		args = []string{"browse"}
	default:
		return fmt.Errorf("unknown browser target %q", kind)
	}
	_, err := c.run(ctx, args...)
	return err
}

// MergedPRHeads maps the head branch name of each recently merged pull request
// (up to 200) to the head commits those pull requests were merged at.
func (c *Client) MergedPRHeads(ctx context.Context) (map[string][]string, error) {
	var ws []struct {
		HeadRefName string `json:"headRefName"`
		HeadRefOid  string `json:"headRefOid"`
	}
	if err := c.getJSON(ctx, &ws, "pr", "list", "--state", "merged", "--limit", "200", "--json", "headRefName,headRefOid"); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, w := range ws {
		if w.HeadRefName != "" && w.HeadRefOid != "" {
			out[w.HeadRefName] = append(out[w.HeadRefName], w.HeadRefOid)
		}
	}
	return out, nil
}
