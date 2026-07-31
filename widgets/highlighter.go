package widgets

// Run is a styled stretch of one line.
//
// Start and End are rune indices into the raw line — before tab expansion, so
// a highlighter never has to know the editor's tab width.
type Run struct {
	Start, End int
	// Style is a theme selector such as "code.keyword". A highlighter names
	// classes; the theme decides what they look like.
	Style string
}

// Highlighter supplies per-line styling to an [Editor].
//
// It is a pull model: only the lines actually on screen are ever asked about,
// so the cost of highlighting a large file is the cost of highlighting a
// screenful. An Editor without one renders in a single style, exactly as
// before.
type Highlighter interface {
	// Runs returns the styled sections of line n in ascending order. They must
	// not overlap; gaps are rendered in the editor's own style. Returning nil
	// is allowed and means "nothing special on this line".
	Runs(n int) []Run
	// Invalidate reports that the content changed at line n, so anything
	// cached from there on is stale.
	Invalidate(n int)
}

// SetHighlighter attaches a highlighter, or removes it when passed nil.
func (e *Editor) SetHighlighter(h Highlighter) {
	e.highlighter = h
	if h != nil {
		h.Invalidate(0)
	}
	Redraw(e)
}

// Highlighter returns the attached highlighter, which may be nil.
func (e *Editor) Highlighter() Highlighter { return e.highlighter }

// runsFor asks the highlighter about a line and clamps what comes back, so a
// highlighter with an off-by-one cannot make the editor draw outside the line.
func (e *Editor) runsFor(lineIdx, length int) []Run {
	if e.highlighter == nil {
		return nil
	}
	runs := e.highlighter.Runs(lineIdx)
	out := runs[:0:0]
	last := 0
	for _, run := range runs {
		if run.Start < last {
			run.Start = last
		}
		if run.End > length {
			run.End = length
		}
		if run.Start >= run.End {
			continue
		}
		out = append(out, run)
		last = run.End
	}
	return out
}
