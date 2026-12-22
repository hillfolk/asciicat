// Package gh is a typed layer over the gh CLI. Every call goes through a
// cmdrun.Runner and every external string is sanitized via the safe package.
package gh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	"github.com/hillfolk/asciicat/internal/cmdrun"
	"github.com/hillfolk/asciicat/internal/safe"
)

// Client runs gh commands through R.
type Client struct{ R cmdrun.Runner }

// MergeMethod is "merge", "squash" or "rebase".
type MergeMethod string

// Repo is the current repository as reported by gh.
type Repo struct {
	NameWithOwner safe.Line
	DefaultBranch safe.Line
	MergeMethods  []MergeMethod // allowed ones, in the order merge, squash, rebase
}

// run runs gh with args and returns stdout; errors (*cmdrun.Error) pass through unchanged.
func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	return c.R.Run(ctx, "gh", args...)
}

// getJSON runs gh with args and decodes its stdout into v.
func (c *Client) getJSON(ctx context.Context, v any, args ...string) error {
	out, err := c.run(ctx, args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("gh %s: %w", strings.Join(args[:min(len(args), 2)], " "), err)
	}
	return nil
}

// Repo returns the current repository's name, default branch and allowed merge methods.
func (c *Client) Repo(ctx context.Context) (Repo, error) {
	var w struct {
		NameWithOwner    safe.Line `json:"nameWithOwner"`
		DefaultBranchRef struct {
			Name safe.Line `json:"name"`
		} `json:"defaultBranchRef"`
		MergeCommitAllowed bool `json:"mergeCommitAllowed"`
		SquashMergeAllowed bool `json:"squashMergeAllowed"`
		RebaseMergeAllowed bool `json:"rebaseMergeAllowed"`
	}
	if err := c.getJSON(ctx, &w, "repo", "view", "--json",
		"nameWithOwner,defaultBranchRef,mergeCommitAllowed,squashMergeAllowed,rebaseMergeAllowed"); err != nil {
		return Repo{}, err
	}
	r := Repo{NameWithOwner: w.NameWithOwner, DefaultBranch: w.DefaultBranchRef.Name}
	if w.MergeCommitAllowed {
		r.MergeMethods = append(r.MergeMethods, "merge")
	}
	if w.SquashMergeAllowed {
		r.MergeMethods = append(r.MergeMethods, "squash")
	}
	if w.RebaseMergeAllowed {
		r.MergeMethods = append(r.MergeMethods, "rebase")
	}
	return r, nil
}

// PreflightProblem is the first thing that stops asciicat from working, if any.
type PreflightProblem int

// Preflight outcomes, in the order they are checked.
const (
	ProblemNone PreflightProblem = iota
	ProblemNoGH
	ProblemNoAuth
	ProblemNoGitRepo
	ProblemNoRemote
)

// Message returns the Korean user-facing text for the problem ("" for ProblemNone).
func (p PreflightProblem) Message() string {
	switch p {
	case ProblemNoGH:
		return i18n.T("gh CLI를 찾을 수 없습니다. 설치: https://cli.github.com")
	case ProblemNoGitRepo:
		return i18n.T("git 레포 안에서 실행하세요.")
	case ProblemNoAuth:
		return i18n.T("gh 로그인이 필요합니다. 실행: gh auth login")
	case ProblemNoRemote:
		return i18n.T("이 레포에 연결된 깃허브 원격이 없습니다. 실행: gh repo create 또는 git remote add origin <url>")
	}
	return ""
}

// Preflight checks, in order: gh installed, inside a git repo, gh logged in,
// and a GitHub remote present. A failed step is classified by where it
// failed; detail is the failing command's first stderr line (cleaned, "" when
// there is none) so the caller can show what actually went wrong, e.g. being
// offline rather than logged out. A step that ended because the context timed
// out or was cancelled is not a finding about the environment: Preflight
// returns (ProblemNone, "", err) for it.
func Preflight(ctx context.Context, r cmdrun.Runner) (problem PreflightProblem, detail string, err error) {
	if _, err := r.Run(ctx, "gh", "--version"); err != nil {
		if aborted(err) {
			return ProblemNone, "", err
		}
		var e *cmdrun.Error
		if errors.As(err, &e) && e.ExitCode == -1 {
			return ProblemNoGH, "", nil
		}
	}
	steps := []struct {
		problem PreflightProblem
		args    []string
		name    string
	}{
		{ProblemNoGitRepo, []string{"rev-parse", "--show-toplevel"}, "git"},
		{ProblemNoAuth, []string{"auth", "status"}, "gh"},
		{ProblemNoRemote, []string{"repo", "view", "--json", "nameWithOwner"}, "gh"},
	}
	for _, s := range steps {
		if _, err := r.Run(ctx, s.name, s.args...); err != nil {
			if aborted(err) {
				return ProblemNone, "", err
			}
			return s.problem, errDetail(err), nil
		}
	}
	return ProblemNone, "", nil
}

// errDetail is the first non-empty line of a failed command's stderr (or of
// another error's text), cleaned for the terminal.
func errDetail(err error) string {
	text := err.Error()
	var e *cmdrun.Error
	if errors.As(err, &e) {
		text = e.Stderr
	}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(safe.CleanLine(line)); line != "" {
			return line
		}
	}
	return ""
}

// aborted reports whether err is a cmdrun.Error ended by the context.
func aborted(err error) bool {
	var e *cmdrun.Error
	return errors.As(err, &e) && e.Cause != nil
}
