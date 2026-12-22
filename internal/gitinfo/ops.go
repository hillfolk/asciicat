package gitinfo

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hillfolk/asciicat/internal/cmdrun"
	"github.com/hillfolk/asciicat/internal/safe"
)

// Ops runs git operations in Dir through R.
type Ops struct {
	R   cmdrun.Runner
	Dir string
}

// Branch is one local or remote-only branch.
type Branch struct {
	Name     string // sanitized; remote-only branches are "origin/x" with Remote true
	Remote   bool
	Current  bool
	Upstream string // "" when none
	Worktree string // path when checked out in another worktree
	Subject  string
}

const branchFormat = "%(refname)%1f%(upstream:short)%1f%(HEAD)%1f%(worktreepath)%1f%(subject)"

// readOnly runs a hardened, read-only git command.
func (o *Ops) readOnly(ctx context.Context, args ...string) (string, error) {
	full := append([]string{"-c", "core.fsmonitor=false", "--no-optional-locks", "-C", o.Dir}, args...)
	out, err := o.R.Run(ctx, "git", full...)
	return string(out), err
}

// userRun runs a git command exactly like the user's own git would.
func (o *Ops) userRun(ctx context.Context, args ...string) error {
	_, err := o.R.Run(ctx, "git", append([]string{"-C", o.Dir}, args...)...)
	return err
}

// checkArg rejects values that git would parse as an option.
func checkArg(kind, v string) error {
	if v == "" || strings.HasPrefix(v, "-") {
		return fmt.Errorf("invalid %s %q", kind, v)
	}
	return nil
}

// Branches lists local branches first, then remote-only ones.
func (o *Ops) Branches(ctx context.Context) ([]Branch, error) {
	out, err := o.readOnly(ctx, "for-each-ref", "--format="+branchFormat, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	return parseBranches(out, o.Dir), nil
}

// parseBranches parses for-each-ref output in branchFormat. Remote branches
// that have a local branch of the same name, and origin/HEAD, are dropped.
func parseBranches(out, currentRoot string) []Branch {
	var local, remote []Branch
	localNames := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		// The subject is last and may itself hold the separator.
		parts := strings.SplitN(strings.TrimRight(line, "\r"), "\x1f", 5)
		if len(parts) != 5 {
			continue
		}
		ref, upstream, head, wt, subject := parts[0], parts[1], parts[2], parts[3], parts[4]
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			b := Branch{
				Name:     safe.CleanLine(strings.TrimPrefix(ref, "refs/heads/")),
				Current:  strings.TrimSpace(head) == "*",
				Upstream: safe.CleanLine(upstream),
				Subject:  safe.CleanLine(subject),
			}
			if wt != "" && !b.Current && !sameDir(wt, currentRoot) {
				b.Worktree = safe.CleanLine(wt)
			}
			localNames[strings.TrimPrefix(ref, "refs/heads/")] = true
			local = append(local, b)
		case strings.HasPrefix(ref, "refs/remotes/"):
			name := strings.TrimPrefix(ref, "refs/remotes/")
			_, short, ok := strings.Cut(name, "/")
			if !ok || short == "HEAD" {
				continue
			}
			remote = append(remote, Branch{
				Name:    safe.CleanLine(name),
				Remote:  true,
				Subject: safe.CleanLine(subject),
			})
		}
	}
	res := local
	for _, b := range remote {
		_, short, _ := strings.Cut(b.Name, "/")
		if localNames[short] {
			continue
		}
		res = append(res, b)
	}
	return res
}

// Current returns the checked-out branch ("HEAD" when detached) and its
// ahead/behind counts against the upstream. A missing upstream is not an error.
func (o *Ops) Current(ctx context.Context) (branch string, ahead, behind int, hasUpstream bool, err error) {
	out, err := o.readOnly(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", 0, 0, false, err
	}
	branch = safe.CleanLine(strings.TrimSpace(out))
	if branch == "HEAD" {
		return branch, 0, 0, false, nil
	}
	out, err = o.readOnly(ctx, "rev-list", "--left-right", "--count", "@{u}...HEAD")
	if err != nil {
		return branch, 0, 0, false, nil
	}
	f := strings.Fields(out)
	if len(f) != 2 {
		return branch, 0, 0, false, nil
	}
	behind, err1 := strconv.Atoi(f[0])
	ahead, err2 := strconv.Atoi(f[1])
	if err1 != nil || err2 != nil {
		return branch, 0, 0, false, nil
	}
	return branch, ahead, behind, true, nil
}

// ChangedCount is the number of entries `git status` reports: modified, staged
// and untracked paths (an untracked directory counts once).
func (o *Ops) ChangedCount(ctx context.Context) (int, error) {
	out, err := o.readOnly(ctx, "status", "--porcelain")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n, nil
}

// Show returns `git show --stat --patch` for a commit.
func (o *Ops) Show(ctx context.Context, hash string) (safe.Text, error) {
	if err := checkArg("hash", hash); err != nil {
		return "", err
	}
	out, err := o.readOnly(ctx, "show", "--no-color", "--no-ext-diff", "--no-textconv", "--stat", "--patch", hash)
	if err != nil {
		return "", err
	}
	return safe.Text(safe.CleanText(out)), nil
}

// Diff returns the diff of path against HEAD.
func (o *Ops) Diff(ctx context.Context, path string) (safe.Text, error) {
	out, err := o.readOnly(ctx, "diff", "--no-color", "--no-ext-diff", "--no-textconv", "HEAD", "--", path)
	if err != nil {
		return "", err
	}
	return safe.Text(safe.CleanText(out)), nil
}

// Log returns up to n commits reachable from ref.
func (o *Ops) Log(ctx context.Context, ref string, n int) ([]Commit, error) {
	if err := checkArg("ref", ref); err != nil {
		return nil, err
	}
	out, err := o.readOnly(ctx, "log", "-n", strconv.Itoa(n), "--pretty="+logFormat, ref, "--")
	if err != nil {
		return nil, err
	}
	return parseLog(out), nil
}

// Switch checks out b; a remote-only branch gets a tracking local branch.
func (o *Ops) Switch(ctx context.Context, b Branch) error {
	if err := checkArg("branch", b.Name); err != nil {
		return err
	}
	if b.Remote {
		return o.userRun(ctx, "switch", "--track", b.Name)
	}
	return o.userRun(ctx, "switch", b.Name)
}

// Pull fast-forwards the current branch.
func (o *Ops) Pull(ctx context.Context) error {
	return o.userRun(ctx, "pull", "--ff-only")
}

// Push pushes the current branch, optionally creating the upstream on origin.
func (o *Ops) Push(ctx context.Context, branch string, setUpstream bool) error {
	if !setUpstream {
		return o.userRun(ctx, "push")
	}
	if err := checkArg("branch", branch); err != nil {
		return err
	}
	return o.userRun(ctx, "push", "--set-upstream", "origin", branch)
}

// GraphLine is one line of the commit graph. Lines that only continue the
// graph's edges have an empty Hash.
type GraphLine struct {
	Graph   string   // the edge drawing, e.g. "| * "
	Hash    string   // abbreviated hash, "" on a connector line
	Refs    []string // decorations such as "HEAD -> main", "origin/main", "tag: v1"
	Subject string
	When    string
}

const graphFormat = "%x1f%h%x1f%D%x1f%s%x1f%cr"

// Graph returns up to n commits of every branch as a drawn graph, newest first.
func (o *Ops) Graph(ctx context.Context, n int) ([]GraphLine, error) {
	out, err := o.readOnly(ctx, "-c", "log.showSignature=false", "log", "--graph", "--all", "--date-order",
		"--no-color", "-n", strconv.Itoa(n), "--pretty=format:"+graphFormat)
	if err != nil {
		return nil, err
	}
	return parseGraph(out), nil
}

// parseGraph parses `git log --graph` output in graphFormat; every field is sanitized.
func parseGraph(out string) []GraphLine {
	var lines []GraphLine
	for _, raw := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if raw == "" {
			continue
		}
		f := strings.SplitN(raw, "\x1f", 5)
		gl := GraphLine{Graph: safe.CleanLine(strings.TrimRight(f[0], " "))}
		if len(f) == 5 {
			gl.Hash = safe.CleanLine(f[1])
			for _, r := range strings.Split(f[2], ", ") {
				if r = safe.CleanLine(strings.TrimSpace(r)); r != "" {
					gl.Refs = append(gl.Refs, r)
				}
			}
			gl.Subject = safe.CleanLine(f[3])
			gl.When = safe.CleanLine(f[4])
		}
		lines = append(lines, gl)
	}
	return lines
}
