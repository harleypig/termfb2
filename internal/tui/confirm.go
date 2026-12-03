package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/harleypig/termreader/internal/app"
	"github.com/harleypig/termreader/internal/confirm"
)

// The question whether to remove a book from the library: a window over the
// library, in the middle of the terminal, with the question and two
// buttons, Remove and Cancel. Delete in the library opens it.
//
// Which book it asks about the session knows (app.Session.AskRemoveBook),
// and what the question says (app.RemoveBookQuestion). How the question is
// fitted into the window, and where the window goes, is worked out for the
// size the terminal has whenever the window is drawn (package confirm), so
// the window follows the terminal to another size.
//
// One of the two answers is always the chosen one: its button is drawn in
// reverse video. Cancel is chosen first. Tab and the four arrows choose the
// other one (Left and Right since issue #112: the buttons are side by side);
// Space and Enter give the chosen answer, and Escape cancels
// (app.HandleConfirmKey says so for the last two). With the mouse a
// button is pressed by a click on it, and the close button at the end of the
// title cancels. A click anywhere else does nothing: the question stays
// until it is answered.

// questionTitle is the title of the window.
const questionTitle = "Remove book"

// answer is an answer to the question, or none.
type answer int

const (
	answerNone answer = iota
	answerRemove
	answerCancel
)

// The names of the buttons, by their answer.
var answerNames = map[answer]string{answerRemove: "Remove", answerCancel: "Cancel"}

// question is the state of the question while it is asked.
type question struct {
	// remove tells that Remove is the chosen answer, and not Cancel.
	remove bool
	// held is the button the mouse button went down on and has not been
	// let go since; answerNone if there is none.
	held answer
}

// chosen returns the chosen answer.
func (q question) chosen() answer {
	if q.remove {
		return answerRemove
	}
	return answerCancel
}

// questionLayout returns the window of the question for the size the
// terminal has now.
func (d display) questionLayout() confirm.Layout {
	return confirm.RemoveBook(d.session.AskedTitle(), d.width, d.height)
}

// buttonFace returns the place of the face of a button in a window that is
// laid out so: its top left corner on the screen, and its size. The two
// buttons are side by side at the right, Remove first, and end where the
// question ends; the face is the button without the column and the row it
// keeps free (confirm.ButtonWidth).
func buttonFace(layout confirm.Layout, button answer) (x, y, width, height int) {
	// the cell after the last one of the buttons: the frame
	end := layout.X + layout.Width - 1
	x = end - confirm.ButtonWidth
	if button == answerRemove {
		x -= confirm.ButtonWidth
	}
	// above the buttons: the title bar, an empty row, the question, an
	// empty row
	y = layout.Y + 2 + len(layout.Lines) + 1

	return x, y, confirm.ButtonWidth - 1, confirm.ButtonHeight - 1
}

// buttonAt returns the button whose face has the cell in column x of row y
// of the screen, or answerNone.
func buttonAt(layout confirm.Layout, x, y int) answer {
	for _, button := range []answer{answerRemove, answerCancel} {
		bx, by, width, height := buttonFace(layout, button)
		if x >= bx && x < bx+width && y >= by && y < by+height {
			return button
		}
	}
	return answerNone
}

// questionPressed returns the display after a key while the question is
// asked.
func (d display) questionPressed(key tea.Key) display {
	held := heldWith(key)
	switch {
	case held == 0 && key.Code == tea.KeySpace:
		return d.answered(d.question.chosen())
	case key.Code == tea.KeyTab && (held == 0 || held == tea.ModShift),
		moveOf(key) == moveLineUp, moveOf(key) == moveLineDown,
		moveOf(key) == moveLeft, moveOf(key) == moveRight:
		// there are two answers: the next one and the one before are the
		// same
		d.question.remove = !d.question.remove
		return d
	}

	known, _ := appKey(key)
	switch app.HandleConfirmKey(known) {
	case app.ConfirmKeyCancel:
		return d.answered(answerCancel)
	case app.ConfirmKeyChosen:
		return d.answered(d.question.chosen())
	}
	return d
}

// questionClicked returns the display after the left mouse button was
// pressed while the question is asked, in column x of row y of the
// terminal. A button that is clicked is the chosen one from then on, and is
// pressed when the mouse button is let go on it (questionReleased).
func (d display) questionClicked(x, y int) display {
	layout := d.questionLayout()

	// the middle of the close button, which ends the title bar
	if y == layout.Y && x == layout.X+layout.Width-2 {
		return d.answered(answerCancel)
	}

	if button := buttonAt(layout, x, y); button != answerNone {
		d.question.remove = button == answerRemove
		d.question.held = button
	}
	return d
}

// questionReleased returns the display after a mouse button was let go
// while the question is asked, in column x of row y of the terminal: on the
// button it went down on, that is the answer.
func (d display) questionReleased(x, y int) display {
	held := d.question.held
	d.question.held = answerNone

	if held != answerNone && buttonAt(d.questionLayout(), x, y) == held {
		return d.answered(held)
	}
	return d
}

// answered returns the display after the question was answered: it is
// closed, and for the answer Remove the session removes the book it asked
// about. If that cannot be done, the line under the table of the library
// says why, and the book is still in the list.
func (d display) answered(a answer) display {
	d.asking = false
	if a != answerRemove {
		return d
	}

	// the real list: the book is still there if removing it failed, and
	// stays selected wherever the list has it now (failed); listChanged
	// takes the book of the old row number, which may be another one
	asked := d.library.file
	list, err := d.session.RemoveAskedBook()
	d = d.listChanged(list)
	if err != nil {
		d.library.file = asked
		d = d.failed(err)
	}
	return d
}

// drawQuestion draws the window of the question over what is on the screen.
func (d display) drawQuestion(screen *canvas) {
	layout := d.questionLayout()

	screen.fill(layout.X, layout.Y, layout.Width, layout.Height, lookTerminal)
	screen.window(layout.X, layout.Y, layout.Width, layout.Height, questionTitle, frameOnTop, true)

	// The question, with an empty row above it and an empty column at each
	// side. The title of the book is set off from the words around it.
	end := layout.X + layout.Width - confirm.Side
	for i, line := range layout.Lines {
		x, y := layout.X+confirm.Side, layout.Y+2+i
		for j, word := range line {
			if j > 0 && !word.Glued {
				x++
			}
			look := lookTerminal
			if word.Title {
				look = lookBookTitle
			}
			x += screen.text(x, y, end-x, plain(word.Text), look)
		}
	}

	for button, name := range answerNames {
		x, y, width, height := buttonFace(layout, button)
		look := lookTerminal
		if button == d.question.chosen() {
			look = lookSelected
		}
		screen.fill(x, y, width, height, look)
		screen.placed(x, y+(height-1)/2, width, name, app.AlignCenter, look)
	}
}
