package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) createHistoryWindow() {
	a.win = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault", StateKey: "history", Width: 1000, Height: 680, MinWidth: 800, MinHeight: 500, Hidden: true, Content: ui.View(func(c *ui.Context) { a.historyView.View(c) })})
	a.historyView.SetWindow(a.win)
	win := a.win
	if a.dispatch == nil {
		a.dispatch = win
	}
	win.OnBlur(func() {
		// Let Windows complete its foreground transition before hiding the
		// previous window. A synchronous Hide during activation can interrupt
		// that transition, and a queued blur may already be stale by then.
		win.Update(func() {
			if win != a.win || win.IsDestroyed() || a.quitting || !a.hasTray() || a.capturer.Active() || a.preferences.Active() || !win.IsVisible() || win.IsMinimized() || win.IsFocused() {
				return
			}
			win.Hide()
		})
	})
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

// Background recovery must not compete with the user's current window. Only
// restore a missing taskbar entry, leaving settings, captures and focus alone.
func (a *App) keepHistoryAccessible() {
	if a.quitting || a.win == nil || a.capturer.Active() || a.preferences.Active() || a.win.IsVisible() || a.win.IsMinimized() {
		return
	}
	a.idleEpoch++
	if a.win.IsDestroyed() {
		a.createHistoryWindow()
	}
	a.win.ShowInactive()
	if a.store != nil {
		a.historyView.Reload()
	}
}
