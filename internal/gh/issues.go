package gh

import (
	"context"
	"strconv"
	"time"

	"github.com/hillfolk/asciicat/internal/safe"
)

// IssueFilter selects which issues ListIssues returns.
type IssueFilter int

// Issue filters.
const (
	IssuesOpen IssueFilter = iota
	IssuesMine
	IssuesClosed
)

// Issue is a GitHub issue. Body and Comments are filled by ViewIssue only.
type Issue struct {
	Number                    int
	Title, State, Author, URL safe.Line
	Labels, Assignees         []safe.Line
	UpdatedAt                 time.Time
	Body                      safe.Text
	Comments                  []Comment
}

// Comment is an issue or pull request comment.
type Comment struct {
	Author    safe.Line
	Body      safe.Text
	CreatedAt time.Time
}

const issueListFields = "number,title,state,author,labels,assignees,updatedAt,url"

type wireLogin struct {
	Login safe.Line `json:"login"`
}

type wireComment struct {
	Author    wireLogin `json:"author"`
	Body      safe.Text `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

func (w wireComment) comment() Comment {
	return Comment{Author: w.Author.Login, Body: w.Body, CreatedAt: w.CreatedAt}
}

func flattenComments(ws []wireComment) []Comment {
	var out []Comment
	for _, w := range ws {
		out = append(out, w.comment())
	}
	return out
}

type wireIssue struct {
	Number int       `json:"number"`
	Title  safe.Line `json:"title"`
	State  safe.Line `json:"state"`
	Author wireLogin `json:"author"`
	Labels []struct {
		Name safe.Line `json:"name"`
	} `json:"labels"`
	Assignees []wireLogin   `json:"assignees"`
	UpdatedAt time.Time     `json:"updatedAt"`
	URL       safe.Line     `json:"url"`
	Body      safe.Text     `json:"body"`
	Comments  []wireComment `json:"comments"`
}

func (w wireIssue) issue() Issue {
	i := Issue{
		Number: w.Number, Title: w.Title, State: w.State, Author: w.Author.Login,
		URL: w.URL, UpdatedAt: w.UpdatedAt, Body: w.Body, Comments: flattenComments(w.Comments),
	}
	for _, l := range w.Labels {
		i.Labels = append(i.Labels, l.Name)
	}
	for _, a := range w.Assignees {
		i.Assignees = append(i.Assignees, a.Login)
	}
	return i
}

// ListIssues lists up to 50 issues matching f.
func (c *Client) ListIssues(ctx context.Context, f IssueFilter) ([]Issue, error) {
	state := []string{"--state", "open"}
	switch f {
	case IssuesMine:
		state = append(state, "--assignee", "@me")
	case IssuesClosed:
		state = []string{"--state", "closed"}
	}
	args := append([]string{"issue", "list"}, state...)
	args = append(args, "--limit", "50", "--json", issueListFields)
	var ws []wireIssue
	if err := c.getJSON(ctx, &ws, args...); err != nil {
		return nil, err
	}
	out := make([]Issue, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.issue())
	}
	return out, nil
}

// ViewIssue returns issue n including body and comments.
func (c *Client) ViewIssue(ctx context.Context, n int) (Issue, error) {
	var w wireIssue
	if err := c.getJSON(ctx, &w, "issue", "view", strconv.Itoa(n), "--json", issueListFields+",body,comments"); err != nil {
		return Issue{}, err
	}
	return w.issue(), nil
}

// CommentIssue posts the contents of bodyFile as a comment on issue n.
func (c *Client) CommentIssue(ctx context.Context, n int, bodyFile string) error {
	_, err := c.run(ctx, "issue", "comment", strconv.Itoa(n), "--body-file", bodyFile)
	return err
}

// CloseIssue closes issue n.
func (c *Client) CloseIssue(ctx context.Context, n int) error {
	_, err := c.run(ctx, "issue", "close", strconv.Itoa(n))
	return err
}

// DevelopIssue creates and checks out a branch for issue n based on base.
func (c *Client) DevelopIssue(ctx context.Context, n int, base string) error {
	_, err := c.run(ctx, "issue", "develop", strconv.Itoa(n), "--checkout", "--base", base)
	return err
}
