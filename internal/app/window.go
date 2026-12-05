package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/platform"
	"grabvault/internal/uikit"
)

func (a *App) createHistoryWindow() {
	a.win = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault", StateKey: "history", Width: 1000, Height: 680, MinWidth: 800, MinHeight: 500, Hidden: true, Content: ui.View(func(c *ui.Context) { a.historyView.View(c) })})
	uikit.SetWindowIcon(a.win)
	a.historyView.SetWindow(a.win)
	win := a.win
	if a.dispatch == nil {
		a.dispatch = win
	}
	win.OnBlur(a.hideHistoryOnBlur)
	minimized := false
	win.OnMinimize(func() { minimized = true })
	win.OnRestore(func() {
		if !minimized {
			return
		}
		minimized = false
		a.historyView.PrepareLatest()
		a.historyView.Reload()
		a.historyView.FocusSearch()
	})
	win.OnHide(a.scheduleIdleRelease)
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting && a.hasTray() {
			e.PreventDefault()
			win.Hide()
		}
	})
	win.OnClosed(func() {
		if !a.quitting && !a.hasTray() {
			mygo.App.Quit()
		}
	})
}

// Queue the check until the native focus transition has completed. A blur from
// either history or settings must resolve the current window and foreground
// owner again, rather than acting on an old activation event.
func (a *App) hideHistoryOnBlur() {
	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Update(func() {
		if win != a.win || win.IsDestroyed() || a.quitting || !a.hasTray() || !a.settings.HideOnBlur || !win.IsVisible() || win.IsMinimized() {
			return
		}
		if a.capturer != nil && a.capturer.Active() || a.preferences != nil && a.preferences.Opening() || a.historyOwnsFocus() {
			return
		}
		win.Hide()
	})
}

// Settings are a separate root window. Native menus/dialogs can temporarily
// own focus too, so include both MyGo children and native ownership chains.
func (a *App) historyOwnsFocus() bool {
	roots := []*mygo.Window{a.win}
	if a.preferences != nil {
		roots = append(roots, a.preferences.Window())
	}
	var handles []uintptr
	for _, root := range roots {
		if root != nil && !root.IsDestroyed() {
			handles = append(handles, root.NativeHandle())
			if root.IsFocused() {
				return true
			}
		}
	}
	if platform.WindowFamilyFocused(handles) {
		return true
	}
	for _, window := range mygo.Windows() {
		if window.IsDestroyed() || !window.IsFocused() {
			continue
		}
		for parent := window.Parent(); parent != nil; parent = parent.Parent() {
			for _, root := range roots {
				if parent == root {
					return true
				}
			}
		}
	}
	return false
}

func (a *App) show() {
	// A second tray release or the history shortcut must not re-show the
	// window between hiding it and freezing the displays.
	if a.capturer.Active() || a.quitting || a.win == nil {
		return
	}
	a.idleEpoch++
	if a.win.IsDestroyed() {
		a.createHistoryWindow()
	}
	a.historyView.PrepareLatest()
	a.win.Show()
	a.win.Focus()
	a.historyView.FocusSearch()
	if a.store != nil {
		a.historyView.Reload()
	}
}
