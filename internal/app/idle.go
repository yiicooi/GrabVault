package app

import (
	"runtime/debug"
	"time"
)

const idleReleaseDelay = 2 * time.Second

// Destroying the hidden surface releases its renderer, texture cache and GPU
// device. The tray, shortcuts and clipboard monitor outlive the surface. The
// small delay avoids rebuilding it for quick tray clicks or capture restores.
func (a *App) scheduleIdleRelease() {
	// Until desktop startup succeeds, this window is the only way back into
	// the app. In particular, the installer can take focus during first launch.
	win := a.win
	if !a.hasTray() || win == nil || win.IsDestroyed() || win.IsVisible() {
		return
	}
	a.idleEpoch++
	epoch := a.idleEpoch
	a.task(func() {
		timer := time.NewTimer(idleReleaseDelay)
		defer timer.Stop()
		select {
		case <-a.ctx.Done():
			return
		case <-timer.C:
		}
		a.update(func() {
			if epoch != a.idleEpoch || a.win != win || win.IsDestroyed() || a.quitting || !a.hasTray() || a.capturer.Active() || a.preferences.Busy() || win.IsVisible() {
				return
			}
			a.historyView.Release()
			win.Destroy()
			// A visible settings window owns its draft and renderer independently.
			// Keeping it open must not retain the hidden history surface.
			if !a.preferences.Active() {
				a.preferences.Release()
			}
			// Return now-unused screenshot/renderer Go buffers to the OS once
			// on entering idle, rather than forcing collections while editing.
			a.task(debug.FreeOSMemory)
		})
	})
}
