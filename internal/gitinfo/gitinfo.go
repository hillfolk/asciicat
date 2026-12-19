// Package gitinfo gathers repository, worktree and code information for display
// alongside an embedded terminal. The exec-backed Gather function is a thin
// shell over pure parsers (parseWorktrees, parseStatus, parseLog) so the parsing
// logic can be unit tested without a real git repository.
package gitinfo

import (
	"bufio"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/hillfolk/asciicat/internal/safe"
)

// Info is an immutable snapshot of repository and code state.
type Info struct {
	Root      string     // absolute path to the repository worktree root
	Branch    string     // current branch (or "HEAD" when detached)
	Head      string     // short commit hash of HEAD
	Worktrees []Worktree // linked worktrees, current one flagged
	Status    []FileStatus
	Commits   []Commit
	Langs     []LangStat
	Tracked   []string // repo-relative tracked file paths (git ls-files), capped
	// Err holds a non-fatal error encountered while gathering (e.g. not a git
	// repo). When set, the other fields may be partially populated.
	Err error
}

// Worktree is one entry from `git worktree list --porcelain`.
type Worktree struct {
	Path      string
	Branch    string // branch name, "(detached)", or "(bare)"
	Head      string // short hash
	IsCurrent bool
}

// FileStatus is one entry from `git status --porcelain`.
type FileStatus struct {
	Code string // two-char XY porcelain code, e.g. " M", "??", "A "
	Path string
}

// Commit is one entry from the recent git log.
type Commit struct {
	Hash    string
	Subject string
	When    string // human-relative time, e.g. "2 hours ago"
}

// LangStat aggregates file and line counts per extension.
type LangStat struct {
	Ext   string // file extension without dot, or "(none)"
	Files int
	Lines int
}

// Default limits keep Gather fast on large repositories.
const (
	defaultMaxCommits   = 8
	defaultMaxStatus    = 50
	defaultMaxFiles     = 20000
	defaultMaxFileBytes = 1 << 20 // 1 MiB; skip line-counting larger files
	defaultMaxLangs     = 8
	defaultMaxTracked   = 2000 // cap the selectable tracked-file list
)

const logSep = "\x1f" // ASCII unit separator, unlikely in commit subjects

// logFormat is the --pretty format parseLog understands.
const logFormat = "format:%h" + logSep + "%s" + logSep + "%cr"

// skipDirs are directory names excluded from the code walk.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true,
	"bin": true, ".idea": true, ".vscode": true, "build": true, "target": true,
}

// Gather collects a snapshot for dir. It never returns a nil *Info: on a fatal
// problem (dir is not inside a git repo) the returned Info has Err set and the
// returned error mirrors it, so callers may render partial data.
func Gather(ctx context.Context, dir string) (*Info, error) {
	info := &Info{}

	root, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		info.Err = errors.New("not a git repository: " + dir)
		return info, info.Err
	}
	info.Root = strings.TrimSpace(root)

	if branch, err := git(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		info.Branch = strings.TrimSpace(branch)
	}
	if head, err := git(ctx, dir, "rev-parse", "--short", "HEAD"); err == nil {
		info.Head = strings.TrimSpace(head)
	}
	if out, err := git(ctx, dir, "worktree", "list", "--porcelain"); err == nil {
		info.Worktrees = parseWorktrees(out, info.Root)
	}
	if out, err := git(ctx, dir, "status", "--porcelain"); err == nil {
		info.Status = parseStatus(out, defaultMaxStatus)
	}
	if out, err := git(ctx, dir, "log", "-n", strconv.Itoa(defaultMaxCommits),
		"--pretty="+logFormat); err == nil {
		info.Commits = parseLog(out)
	}
	if out, err := git(ctx, dir, "ls-files"); err == nil {
		info.Tracked = parseLines(out, defaultMaxTracked)
	}
	info.Langs = walkLangs(ctx, info.Root, defaultMaxFiles, defaultMaxLangs)

	return info, nil
}

// parseLines splits newline-separated command output into non-empty trimmed
// entries, capped at max (0 means unlimited).
func parseLines(out string, max int) []string {
	var res []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		res = append(res, safe.CleanLine(line))
		if max > 0 && len(res) >= max {
			break
		}
	}
	return res
}

// readOnlyPrefix hardens read-only git calls: no fsmonitor daemon is started
// and the index is not refreshed (no lock files are taken).
func readOnlyPrefix() []string {
	return []string{"-c", "core.fsmonitor=false", "--no-optional-locks"}
}

// git runs a git command in dir and returns stdout. stderr is discarded; a
// non-zero exit yields an error.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append(append(readOnlyPrefix(), "-C", dir), args...)...)
	out, err := cmd.Output()
	return string(out), err
}

// parseWorktrees parses `git worktree list --porcelain` output. Blocks are
// separated by blank lines; each block has "worktree <path>", "HEAD <hash>" and
// either "branch refs/heads/<name>", "detached", or "bare".
func parseWorktrees(out, currentRoot string) []Worktree {
	var res []Worktree
	var cur *Worktree
	flush := func() {
		if cur != nil {
			res = append(res, *cur)
			cur = nil
		}
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			p := strings.TrimPrefix(line, "worktree ")
			cur = &Worktree{Path: safe.CleanLine(p), Branch: "(detached)", IsCurrent: sameDir(p, currentRoot)}
		case cur == nil:
			// ignore stray lines before the first worktree entry
		case strings.HasPrefix(line, "HEAD "):
			h := strings.TrimPrefix(line, "HEAD ")
			if len(h) > 8 {
				h = h[:8]
			}
			cur.Head = safe.CleanLine(h)
		case strings.HasPrefix(line, "branch "):
			cur.Branch = safe.CleanLine(shortBranch(strings.TrimPrefix(line, "branch ")))
		case line == "detached":
			cur.Branch = "(detached)"
		case line == "bare":
			cur.Branch = "(bare)"
		}
	}
	flush()
	return res
}

// parseStatus parses `git status --porcelain` output, capping the result at max
// entries (0 means unlimited).
func parseStatus(out string, max int) []FileStatus {
	var res []FileStatus
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if len(line) < 4 {
			continue
		}
		res = append(res, FileStatus{Code: line[:2], Path: safe.CleanLine(strings.TrimSpace(line[3:]))})
		if max > 0 && len(res) >= max {
			break
		}
	}
	return res
}

// parseLog parses the unit-separated log format emitted by Gather.
func parseLog(out string) []Commit {
	var res []Commit
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, logSep, 3)
		if len(parts) != 3 {
			continue
		}
		res = append(res, Commit{Hash: safe.CleanLine(parts[0]), Subject: safe.CleanLine(parts[1]), When: safe.CleanLine(parts[2])})
	}
	return res
}

// walkLangs walks root counting files and lines per extension, returning the top
// maxLangs extensions sorted by line count (descending). The walk aborts early
// if ctx is cancelled (e.g. the refresh deadline elapses on a large repo).
func walkLangs(ctx context.Context, root string, maxFiles, maxLangs int) []LangStat {
	if root == "" {
		return nil
	}
	type agg struct{ files, lines int }
	byExt := map[string]*agg{}
	scanned := 0

	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries
		}
		if ctx.Err() != nil {
			return filepath.SkipAll // refresh deadline elapsed
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if scanned >= maxFiles {
			return filepath.SkipAll
		}
		scanned++

		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
		if ext == "" {
			ext = "(none)"
		}
		a := byExt[ext]
		if a == nil {
			a = &agg{}
			byExt[ext] = a
		}
		a.files++
		a.lines += countLines(path)
		return nil
	})

	res := make([]LangStat, 0, len(byExt))
	for ext, a := range byExt {
		res = append(res, LangStat{Ext: ext, Files: a.files, Lines: a.lines})
	}
	res = sortLangs(res)
	if maxLangs > 0 && len(res) > maxLangs {
		res = res[:maxLangs]
	}
	return res
}

// sortLangs orders language stats by lines desc, then files desc, then name, so
// the ordering is deterministic (testable).
func sortLangs(in []LangStat) []LangStat {
	sort.Slice(in, func(i, j int) bool {
		if in[i].Lines != in[j].Lines {
			return in[i].Lines > in[j].Lines
		}
		if in[i].Files != in[j].Files {
			return in[i].Files > in[j].Files
		}
		return in[i].Ext < in[j].Ext
	})
	return in
}

// countLines returns the number of newline-terminated lines in path, or 0 for
// files that are not regular, too large, or unreadable. The IsRegular guard is
// important: a named pipe (FIFO) reports size 0 and would otherwise block
// forever in os.Open/Scanner when no writer is attached.
func countLines(path string) int {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > defaultMaxFileBytes {
		return 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }()

	count := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		count++
	}
	return count
}

// shortBranch turns "refs/heads/main" into "main".
func shortBranch(ref string) string {
	ref = strings.TrimSpace(ref)
	return strings.TrimPrefix(ref, "refs/heads/")
}

// sameDir reports whether two paths refer to the same directory after cleaning.
func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ca, err1 := filepath.Abs(filepath.Clean(a))
	cb, err2 := filepath.Abs(filepath.Clean(b))
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ca == cb
}
