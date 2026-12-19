package cmdrun

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecSuccess(t *testing.T) {
	out, err := Exec{}.Run(context.Background(), "sh", "-c", "printf hi")
	require.NoError(t, err)
	assert.Equal(t, "hi", string(out))
}

func TestExecFailureKeepsStdoutAndStderr(t *testing.T) {
	out, err := Exec{}.Run(context.Background(), "sh", "-c", "printf out; printf '\\nboom\\nmore' >&2; exit 8")
	var e *Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "out", string(out))
	assert.Equal(t, 8, e.ExitCode)
	assert.Equal(t, "boom", e.FirstLine())
}

func TestExecMissingBinary(t *testing.T) {
	_, err := Exec{}.Run(context.Background(), "definitely-not-a-binary-xyz")
	var e *Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, -1, e.ExitCode)
}

func TestExecHonorsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Exec{}.Run(ctx, "sleep", "5")
	require.Error(t, err)
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestExecTimeoutCause(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := Exec{}.Run(ctx, "sleep", "5")
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	var e *Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "시간 초과", e.FirstLine())
}

func TestExecCancelCause(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	_, err := Exec{}.Run(ctx, "sleep", "5")
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	var e *Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "취소됨", e.FirstLine())
}

func TestFakeRecordsCalls(t *testing.T) {
	f := &Fake{}
	_, _ = f.Run(context.Background(), "gh", "pr", "list")
	assert.Equal(t, [][]string{{"gh", "pr", "list"}}, f.Calls())
}
