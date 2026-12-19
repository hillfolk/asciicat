package cmdrun

import (
	"context"
	"slices"
	"sync"
)

// Fake is a Runner for tests. It records every call and answers via Reply.
type Fake struct {
	Reply func(call []string) ([]byte, error) // call = name + args; nil Reply returns (nil, nil)

	mu    sync.Mutex
	calls [][]string
}

// Run records the call and returns Reply's answer.
func (f *Fake) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	call := append([]string{name}, args...)
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
	if f.Reply == nil {
		return nil, nil
	}
	return f.Reply(slices.Clone(call))
}

// Calls returns a copy of the recorded calls; safe for concurrent use.
func (f *Fake) Calls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([][]string, len(f.calls))
	for i, c := range f.calls {
		out[i] = slices.Clone(c)
	}
	return out
}
