package handler

import (
	"context"
	"time"

	"github.com/hillfolk/asciicat/internal/progress"
)

type SampleHandler struct{}

func NewSampleHandler() *SampleHandler {
	return &SampleHandler{}
}

func (s *SampleHandler) Handle(ctx context.Context, r progress.Reporter) error {
	steps := []struct {
		name  string
		count int
		per   time.Duration
	}{
		{"fetch source", 12, 80 * time.Millisecond},
		{"transform", 12, 60 * time.Millisecond},
		{"validate", 8, 120 * time.Millisecond},
		{"publish", 4, 200 * time.Millisecond},
	}
	for _, st := range steps {
		r.StartStep(st.name, st.count)
		for i := 0; i < st.count; i++ {
			select {
			case <-ctx.Done():
				r.Fail(ctx.Err())
				return ctx.Err()
			case <-time.After(st.per):
				r.Advance()
			}
		}
		r.CompleteStep()
	}
	r.Done()
	return nil
}
