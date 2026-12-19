package code

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestUpdatedAtIsSetByASuccessfulLoadOnly(t *testing.T) {

	e := newEnv(t)
	assert.True(t, e.t.UpdatedAt().IsZero(), "nothing loaded yet")
	before := time.Now()
	e.load(t)
	got := e.t.UpdatedAt()
	assert.False(t, got.Before(before))
	assert.False(t, got.After(time.Now()))
}
