//go:build windows && integration

package app

import (
	"testing"

	"github.com/egoist/mygo"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

type memoryClipboard = testutil.MemoryClipboard

var testApp *App
var waitWindows = testutil.WaitWindows

func TestMain(m *testing.M) {
	testutil.RunDesktop(m, func(d *testutil.Desktop) {
		a := &App{ctx: d.Context, cancel: d.Cancel, source: d.Clipboard, screens: testutil.SyntheticScreens{}, store: d.Store, settings: history.DefaultSettings(), dir: d.Directory}
		a.settings.HistoryShortcut = "Ctrl+Alt+Shift+F10"
		a.settings.CaptureShortcut = "Ctrl+Alt+Shift+F11"
		d.AfterStop = a.wg.Wait
		a.initFeatures()
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			a.releaseDesktopTray()
			if a.monitor != nil {
				a.monitor.Close()
			}
		})
		a.createHistoryWindow()
		a.show()
		a.setupDesktop()
		testApp = a
	})
}
