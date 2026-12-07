//go:build darwin && integration

package app

import (
	"testing"

	"github.com/egoist/mygo"

	"grabvault/internal/macnative"
	"grabvault/internal/testutil"
)

// Exercise the native delegate entry used by Dock clicks and LaunchServices
// reopen events. Activating NSApplication alone does not deliver this event.
func reopenFromMacDock(visible bool) {
	nativeApp := macnative.Send(macnative.Class("NSApplication"), "sharedApplication")
	delegate := macnative.Send(nativeApp, "delegate")
	macnative.Send(delegate, "applicationShouldHandleReopen:hasVisibleWindows:", nativeApp, visible)
}

func TestMacOSDockReopensHistory(t *testing.T) {
	a := macApp
	defer mygo.RunOnMain(a.show)
	for _, state := range []string{"hidden", "minimized", "released", "settings-visible"} {
		t.Run(state, func(t *testing.T) {
			mygo.RunOnMain(a.show)
			testutil.WaitDesktop(t, a.win.IsFocused)
			mygo.RunOnMain(func() {
				if state == "minimized" {
					a.win.Minimize()
				} else {
					a.win.Hide()
				}
				if state == "settings-visible" {
					a.preferences.Open()
				}
			})
			if state == "released" {
				testutil.WaitDesktop(t, func() bool { return a.win.IsDestroyed() })
			}
			mygo.RunOnMain(func() { reopenFromMacDock(state == "settings-visible") })
			testutil.WaitDesktop(t, func() bool {
				return !a.win.IsDestroyed() && a.win.IsVisible() && !a.win.IsMinimized() && a.win.IsFocused()
			})
			mygo.RunOnMain(func() {
				if state == "settings-visible" {
					if !a.preferences.Visible() {
						t.Error("Dock reopen closed settings")
					}
					a.preferences.Window().Close()
				}
			})
		})
	}
}
