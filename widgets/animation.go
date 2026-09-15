package widgets

import (
	"sync"
	"sync/atomic"
	"time"

	. "github.com/tekugo/zeichenwerk/core"
)

// Animation provides a base implementation for timed animations.
// It manages the ticker and stop channel, and calls the tick callback
// on each animation frame. Components that embed Animation should
// implement the Tick() method to define their specific animation behavior.
type Animation struct {
	Component
	mu      sync.Mutex
	ticker  *time.Ticker
	fn      func()
	stop    chan struct{}
	pending atomic.Bool // a frame is posted to the event loop but has not run yet
}

// ---- Widget Methods -------------------------------------------------------

// Refresh triggers a redraw of the widget. This method should be called
// by the Tick implementation to update the display.
func (a *Animation) Refresh() {
	Redraw(a)
}

// ---- Animation Control ----------------------------------------------------

// Running returns whether the animation is currently active.
func (a *Animation) Running() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ticker != nil
}

// Start begins the animation with the specified time interval. A background
// goroutine keeps the timing, but every frame is posted to the event loop, so
// Tick implementations may change widget state freely. If already running,
// this method does nothing.
func (a *Animation) Start(interval time.Duration) {
	a.mu.Lock()
	if a.ticker != nil {
		a.mu.Unlock()
		a.Log(a, Error, "Animation already running")
		return
	}
	// Fresh, buffered channel per run: a Stop is never lost while a frame is
	// being posted, and a Stop issued while idle cannot end the next run.
	ticker, stop := time.NewTicker(interval), make(chan struct{}, 1)
	a.ticker, a.stop = ticker, stop
	a.mu.Unlock()

	go func() {
		defer func() {
			ticker.Stop()
			a.mu.Lock()
			if a.ticker == ticker {
				a.ticker = nil
			}
			a.mu.Unlock()
		}()

		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				a.postTick()
			}
		}
	}()
}

// postTick hands one frame to the event loop. Frames are coalesced: while a
// posted frame has not run yet, further ticks are dropped instead of piling
// up behind a busy event loop.
func (a *Animation) postTick() {
	if !a.pending.CompareAndSwap(false, true) {
		return
	}
	Post(a, func() {
		a.pending.Store(false)
		a.Tick()
	})
}

// Stop gracefully halts the animation. A frame that was already posted may
// still run once.
func (a *Animation) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ticker == nil {
		return
	}
	select {
	case a.stop <- struct{}{}:
	default: // a stop is already pending
	}
}

// Tick is called on each animation frame. Subtypes must implement this method
// to define their specific animation behavior.
func (a *Animation) Tick() {
	if a.fn != nil {
		a.fn()
	} else {
		a.Log(a, Warning, "No animation method set")
	}
}
