package widgets

import (
	"testing"

	. "github.com/tekugo/zeichenwerk/core"
)

// marker is drawn by every test child so a render pass can be checked for
// leaked output without depending on borders or titles.
const marker = "#"

// drawsMarker reports whether any cell in the w×h area contains the marker.
func drawsMarker(root Widget, w, h int) bool {
	cs := NewTestScreen()
	root.Render(NewRenderer(cs, NewTheme()))
	for y := range h {
		for x := range w {
			if cs.Get(x, y) == marker {
				return true
			}
		}
	}
	return false
}

func layout(w Widget, width, height int) {
	w.SetBounds(0, 0, width, height)
	if c, ok := w.(Container); ok {
		c.Layout()
	}
}

func TestRenderChild_SkipsNilAndHidden(t *testing.T) {
	r := NewRenderer(NewTestScreen(), NewTheme())
	RenderChild(r, nil) // must not panic

	s := NewStatic("s", "", marker)
	layout(s, 5, 1)
	s.SetFlag(FlagHidden, true)
	cs := NewTestScreen()
	RenderChild(NewRenderer(cs, NewTheme()), s)
	if got := cs.Get(0, 0); got != "" {
		t.Fatalf("hidden child drew %q", got)
	}
}

func TestContainers_SkipHiddenChildren(t *testing.T) {
	containers := map[string]func(child Widget) Container{
		"Flex": func(c Widget) Container {
			f := NewFlex("f", "", Stretch, 0)
			f.Add(c)
			return f
		},
		"Grid": func(c Widget) Container {
			g := NewGrid("g", "", 1, 1, false)
			g.Rows(-1)
			g.Columns(-1)
			g.Add(c, 0, 0, 1, 1)
			return g
		},
		"Box": func(c Widget) Container {
			b := NewBox("b", "", "")
			b.Add(c)
			return b
		},
		"Card": func(c Widget) Container {
			card := NewCard("c", "", "")
			card.Add(c)
			return card
		},
		"Collapsible": func(c Widget) Container {
			col := NewCollapsible("c", "", "", true)
			col.Add(c)
			return col
		},
		"Dialog": func(c Widget) Container {
			d := NewDialog("d", "", "")
			d.Add(c)
			return d
		},
		"Viewport": func(c Widget) Container {
			v := NewViewport("v", "", "")
			v.Add(c)
			return v
		},
		"Switcher": func(c Widget) Container {
			s := NewSwitcher("s", "")
			s.Add(c)
			return s
		},
		"FormGroup": func(c Widget) Container {
			fg := NewFormGroup("fg", "", "", false, 0)
			fg.Add(c, 0, "")
			return fg
		},
	}

	for name, build := range containers {
		t.Run(name, func(t *testing.T) {
			child := NewStatic("child", "", marker+marker+marker)
			container := build(child)
			layout(container, 30, 6)

			if !drawsMarker(container, 30, 6) {
				t.Fatal("visible child was not rendered; test setup is broken")
			}
			child.SetFlag(FlagHidden, true)
			if drawsMarker(container, 30, 6) {
				t.Fatal("hidden child was rendered")
			}
		})
	}
}

func TestContainers_SkipHiddenSubtree(t *testing.T) {
	inner := NewFlex("inner", "", Stretch, 0)
	inner.Add(NewStatic("s", "", marker))
	outer := NewFlex("outer", "", Stretch, 0)
	outer.Add(inner)
	layout(outer, 10, 1)

	inner.SetFlag(FlagHidden, true)
	if drawsMarker(outer, 10, 1) {
		t.Fatal("child of a hidden container was rendered")
	}
}

// TestHiddenLeafWidgets covers widgets that draw their own content after
// Component.Render and have no visibility check of their own.
func TestHiddenLeafWidgets(t *testing.T) {
	deckRender := func(r *Renderer, x, y, w, h, index int, data any, selected, focused bool) {
		r.Text(x, y, data.(string), 0)
	}
	leaves := map[string]func() Widget{
		"Static": func() Widget { return NewStatic("s", "", marker) },
		"Button": func() Widget { return NewButton("b", "", marker) },
		"List":   func() Widget { return NewList("l", "", []string{marker}) },
		"Text":   func() Widget { return NewText("t", "", []string{marker}, false, 0) },
		"Deck": func() Widget {
			d := NewDeck("d", "", deckRender, 1)
			d.Set([]any{marker})
			return d
		},
	}

	for name, build := range leaves {
		t.Run(name, func(t *testing.T) {
			leaf := build()
			leaf.SetHint(-1, -1) // List and Deck have no natural width
			flex := NewFlex("f", "", Stretch, 0)
			flex.Add(leaf)
			layout(flex, 20, 3)

			if !drawsMarker(flex, 20, 3) {
				t.Fatal("visible widget was not rendered; test setup is broken")
			}
			leaf.SetFlag(FlagHidden, true)
			if drawsMarker(flex, 20, 3) {
				t.Fatal("hidden widget was rendered")
			}
		})
	}
}

func TestHiddenChildKeepsLayoutSlot(t *testing.T) {
	first := NewStatic("first", "", "aaaa")
	second := NewStatic("second", "", "bbbb")
	flex := NewFlex("f", "", Stretch, 0)
	flex.Add(first)
	flex.Add(second)

	layout(flex, 20, 1)
	x, y, w, h := second.Bounds()

	first.SetFlag(FlagHidden, true)
	layout(flex, 20, 1)
	if x2, y2, w2, h2 := second.Bounds(); x2 != x || y2 != y || w2 != w || h2 != h {
		t.Fatalf("hiding a sibling moved the widget: (%d,%d,%d,%d) -> (%d,%d,%d,%d)", x, y, w, h, x2, y2, w2, h2)
	}
}
