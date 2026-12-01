package teaui

import (
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/x/term"
)

// terminal is the terminal the display is shown in: where the keys and the
// mouse are read from, where it is drawn, and how large it is when the
// display starts.
//
// It is the terminal the program was started from, also if the standard
// input or the standard output is redirected: a reader draws on the terminal
// itself and reads the keys from it, the way a pager does at the end of a
// pipe. So the terminal is opened here by its own name (see openTTY for each
// system), and the UI library is given these two files instead of the
// standard ones it would take.
type terminal struct {
	in  io.Reader
	out io.Writer
	// width and height are the size in columns and rows.
	width, height int
	// opened are the files to close when the display has ended: those that
	// were opened for it, not the standard ones.
	opened []*os.File
	// restore puts back what was changed in the process to use the terminal,
	// if anything was: see openTTY for Windows.
	restore func()
}

// close gives up the terminal: it puts back what was changed for it and
// closes what was opened for it.
func (t *terminal) close() {
	if t.restore != nil {
		t.restore()
	}
	for _, file := range t.opened {
		file.Close()
	}
}

// The size a terminal is taken to have if it does not tell one: a terminal
// that reports no columns or no rows. It is what the UI library assumes
// then, too.
const (
	unknownWidth  = 80
	unknownHeight = 24
)

// measure sets the size of the terminal to what the screen says it is now.
// The error is the reason why the terminal UI cannot be started.
func (t *terminal) measure(screen *os.File) error {
	width, height, err := term.GetSize(screen.Fd())
	if err != nil {
		return fmt.Errorf("no usable terminal: its size is not known (%v)", err)
	}
	if width <= 0 {
		width = unknownWidth
	}
	if height <= 0 {
		height = unknownHeight
	}
	t.width, t.height = width, height

	return nil
}
