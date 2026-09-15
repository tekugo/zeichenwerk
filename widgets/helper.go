package widgets

import (
	"reflect"

	. "github.com/tekugo/zeichenwerk/core"
)

// FindRoot traverses up the widget hierarchy to find the root instance.
// This utility function is useful for widgets that need access to UI-level
// functionality such as logging, popup management, or theme access.
//
// Parameters:
//   - widget: The starting widget to traverse up from
//
// Returns:
//   - *UI: The root UI instance, or nil if not found
func FindRoot(widget Widget) Root {
	current := widget
	for current != nil {
		if root, ok := current.(Root); ok {
			return root
		}
		current = current.Parent()
	}
	return nil
}

// Returns the widget ID, if the widget is not nil, `"<nil>"` otherwise.
func ID(widget Widget) string {
	if widget != nil {
		return widget.ID()
	} else {
		return "<nil>"
	}
}

// Post runs fn on the event loop of the UI the widget belongs to. Use it from
// goroutines instead of calling widget methods directly. If the widget is not
// attached to a UI yet, nothing is rendering it, so fn runs immediately.
func Post(widget Widget, fn func()) {
	if root := FindRoot(widget); root != nil {
		root.Post(fn)
	} else {
		fn()
	}
}

// Redraw queues a single widget for redraw.
func Redraw(widget Widget) {
	root := FindRoot(widget)
	if root != nil {
		root.Redraw(widget)
	}
}

// Relayout walks up the parent chain to the root UI, re-runs the full layout
// top-down, and then queues a full screen repaint. Use this when a widget
// changes its own preferred size at runtime (e.g. Collapsible expand/collapse).
func Relayout(widget Widget) {
	root := FindRoot(widget)
	if root != nil {
		root.Layout()
		root.Refresh()
	}
}

// WidgetType returns a clean, human-readable string representation of the
// widget's type, using the unqualified Go type name.
func WidgetType(widget Widget) string {
	t := reflect.TypeOf(widget)
	if t == nil {
		return "Widget"
	}
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if name := t.Name(); name != "" {
		return name
	}
	return "Widget"
}
