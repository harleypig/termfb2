//go:build !windows

package teaui

import "testing"

// A terminal that says of itself that it cannot be drawn on, or does not say
// what it is, is refused with a reason that names what is known; every other
// type is taken, also one no database has heard of.
func TestUnusableTerm(t *testing.T) {
	for termType, want := range map[string]string{
		"":     "no usable terminal: TERM is not set",
		"dumb": `no usable terminal: TERM is "dumb"`,
	} {
		err := unusableTerm(termType)
		if err == nil || err.Error() != want {
			t.Errorf("unusableTerm(%q) = %v, want %q", termType, err, want)
		}
	}

	for _, termType := range []string{
		"xterm", "xterm-256color", "screen", "screen-256color", "tmux-256color", "linux", "vt100",
		"alacritty", "foot", "xterm-kitty", "no-such-terminal",
	} {
		if err := unusableTerm(termType); err != nil {
			t.Errorf("unusableTerm(%q) = %v, want a terminal that can be used", termType, err)
		}
	}
}
