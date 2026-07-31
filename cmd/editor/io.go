package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	. "github.com/tekugo/zeichenwerk/core"
	. "github.com/tekugo/zeichenwerk/widgets"
)

func (a *App) openPath(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	a.editor.Load(string(data))
	a.path = path
	a.dirty = false
	a.paintMask = map[[2]int]int{}
	a.refreshChrome()
	return nil
}

func (a *App) save() {
	if a.path == "" {
		a.saveAs()
		return
	}
	if err := a.writeCurrent(); err != nil {
		a.notify(fmt.Sprintf("save failed: %v", err))
	}
}

func (a *App) writeCurrent() error {
	text := a.editor.Text()
	if a.trimOnSave {
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			lines[i] = strings.TrimRight(line, " \t")
		}
		text = strings.Join(lines, "\n")
	}
	if err := os.WriteFile(a.path, []byte(text), 0o644); err != nil {
		return err
	}
	a.dirty = false
	a.refreshChrome()
	a.notify(fmt.Sprintf("saved %s", filepath.Base(a.path)))
	return nil
}

func (a *App) saveAs() {
	initial := a.path
	if initial == "" {
		initial, _ = os.Getwd()
	}
	d := a.ui.FileChooser("Save As", "Save", "save", initial, false)
	d.On(EvtAccept, func(_ Widget, _ Event, data ...any) bool {
		if len(data) == 0 {
			return true
		}
		path, _ := data[0].(string)
		if path == "" {
			return true
		}
		commit := func() {
			a.path = path
			if err := a.writeCurrent(); err != nil {
				a.notify(fmt.Sprintf("save failed: %v", err))
			}
		}
		if _, err := os.Stat(path); err == nil {
			a.ui.Confirm("Overwrite?",
				filepath.Base(path)+" already exists. Overwrite?",
				commit, nil,
			)
		} else {
			commit()
		}
		return true
	})
}

func (a *App) openWithChooser() {
	initial := a.path
	if initial == "" {
		initial, _ = os.Getwd()
	}
	d := a.ui.FileChooser("Open File", "Open", "file", initial, false)
	d.On(EvtAccept, func(_ Widget, _ Event, data ...any) bool {
		if len(data) == 0 {
			return true
		}
		path, _ := data[0].(string)
		if path == "" {
			return true
		}
		load := func() {
			if err := a.openPath(path); err != nil {
				a.notify(fmt.Sprintf("open failed: %v", err))
			}
		}
		if a.dirty {
			a.ui.Confirm("Discard unsaved changes?",
				"Current buffer has unsaved changes. Open new file anyway?",
				load, nil,
			)
		} else {
			load()
		}
		return true
	})
}

func (a *App) notify(msg string) {
	if a.status == nil {
		return
	}
	a.status.Set(" " + msg)
}

// reloadFile re-reads the current path from disk, discarding any in-memory
// edits. Confirms first when the buffer is dirty.
func (a *App) reloadFile() {
	if a.path == "" {
		a.notify("no file to reload")
		return
	}
	load := func() {
		if err := a.openPath(a.path); err != nil {
			a.notify(fmt.Sprintf("reload failed: %v", err))
		} else {
			a.notify(fmt.Sprintf("reloaded %s", filepath.Base(a.path)))
		}
	}
	if a.dirty {
		a.ui.Confirm("Reload?",
			"Current buffer has unsaved changes. Reload from disk anyway?",
			load, nil,
		)
		return
	}
	load()
}

// newBuffer clears the editor and resets the path. Confirms first when the
// buffer is dirty so accidental palette clicks don't drop the user's work.
func (a *App) newBuffer() {
	reset := func() {
		a.editor.SetContent([]string{""})
		a.editor.MoveTo(0, 0)
		a.path = ""
		a.dirty = false
		a.paintMask = map[[2]int]int{}
		a.refreshChrome()
	}
	if a.dirty {
		a.ui.Confirm("New buffer?",
			"Current buffer has unsaved changes. Start a new buffer anyway?",
			reset, nil,
		)
		return
	}
	reset()
}

// toggleTrimOnSave flips whether trailing whitespace is stripped on save.
// The change takes effect on the next save; existing buffer content is left
// untouched.
func (a *App) toggleTrimOnSave() {
	a.trimOnSave = !a.trimOnSave
	if a.trimOnSave {
		a.notify("trim trailing whitespace on save: on")
	} else {
		a.notify("trim trailing whitespace on save: off")
	}
}
