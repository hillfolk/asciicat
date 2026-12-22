// Package cmdrun runs external commands (gh, git) behind an interface so
// tests never touch the network or the real repository.
package cmdrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/hillfolk/asciicat/internal/i18n"

	"github.com/hillfolk/asciicat/internal/safe"
)

// Runner runs a command and returns its stdout.
type Runner interface {
	// Run returns stdout. On a non-zero exit it returns stdout AND a *Error.
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Error describes a failed command run.
type Error struct {
	Name     string
	Args     []string
	ExitCode int    // -1 when the process did not start or was killed
	Stderr   string // already passed through safe.CleanText
	Cause    error  // ctx.Err() when the context ended the command, else nil
}

// Unwrap returns Cause so errors.Is(err, context.DeadlineExceeded) works.
func (e *Error) Unwrap() error { return e.Cause }

// Error formats as "<name> <args[0]> <args[1]>: <FirstLine()>".
func (e *Error) Error() string {
	parts := []string{e.Name}
	parts = append(parts, e.Args[:min(len(e.Args), 2)]...)
	return strings.Join(parts, " ") + ": " + e.FirstLine()
}

// FirstLine returns "시간 초과" or "취소됨" when the context ended the command;
// otherwise the first non-empty stderr line, or "exit <code>" if stderr is empty.
func (e *Error) FirstLine() string {
	switch {
	case errors.Is(e.Cause, context.DeadlineExceeded):
		return i18n.T("시간 초과")
	case errors.Is(e.Cause, context.Canceled):
		return i18n.T("취소됨")
	}
	for _, line := range strings.Split(e.Stderr, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return fmt.Sprintf("exit %d", e.ExitCode)
}

// Exec runs real processes in Dir. The environment is inherited, plus
// GH_PROMPT_DISABLED=1, NO_COLOR=1, GH_PAGER=cat and GIT_TERMINAL_PROMPT=0.
type Exec struct{ Dir string }

// Run implements Runner.
func (x Exec) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = x.Dir
	cmd.Env = append(os.Environ(),
		"GH_PROMPT_DISABLED=1",
		"NO_COLOR=1",
		"GH_PAGER=cat",
		"GIT_TERMINAL_PROMPT=0",
	)
	// Do not wait forever on pipes held open by grandchildren after a kill.
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}
	e := &Error{Name: name, Args: args, ExitCode: -1, Stderr: safe.CleanText(stderr.String())}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		e.ExitCode = ee.ExitCode()
	}
	if strings.TrimSpace(e.Stderr) == "" && e.ExitCode == -1 {
		e.Stderr = safe.CleanText(err.Error())
	}
	e.Cause = ctx.Err()
	return stdout.Bytes(), e
}
