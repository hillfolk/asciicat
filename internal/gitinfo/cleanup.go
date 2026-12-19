package gitinfo

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/hillfolk/asciicat/internal/safe"
)

// ErrNoBase is returned when no branch to compare merged branches against is found.
var ErrNoBase = errors.New("no default branch found")

// Worktrees lists the repository's worktrees, the main one first.
func (o *Ops) Worktrees(ctx context.Context) ([]Worktree, error) {
	out, err := o.readOnly(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	return parseWorktrees(out, o.Dir), nil
}

// WorktreeStatus returns `git status --short` of the worktree at path.
func (o *Ops) WorktreeStatus(ctx context.Context, path string) (safe.Text, error) {
	if err := checkArg("worktree", path); err != nil {
		return "", err
	}
	out, err := o.R.Run(ctx, "git", "-c", "core.fsmonitor=false", "--no-optional-locks", "-C", path, "status", "--short")
	return safe.Text(safe.CleanText(string(out))), err
}

// DefaultBase names the ref merged branches are measured against: the remote's
// default branch ("origin/main") when known, else a local main or master.
func (o *Ops) DefaultBase(ctx context.Context) (string, error) {
	if out, err := o.readOnly(ctx, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if ref := strings.TrimSpace(out); ref != "" && !strings.HasPrefix(ref, "-") {
			return safe.CleanLine(ref), nil
		}
	}
	for _, name := range []string{"main", "master"} {
		if _, err := o.readOnly(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+name); err == nil {
			return name, nil
		}
	}
	return "", ErrNoBase
}

// MergedBranches lists the local branches whose tip is reachable from base.
func (o *Ops) MergedBranches(ctx context.Context, base string) ([]string, error) {
	if err := checkArg("branch", base); err != nil {
		return nil, err
	}
	out, err := o.readOnly(ctx, "branch", "--merged", base, "--format=%(refname:short)")
	if err != nil {
		return nil, err
	}
	var res []string
	for _, line := range strings.Split(out, "\n") {
		if name := strings.TrimSpace(line); name != "" && !strings.HasPrefix(name, "(") {
			res = append(res, safe.CleanLine(name))
		}
	}
	return res, nil
}

var wasRe = regexp.MustCompile(`\(was ([0-9a-f]+)\)`)

// DeleteBranch deletes the local branch name. Without force git refuses a
// branch that is not fully merged. was is the deleted tip's short hash ("" when
// git did not report it), which is what brings the branch back.
func (o *Ops) DeleteBranch(ctx context.Context, name string, force bool) (was string, err error) {
	if err := checkArg("branch", name); err != nil {
		return "", err
	}
	flag := "-d"
	if force {
		flag = "-D"
	}
	out, err := o.R.Run(ctx, "git", "-C", o.Dir, "branch", flag, "--", name)
	if err != nil {
		return "", err
	}
	if m := wasRe.FindSubmatch(out); m != nil {
		was = string(m[1])
	}
	return was, nil
}

// RemoveWorktree removes the linked worktree at path. git refuses when it holds
// modified or untracked files; nothing is forced.
func (o *Ops) RemoveWorktree(ctx context.Context, path string) error {
	if err := checkArg("worktree", path); err != nil {
		return err
	}
	return o.userRun(ctx, "worktree", "remove", "--", path)
}

// PruneWorktrees drops the registrations of worktrees whose directory is gone.
func (o *Ops) PruneWorktrees(ctx context.Context) error {
	return o.userRun(ctx, "worktree", "prune")
}

// BranchTips maps each local branch name to the full hash of its tip.
func (o *Ops) BranchTips(ctx context.Context) (map[string]string, error) {
	out, err := o.readOnly(ctx, "show-ref", "--heads")
	if err != nil {
		return nil, err
	}
	tips := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		hash, ref, ok := strings.Cut(strings.TrimSpace(line), " ")
		if name, isHead := strings.CutPrefix(ref, "refs/heads/"); ok && isHead {
			tips[name] = hash
		}
	}
	return tips, nil
}
