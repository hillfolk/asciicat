package kit

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	"github.com/hillfolk/asciicat/internal/safe"
)

// readFileMaxBytes caps how much of a file ReadFile reads.
const readFileMaxBytes = 2 << 20 // 2 MiB

var (
	errOutsideRoot = i18n.Err("저장소 밖의 경로입니다")
	errNotRegular  = i18n.Err("일반 파일이 아닙니다")
)

// resolveInRoot returns the real path of root/rel after rejecting absolute
// paths, ".." escapes and symlinks that leave the (resolved) root.
func resolveInRoot(root, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) {
		return "", errOutsideRoot
	}
	clean := filepath.Clean(rel)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errOutsideRoot
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	realFull, err := filepath.EvalSymlinks(filepath.Join(root, clean))
	if err != nil {
		return "", err
	}
	back, err := filepath.Rel(realRoot, realFull)
	if err != nil || back == ".." || strings.HasPrefix(back, ".."+string(filepath.Separator)) {
		return "", errOutsideRoot
	}
	return realFull, nil
}

// ReadFile reads root/rel for display. It reads at most 2 MiB, reports a file
// containing a NUL byte as binary (no lines), cuts the result at MaxPagerLines
// lines and sanitizes every line with safe.CleanText (tabs are kept for the
// pager to expand). rel must stay inside root, also after resolving symlinks.
// It does blocking I/O: call it from a tea.Cmd.
func ReadFile(root, rel string) (lines []string, binary, truncated bool, err error) {
	full, err := resolveInRoot(root, rel)
	if err != nil {
		return nil, false, false, err
	}
	st, err := os.Stat(full)
	if err != nil {
		return nil, false, false, err
	}
	if !st.Mode().IsRegular() {
		return nil, false, false, errNotRegular
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, false, false, err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, readFileMaxBytes+1))
	if err != nil {
		return nil, false, false, err
	}
	if len(data) > readFileMaxBytes {
		data, truncated = data[:readFileMaxBytes], true
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, true, false, nil
	}
	lines = strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1] // the newline that ends the last line
	}
	if len(lines) > MaxPagerLines {
		lines, truncated = lines[:MaxPagerLines], true
	}
	for i := range lines {
		lines[i] = safe.CleanText(lines[i])
	}
	return lines, false, truncated, nil
}
