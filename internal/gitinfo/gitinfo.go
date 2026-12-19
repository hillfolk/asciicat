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
	// StatusTruncated, CommitsTruncated and TrackedTruncated report that the
	// repository holds more entries than Status, Commits and Tracked show.
	StatusTruncated  bool
	CommitsTruncated bool
	TrackedTruncated bool
	// UnsafeTracked holds the Tracked entries whose real name differs from the
	// sanitized one; they must not be opened.
	UnsafeTracked map[string]bool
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
	Main      bool // the repository's main worktree (always listed first)
	Locked    bool
	Prunable  bool // its directory is gone; only the registration is left
}

// FileStatus is one entry from `git status --porcelain -z`.
type FileStatus struct {
	Code    string // two-char XY porcelain code, e.g. " M", "??", "A "
	Path    string // sanitized for display; the new path of a rename or copy
	OldPath string // sanitized source of a rename or copy, else ""
	// Unsafe is set when sanitizing changed the path (it holds control
	// characters), so Path no longer names the real file and must not be opened.
	Unsafe bool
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

// Options bounds what GatherWith collects. A cap of 0 means unlimited.
type Options struct {
	MaxCommits, MaxStatus, MaxTracked int
	SkipLangs                         bool // do not walk the tree counting lines per language
	SkipWorktrees                     bool // do not run `git worktree list`
}

// DefaultOptions are the limits Gather uses.
func DefaultOptions() Options {
	return Options{MaxCommits: defaultMaxCommits, MaxStatus: defaultMaxStatus, MaxTracked: defaultMaxTracked}
}

// Gather collects a snapshot for dir with DefaultOptions. It never returns a
// nil *Info: on a fatal problem (dir is not inside a git repo) the returned
// Info has Err set and the returned error mirrors it, so callers may render
// partial data.
func Gather(ctx context.Context, dir string) (*Info, error) {
	return GatherWith(ctx, dir, DefaultOptions())
}

// GatherWith is Gather with explicit limits. Each capped list reads one
// record more than its cap so the matching *Truncated flag is exact.
func GatherWith(ctx context.Context, dir string, opt Options) (*Info, error) {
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
	if !opt.SkipWorktrees {
		if out, err := git(ctx, dir, "worktree", "list", "--porcelain"); err == nil {
			info.Worktrees = parseWorktrees(out, info.Root)
		}
	}
	if out, err := git(ctx, dir, "status", "--porcelain=v1", "-z"); err == nil {
		info.Status, info.StatusTruncated = parseStatus(out, opt.MaxStatus)
	}
	logArgs := []string{"log", "--pretty=" + logFormat}
	if opt.MaxCommits > 0 {
		logArgs = append(logArgs, "-n", strconv.Itoa(opt.MaxCommits+1))
	}
	if out, err := git(ctx, dir, logArgs...); err == nil {
		info.Commits = parseLog(out)
		if opt.MaxCommits > 0 && len(info.Commits) > opt.MaxCommits {
			info.Commits, info.CommitsTruncated = info.Commits[:opt.MaxCommits], true
		}
	}
	if out, err := git(ctx, dir, "ls-files", "-z"); err == nil {
		info.Tracked, info.UnsafeTracked, info.TrackedTruncated = parseTracked(out, opt.MaxTracked)
	}
	if !opt.SkipLangs {
		info.Langs = walkLangs(ctx, info.Root, defaultMaxFiles, defaultMaxLangs)
	}

	return info, nil
}

// parseTracked splits `git ls-files -z` output into sanitized paths, capped at
// max (0 means unlimited); truncated reports that more paths followed. The set
// holds the sanitized paths whose real name held control characters.
func parseTracked(out string, max int) (paths []string, unsafe map[string]bool, truncated bool) {
	for _, p := range strings.Split(out, "\x00") {
		if p == "" {
			continue
		}
		if max > 0 && len(paths) >= max {
			return paths, unsafe, true
		}
		clean := safe.CleanLine(p)
		if clean != p {
			if unsafe == nil {
				unsafe = map[string]bool{}
			}
			unsafe[clean] = true
		}
		paths = append(paths, clean)
	}
	return paths, unsafe, false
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
		case line == "locked" || strings.HasPrefix(line, "locked "):
			cur.Locked = true
		case line == "prunable" || strings.HasPrefix(line, "prunable "):
			cur.Prunable = true
		}
	}
	flush()
	if len(res) > 0 {
		res[0].Main = true
	}
	return res
}

// parseStatus parses `git status --porcelain=v1 -z` output: NUL-terminated
// "XY path" records, where a rename or copy is followed by one more NUL field
// holding the old path. The result is capped at max entries (0 means
// unlimited); truncated reports that more records followed.
func parseStatus(out string, max int) (res []FileStatus, truncated bool) {
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		rec := fields[i]
		if len(rec) < 4 {
			continue
		}
		if max > 0 && len(res) >= max {
			return res, true
		}
		fs := FileStatus{Code: rec[:2]}
		raw := rec[3:]
		fs.Path = safe.CleanLine(raw)
		fs.Unsafe = fs.Path != raw
		if strings.ContainsAny(fs.Code, "RC") && i+1 < len(fields) {
			i++
			old := fields[i]
			fs.OldPath = safe.CleanLine(old)
			fs.Unsafe = fs.Unsafe || fs.OldPath != old
		}
		res = append(res, fs)
	}
	return res, false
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
