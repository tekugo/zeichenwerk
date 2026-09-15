package zeichenwerk

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/tekugo/zeichenwerk/core"
	"github.com/tekugo/zeichenwerk/renderer"
	"github.com/tekugo/zeichenwerk/themes"
	"github.com/tekugo/zeichenwerk/widgets"
)

// startTestUI runs ui on a mock screen and returns a function that quits it
// and waits for the event loop to return.
func startTestUI(t *testing.T, ui *UI) func() {
	t.Helper()
	screen, err := renderer.NewMockScreen()
	if err != nil {
		t.Fatalf("mock screen: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- ui.run(screen) }()
	return func() {
		ui.Quit()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("run: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("event loop did not stop")
		}
	}
}

// waitPosted blocks until everything posted so far has run.
func waitPosted(t *testing.T, ui *UI) {
	t.Helper()
	done := make(chan struct{})
	ui.Post(func() { close(done) })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("posted function did not run")
	}
}

func TestUI_Post_RunsInOrder(t *testing.T) {
	ui := NewUI(themes.MidnightNeon(), widgets.NewFlex("root", "", core.Stretch, 0))

	var got []int
	ui.Post(func() { got = append(got, 0) }) // before Run
	stop := startTestUI(t, ui)
	defer stop()

	for i := 1; i <= 100; i++ {
		ui.Post(func() { got = append(got, i) })
	}
	waitPosted(t, ui)

	if len(got) != 101 {
		t.Fatalf("ran %d functions, want 101", len(got))
	}
	for i, v := range got {
		if v != i {
			t.Fatalf("got[%d] = %d; functions ran out of order", i, v)
		}
	}
}

func TestUI_Post_FromEventLoopDoesNotDeadlock(t *testing.T) {
	ui := NewUI(themes.MidnightNeon(), widgets.NewFlex("root", "", core.Stretch, 0))
	stop := startTestUI(t, ui)
	defer stop()

	done := make(chan struct{})
	ui.Post(func() {
		// Posting from inside a posted function must neither block nor run
		// the nested function before the outer one has returned.
		outerReturned := false
		ui.Post(func() {
			if !outerReturned {
				t.Error("nested function ran synchronously")
			}
			close(done)
		})
		outerReturned = true
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("nested Post never ran")
	}
}

// TestUI_Post_ConcurrentWidgetUpdates changes widget state from many
// goroutines via Post while the event loop renders and handles keys. Run with
// -race: any widget access outside the event loop is reported.
func TestUI_Post_ConcurrentWidgetUpdates(t *testing.T) {
	render := func(r *core.Renderer, x, y, w, h, index int, data any, selected, focused bool) {
		r.Text(x, y, data.(string), w)
	}
	root := widgets.NewFlex("root", "", core.Stretch, 0)
	root.SetFlag(core.FlagVertical, true)
	static := widgets.NewStatic("status", "", "")
	deck := widgets.NewDeck("deck", "", render, 1)
	deck.SetHint(0, -1)
	root.Add(static)
	root.Add(deck)

	ui := NewUI(themes.MidnightNeon(), root)
	stop := startTestUI(t, ui)
	defer stop()

	var wg sync.WaitGroup
	for g := range 4 {
		wg.Go(func() {
			for i := range 200 {
				ui.Post(func() {
					items := make([]any, (g*7+i)%25)
					for j := range items {
						items[j] = fmt.Sprintf("item %d/%d", i, j)
					}
					deck.Set(items)
					static.Set(fmt.Sprintf("goroutine %d, update %d", g, i))
					deck.SetFlag(core.FlagHidden, i%5 == 0)
				})
			}
		})
	}
	wg.Go(func() {
		for range 200 {
			ui.events <- core.BuildKey(tcell.KeyDown)
			ui.Refresh()
		}
	})
	wg.Wait()
	waitPosted(t, ui)
}
