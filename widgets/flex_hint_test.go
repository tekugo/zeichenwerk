package widgets

import (
	"testing"

	. "github.com/tekugo/zeichenwerk/core"
)

// TestFlexHonoursAPositiveHint pins down what a fixed width means.
//
// A child that asks for a number of columns has to get that number: it is the
// only way a caller can reserve room for something it has measured itself — a
// column of right-aligned figures, say — and a widget that quietly receives
// less draws over its neighbour or loses the end of every line.
func TestFlexHonoursAPositiveHint(t *testing.T) {
	fixed := NewTree("fixed", "")
	fixed.SetHint(50, -1)
	left := NewStatic("left", "", "")
	left.SetHint(-1, -1)
	right := NewStatic("right", "", "")
	right.SetHint(-1, -1)

	flex := NewFlex("body", "", Stretch, 0)
	for _, child := range []Widget{fixed, left, right} {
		if err := flex.Add(child); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	flex.SetBounds(0, 0, 140, 20)
	if err := flex.Layout(); err != nil {
		t.Fatalf("Layout: %v", err)
	}

	if _, _, w, _ := fixed.Bounds(); w != 50 {
		t.Errorf("the fixed child asked for 50 columns and got %d", w)
	}
	// And the rest is shared out, not lost.
	_, _, lw, _ := left.Bounds()
	_, _, rw, _ := right.Bounds()
	if lw+rw != 90 {
		t.Errorf("the flexible children got %d + %d, want the remaining 90", lw, rw)
	}
}

// TestTreeHintMatchesWhatItDraws: the tree computes its natural width from its
// items, and Render places their text from the same geometry. When the two
// disagree the tree asks for less room than it uses and every label loses its
// end — which is invisible until something is lined up against it.
func TestTreeHintMatchesWhatItDraws(t *testing.T) {
	tree := NewTree("t", "")
	root := NewTreeNode("root", nil)
	branch := NewTreeNode("branch", nil)
	branch.Expand()
	leaf := NewTreeNode("a-leaf-with-a-name", nil)
	branch.Add(leaf)
	root.Add(branch)
	tree.SetRoot(root)

	width, _ := tree.Hint()

	// The deepest item is the leaf, at depth 1 below the visible top level.
	// Render puts its text at 3*depth + 3 and keeps a column for the
	// scrollbar, so the hint has to cover both.
	const depth = 1
	want := 3*depth + 3 + len("a-leaf-with-a-name") + 1
	if width != want {
		t.Errorf("Hint says %d, Render needs %d", width, want)
	}
}
