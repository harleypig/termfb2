//go:build !windows

package tui

import "testing"

func TestUnusableTermReason(t *testing.T) {
	tests := []struct{ termType, want string }{
		{"dumb", `no usable terminal: TERM is "dumb"`},
		{"no-such-terminal", `no usable terminal: TERM is "no-such-terminal"`},
		{"", "no usable terminal: TERM is not set"},
		{"with space", `no usable terminal: TERM is "with space"`},
	}
	for _, tt := range tests {
		if got := unusableTermReason(tt.termType); got != tt.want {
			t.Errorf("unusableTermReason(%q) = %q, want %q", tt.termType, got, tt.want)
		}
	}
}
