package main

import (
	"strings"
)

// find prompts the user for a query, then jumps to the first match starting
// at the cursor (wrapping back to the top if none is found below). The match
// is highlighted via the editor's selection so subsequent F3 presses
// continue from just past it.
func (a *App) find() {
	a.ui.Prompt("Find", "Search for:", func(query string) {
		if query == "" {
			return
		}
		a.findQuery = query
		if !a.jumpToMatch(query, a.editor.Line(), a.editor.Column()) {
			a.notify("not found: " + query)
		}
	}, nil)
}

// findNext repeats the last search starting just past the current cursor
// position. When nothing matches we surface that to the user so they know
// the search exhausted the document.
func (a *App) findNext() {
	if a.findQuery == "" {
		a.find()
		return
	}
	row, col := a.editor.Line(), a.editor.Column()
	// Step one column past the cursor so the same hit isn't returned
	// twice in a row when the cursor is sitting on a match.
	col++
	if !a.jumpToMatch(a.findQuery, row, col) {
		a.notify("not found: " + a.findQuery)
	}
}

// jumpToMatch scans the buffer forward from (startRow, startCol) for the
// first case-insensitive occurrence of query, wrapping back to the top of
// the document if needed. On hit it highlights the match and returns true.
func (a *App) jumpToMatch(query string, startRow, startCol int) bool {
	if query == "" {
		return false
	}
	needle := []rune(strings.ToLower(query))
	lines := a.editor.Lines()

	for r := startRow; r < len(lines); r++ {
		c := 0
		if r == startRow {
			c = startCol
		}
		if col, ok := searchLine(lines[r], needle, c); ok {
			a.editor.SetSelection(r, col, r, col+len(needle))
			return true
		}
	}
	for r := 0; r <= startRow && r < len(lines); r++ {
		stop := -1
		if r == startRow {
			stop = startCol
		}
		if col, ok := searchLine(lines[r], needle, 0); ok && (stop < 0 || col < stop) {
			a.editor.SetSelection(r, col, r, col+len(needle))
			return true
		}
	}
	return false
}

// searchLine returns the rune index of the first case-insensitive occurrence
// of needle in line starting at startCol, or -1 / false if none.
func searchLine(line string, needle []rune, startCol int) (int, bool) {
	hay := []rune(strings.ToLower(line))
	if len(needle) == 0 || startCol < 0 || startCol+len(needle) > len(hay) {
		return -1, false
	}
	for i := startCol; i+len(needle) <= len(hay); i++ {
		match := true
		for j, n := range needle {
			if hay[i+j] != n {
				match = false
				break
			}
		}
		if match {
			return i, true
		}
	}
	return -1, false
}

// gotoLine prompts for a 1-based line number and jumps the cursor to its
// start. Empty or non-numeric input is silently ignored; out-of-range
// numbers clamp to the nearest valid line (MoveTo handles that).
func (a *App) gotoLine() {
	a.ui.Prompt("Go to Line", "Line number:", func(text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		n := 0
		for _, r := range text {
			if r < '0' || r > '9' {
				return
			}
			n = n*10 + int(r-'0')
		}
		if n < 1 {
			n = 1
		}
		a.editor.MoveTo(n-1, 0)
	}, nil)
}
