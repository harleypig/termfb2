package app

import (
	"testing"
	"time"
)

// The test hook SaveIntervalEnv shortens the save while reading for a
// terminal test (#160), and only that: a duration from minSaveInterval up
// to saveInterval is taken, and anything else - empty, not a duration, too
// short, longer than the real interval, negative - leaves saveInterval, so
// that a stray value can neither stop the saving nor make it rarer. Goes
// red if a value outside the bounds is taken, or one inside is not.
func TestSaveIntervalFrom(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  time.Duration
	}{
		{"", saveInterval},
		{"2s", 2 * time.Second},
		{"100ms", 100 * time.Millisecond},
		{"30s", saveInterval},
		{" 2s ", saveInterval},
		{"99ms", saveInterval},
		{"31s", saveInterval},
		{"1h", saveInterval},
		{"0", saveInterval},
		{"-2s", saveInterval},
		{"2", saveInterval},
		{"soon", saveInterval},
	} {
		if got := saveIntervalFrom(tt.value); got != tt.want {
			t.Errorf("saveIntervalFrom(%q) = %v, want %v", tt.value, got, tt.want)
		}
	}
}
