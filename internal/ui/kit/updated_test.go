package kit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestUpdatedText(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 30, 0, 0, time.Local)
	assert.Empty(t, UpdatedText(time.Time{}, now))
	assert.Equal(t, "갱신 09:05:07", UpdatedText(time.Date(2026, 12, 20, 9, 5, 7, 0, time.Local), now))
	assert.Equal(t, "갱신 12-19 23:59", UpdatedText(time.Date(2026, 12, 19, 23, 59, 30, 0, time.Local), now))
}

func TestListMark(t *testing.T) {
	l := List{Markable: true}
	l.SetRows([]Row{{ID: "a", Text: "a"}, {ID: "b", Text: "b"}})
	l.Mark("b", "ghost")
	got := l.Marked()
	assert.Len(t, got, 1)
	assert.Equal(t, "b", got[0].ID)
}
