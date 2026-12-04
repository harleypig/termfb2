package tui

import (
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/harleypig/termreader/internal/app"
)

// The search in the reader (issue #175): / and ? open an entry line in the
// bottom line of the frame, Enter searches for what was typed there, and n
// and N go on to the next match and to the one before. The session finds
// the matches (app.Session.Search); the display moves to them as with any
// other key, and marks the matches on the screen in reverse video.

// searchState is the search as the reader shows it.
type searchState struct {
	// entering is set while the entry line is open, backward when it was
	// opened with ?, and typed is what is typed into it.
	entering bool
	backward bool
	typed    string
	// marked is set while the matches of the last search are marked on the
	// screen: from a search until Escape in the reader.
	marked bool
	// notice is what the bottom line says about the last search, until the
	// next key, move of the mouse or change of the terminal; empty for
	// nothing.
	notice string
	// atMatch is set while the reader shows the match the last search went
	// to, and match is its line: until the next move of the text. A match
	// in the last screen is not at the top (lastPageTop, issue #227), so the
	// next search goes on from it rather than from the line at the top,
	// which would find it again (searchFrom).
	atMatch bool
	match   int
}

// The notices of the search in the bottom line of the reader.
const (
	noticeWrappedForward  = "search went round: on from the start of the book"
	noticeWrappedBackward = "search went round: on from the end of the book"
	noticeNotFound        = "not found: "
	noticeBadPattern      = "not a regular expression: "
	noticeNoSearch        = "nothing searched for yet: / searches forward, ? backward"
)

// searchPressed returns the display after a key of the search in the
// reader (readerSearchOf), and false for any other key.
func (d display) searchPressed(key tea.Key) (display, bool) {
	switch readerSearchOf(key) {
	case searchForward:
		d.search.entering, d.search.backward, d.search.typed = true, false, ""
	case searchBackward:
		d.search.entering, d.search.backward, d.search.typed = true, true, ""
	case searchNext:
		d = d.searched(d.session.SearchAgain(false, d.searchFrom()))
	case searchPrevious:
		d = d.searched(d.session.SearchAgain(true, d.searchFrom()))
	default:
		return d, false
	}
	return d, true
}

// entryPressed returns the display after a key while the entry line is
// open. Enter searches for what is typed, or again for what was searched
// for last if nothing is; Escape closes the line without a search;
// Backspace takes back the last character and Ctrl+U all of them, as in
// the filter of the library. F1 opens the help over it. Every other key
// that types something is typed, the keys of the reader among them; the
// rest do nothing.
func (d display) entryPressed(key tea.Key) display {
	if heldWith(key) == 0 && key.Code == tea.KeyF1 {
		return d.openHelp()
	}

	appkey, text := appKey(key)
	switch appkey {
	case app.KeyEscape:
		d.search.entering = false
	case app.KeyEnter:
		d.search.entering = false
		d = d.searched(d.session.Search(d.search.typed, d.search.backward, d.searchFrom()))
	case app.KeyBackspace:
		_, size := utf8.DecodeLastRuneInString(d.search.typed)
		d.search.typed = d.search.typed[:len(d.search.typed)-size]
	case app.KeyCtrlU:
		d.search.typed = ""
	case app.KeyChar:
		d = d.entryTyped(text)
	}
	return d
}

// entryTyped returns the display with text added to the entry line. What a
// terminal takes for a command is a space there (blanked), as text that is
// pasted can have such characters; a soft hyphen is kept for the search,
// and the line shows it as plain does, as nothing.
func (d display) entryTyped(text string) display {
	d.search.typed += blanked(text)
	return d
}

// searched returns the display after a search: at the line of the match it
// found, as after any other move, with the matches marked, and the notice
// that tells where it went round or that it found nothing. A search that
// found nothing, or a wrong pattern, leaves the place as it is.
func (d display) searched(result app.SearchResult) display {
	switch result.Outcome {
	case app.SearchFound, app.SearchWrapped:
		d = d.scrolled(result.Line - d.book.top)
		d.search.atMatch, d.search.match = true, result.Line
		d.search.marked = true
		if result.Outcome == app.SearchWrapped {
			d.search.notice = noticeWrappedForward
			if result.Backward {
				d.search.notice = noticeWrappedBackward
			}
		}
	case app.SearchNotFound:
		d.search.marked = true
		d.search.notice = noticeNotFound + result.Text
	case app.SearchBadPattern:
		d.search.notice = noticeBadPattern + result.Err.Error()
	case app.SearchNone:
		d.search.notice = noticeNoSearch
	}
	return d
}

// searchFrom returns the line a search goes on from: the line of the match
// the last search went to while the reader still shows it, else the line at
// the top. The two differ only for a match in the last screen, below the
// last position.
func (d display) searchFrom() int {
	if d.search.atMatch {
		return d.search.match
	}
	return d.book.top
}

// searchMarks returns the marks of the matches on the rows the reader
// shows, as app.Session.SearchMarks has them; nil while none are marked.
func (d display) searchMarks() [][]bool {
	if !d.search.marked {
		return nil
	}
	return d.session.SearchMarks(d.book.top, d.shownRows())
}

// entryLine returns what the bottom line of the frame shows while the entry
// line is open, in room cells: the key that opened it and what is typed,
// its end where all of it does not fit, and the room left for the block
// that stands for the cursor.
func (d display) entryLine(room int, cells ansi.Method) string {
	prompt := "/"
	if d.search.backward {
		prompt = "?"
	}
	typed, _ := cutEnd(plain(d.search.typed), max(room-len(prompt)-1, 0), cells)
	return prompt + typed
}

// entryHelpHint is what the empty entry line of a backward search says
// after its block (#160): ? opened the help before it searched backward, so
// whoever presses it for the help is told where the help is now. Where it
// does not fit, entryHelpShort is said: the words that name F1 are its
// point.
const (
	entryHelpHint  = " the help is F1 - search backward"
	entryHelpShort = " the help is F1"
)

// drawEntry draws the entry line in the bottom line of the frame, with a
// block in reverse video after what is typed, where the next character
// goes. Before anything is typed into the line of ?, entryHelpHint follows
// the block, or entryHelpShort where it does not fit, as far as that fits.
func (d display) drawEntry(screen *canvas) {
	room := d.width - 2
	used := screen.text(1, d.height-1, room, d.entryLine(room, screen.count), lookTerminal)
	if used >= room {
		return
	}
	screen.set(1+used, d.height-1, " ", 1, lookSelected)
	if d.search.backward && d.search.typed == "" {
		hint := entryHelpHint
		if len(hint) > room-used-1 {
			hint = entryHelpShort
		}
		screen.text(2+used, d.height-1, room-used-1, hint, lookTerminal)
	}
}
