package code

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// deadlineRunner records how far away each call's deadline was.
type deadlineRunner struct {
	next cmdrun.Runner
	mu   sync.Mutex
	left map[string]time.Duration
}

func (r *deadlineRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if dl, ok := ctx.Deadline(); ok {
		r.mu.Lock()
		r.left[strings.Join(append([]string{name}, args...), " ")] = time.Until(dl)
		r.mu.Unlock()
	}
	return r.next.Run(ctx, name, args...)
}

func (r *deadlineRunner) find(sub string) (time.Duration, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for call, d := range r.left {
		if strings.Contains(call, sub) {
			return d, true
		}
	}
	return 0, false
}

func TestMutatingCallsUseActionTimeout(t *testing.T) {
	e := newEnv(t)
	rec := &deadlineRunner{next: e.f, left: map[string]time.Duration{}}
	e.t.d.Git = &gitinfo.Ops{R: rec, Dir: "d"}
	e.load(t)
	drain(t, e.t, confirmFor(t, e, "P").Run(0, false))
	e.press(t, "p")

	for _, sub := range []string{"-C d push", "pull --ff-only"} {
		left, ok := rec.find(sub)
		require.True(t, ok, sub)
		assert.Greater(t, left, kit.QueryTimeout, sub)
		assert.InDelta(t, float64(kit.ActionTimeout), float64(left), float64(5*time.Second), sub)
	}
	left, ok := rec.find("rev-parse --abbrev-ref HEAD")
	require.True(t, ok)
	assert.LessOrEqual(t, left, kit.QueryTimeout, "queries keep the query timeout")
}
