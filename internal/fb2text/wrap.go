package fb2text

// wrap breaks text into rows at its spaces and returns where each row is in
// text, in order. The first row has room for first cells, every other row
// for rest; m measures the text.
//
// A row is as many words as fit into its room, with the spaces between
// them as they are in text; the spaces where a row ends are in no row. A
// word that does not fit into a row of its own begins a row and is cut
// where the row is full, between two characters, and the rest of it goes
// on in the next row. No row is wider than its room, unless the room is
// narrower than a single character, which then has a row of its own. No
// row is empty, and text without words has no rows.
func wrap(text string, first, rest int, m measure) []Span {
	var rows []Span
	room := first

	// the row being filled: text[start:end], used cells of it; start < 0
	// while there is none
	start, end, used := -1, 0, 0

	for i := 0; i < len(text); {
		if text[i] == ' ' {
			i++
			continue
		}

		j := i
		for j < len(text) && text[j] != ' ' {
			j++
		}
		w := cellsOf(text[i:j], m)

		if start >= 0 {
			// every space between the row and the word takes a cell
			if gap := i - end; used+gap+w <= room {
				end, used = j, used+gap+w
				i = j
				continue
			}
			rows = append(rows, Span{start, end})
			start, room = -1, rest
		}

		for w > room {
			cut, cells := i, 0
			for cut < j {
				size, c := m(text[cut:j])
				if cells+c > room && cut > i {
					break
				}
				cut, cells = cut+size, cells+c
			}
			rows = append(rows, Span{i, cut})
			room = rest
			i, w = cut, w-cells
		}
		if i == j {
			// the word was one character wider than the room
			continue
		}

		start, end, used = i, j, w
		i = j
	}

	if start >= 0 {
		rows = append(rows, Span{start, end})
	}
	return rows
}

// rows breaks text with wrap into rows of first and then rest cells and
// returns them. With justify set, every row but the last is stretched to
// its room with Justify. Text without words is one empty row, so that
// every line of a book has a place on the screen.
func rows(text string, first, rest int, justify bool) []string {
	spans := wrap(text, first, rest, terminalCells)
	if len(spans) == 0 {
		return []string{""}
	}

	out := make([]string, len(spans))
	room := first
	for k, sp := range spans {
		row := text[sp.Start:sp.End]
		if justify && k < len(spans)-1 {
			row = Justify(row, room)
		}
		out[k] = row
		room = rest
	}
	return out
}
