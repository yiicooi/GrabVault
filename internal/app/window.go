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
		if !a.quitting && a.tray != nil && !a.capturer.Active() && !a.preferences.Active() && win.IsVisible() && !win.IsMinimized() {
			// Hiding removes the taskbar window and starts the same idle
			// resource release as closing history to the tray.
			win.Hide()
		}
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
		if !a.quitting && a.tray != nil {
			e.PreventDefault()
			win.Hide()
		}
	})
	win.OnClosed(func() {
		if !a.quitting && a.tray == nil {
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
