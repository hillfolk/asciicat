package actions

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestUpdatedAtIsSetByASuccessfulLoadOnly(t *testing.T) {
	failing := newEnv(t)
	failing.setReply(func(string) (string, error) { return "", errors.New("boom") })
	failing.load(t)
	assert.True(t, failing.t.(*tab).UpdatedAt().IsZero(), "a failed load leaves no time")

	e := newEnv(t)
	assert.True(t, e.t.(*tab).UpdatedAt().IsZero(), "nothing loaded yet")
	before := time.Now()
	e.load(t)
	got := e.t.(*tab).UpdatedAt()
	assert.False(t, got.Before(before))
	assert.False(t, got.After(time.Now()))
}
