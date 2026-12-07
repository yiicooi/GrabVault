//go:build darwin && integration

package app

import (
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"

	"grabvault/internal/l10n"
	"grabvault/internal/macnative"
	"grabvault/internal/testutil"
)

// Find this test application's status button by its tooltip. performClick:
// exercises AppKit's native button action, rather than calling a.show directly.
func macTrayButton() objc.ID {
	app := macnative.Send(macnative.Class("NSApplication"), "sharedApplication")
	windows := macnative.Send(app, "windows")
	var find func(objc.ID) objc.ID
	find = func(view objc.ID) objc.ID {
		if macnative.GoString(macnative.Send(view, "toolTip")) == l10n.T(trayToolTip) {
			return view
		}
		children := macnative.Send(view, "subviews")
		for i, count := uintptr(0), uintptr(macnative.Send(children, "count")); i < count; i++ {
			if button := find(macnative.Send(children, "objectAtIndex:", i)); button != 0 {
				return button
			}
		}
		return 0
	}
	for i, count := uintptr(0), uintptr(macnative.Send(windows, "count")); i < count; i++ {
		window := macnative.Send(windows, "objectAtIndex:", i)
		if button := find(macnative.Send(window, "contentView")); button != 0 {
			return button
		}
	}
	return 0
}

func TestMacOSTrayClickReopensHistoryAfterMenuRefresh(t *testing.T) {
	a := macApp
	var button objc.ID
	testutil.WaitDesktop(t, func() bool { button = macTrayButton(); return button != 0 })
	for _, state := range []string{"hidden", "minimized", "released"} {
		t.Run(state, func(t *testing.T) {
			mygo.RunOnMain(func() {
				a.show()
				if state == "minimized" {
					a.win.Minimize()
				} else {
					a.win.Hide()
				}
				// Changes to pause, settings or displays all rebuild the menu.
				a.buildTray()
			})
			if state == "released" {
				testutil.WaitDesktop(t, func() bool { return a.win.IsDestroyed() })
			}
			mygo.RunOnMain(func() { macnative.Send(button, "performClick:", objc.ID(0)) })
			testutil.WaitDesktop(t, func() bool { return a.win.IsVisible() && !a.win.IsMinimized() && a.win.IsFocused() })
			// A second release must keep history visible, rather than toggle it.
			mygo.RunOnMain(func() { macnative.Send(button, "performClick:", objc.ID(0)) })
			testutil.WaitDesktop(t, func() bool { return a.win.IsVisible() && a.win.IsFocused() })
		})
	}
}
