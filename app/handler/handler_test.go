package handler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/progress"
)

// stepCounts mirrors the demo pipeline defined in SampleHandler.Handle.
var stepCounts = []struct {
	name  string
	count int
}{
	{"fetch source", 12},
	{"transform", 12},
	{"validate", 8},
	{"publish", 4},
}

func TestSampleHandler_EmitsStepSequence(t *testing.T) {
	rec := progress.NewRecordingReporter()

	err := NewSampleHandler().Handle(context.Background(), rec)
	require.NoError(t, err)

	events := rec.Events()
	require.NotEmpty(t, events)

	// First event starts the first step; last event is Done.
	assert.Equal(t, progress.KindStart, events[0].Kind)
	assert.Equal(t, progress.KindDone, events[len(events)-1].Kind)

	// Each step must Start, Advance exactly count times, then Complete, in order.
	i := 0
	totalAdvance := 0
	for _, st := range stepCounts {
		require.Less(t, i, len(events), "ran out of events at step %q", st.name)
		assert.Equal(t, progress.KindStart, events[i].Kind)
		assert.Equal(t, st.name, events[i].Name)
		assert.Equal(t, st.count, events[i].Total)
		i++
		for j := 0; j < st.count; j++ {
			assert.Equal(t, progress.KindAdvance, events[i].Kind, "step %q advance %d", st.name, j)
			i++
		}
		assert.Equal(t, progress.KindComplete, events[i].Kind, "step %q complete", st.name)
		i++
		totalAdvance += st.count
	}

	assert.Equal(t, len(stepCounts), rec.Count(progress.KindStart))
	assert.Equal(t, len(stepCounts), rec.Count(progress.KindComplete))
	assert.Equal(t, totalAdvance, rec.Count(progress.KindAdvance))
	assert.Equal(t, 1, rec.Count(progress.KindDone))
	assert.Equal(t, 0, rec.Count(progress.KindFail))
}

func TestSampleHandler_CancelledContext(t *testing.T) {
	rec := progress.NewRecordingReporter()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel before running

	err := NewSampleHandler().Handle(ctx, rec)

	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)

	// On cancellation the handler reports a failure and never signals Done.
	assert.Equal(t, 1, rec.Count(progress.KindFail))
	assert.Equal(t, 0, rec.Count(progress.KindDone))
}
