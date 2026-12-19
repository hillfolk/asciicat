package kit

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActionTimeoutIsLong(t *testing.T) {
	assert.Equal(t, 10*time.Minute, ActionTimeout)
	assert.Greater(t, ActionTimeout, QueryTimeout)
}

func TestRunActionUsesActionTimeout(t *testing.T) {
	sentinel := errors.New("boom")
	var dl time.Time
	var hasDL bool
	cmd := RunAction(func(ctx context.Context) error {
		dl, hasDL = ctx.Deadline()
		return sentinel
	}, func(err error) tea.Msg { return err })
	msg := cmd()
	require.True(t, hasDL)
	assert.WithinDuration(t, time.Now().Add(ActionTimeout), dl, 5*time.Second)
	err, ok := msg.(error)
	require.True(t, ok)
	assert.ErrorIs(t, err, sentinel)
}

func TestRunBulkItemDeadlineIsActionTimeout(t *testing.T) {
	var dls []time.Time
	RunBulk(context.Background(), "t", []BulkItem{{ID: "1"}, {ID: "2"}}, func(c context.Context, _ string) error {
		dl, ok := c.Deadline()
		require.True(t, ok)
		dls = append(dls, dl)
		return nil
	})()
	require.Len(t, dls, 2)
	for _, dl := range dls {
		assert.WithinDuration(t, time.Now().Add(ActionTimeout), dl, 5*time.Second)
	}
}

func TestRunBulkCancelLetsRunningItemFinish(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	items := []BulkItem{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}}
	var calls []string
	m := RunBulk(ctx, "t", items, func(c context.Context, id string) error {
		calls = append(calls, id)
		if id == "2" {
			cancel() // esc while item 2 is running
			if c.Err() != nil {
				return c.Err() // the running item must not be killed
			}
		}
		return nil
	})().(BulkDoneMsg)
	assert.Equal(t, []string{"1", "2"}, calls)
	assert.Equal(t, []string{"1", "2"}, m.Result.Done, "item 2 completes and counts as done")
	assert.Empty(t, m.Result.Failed)
	assert.Equal(t, 2, m.Result.Skipped, "items 3 and 4 are skipped")
}
