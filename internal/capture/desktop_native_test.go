//go:build (windows || darwin) && integration

package capture

import (
	"context"
	"image"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/clipboard"
	"grabvault/internal/history"
	"grabvault/internal/historyui"
	"grabvault/internal/ocr"
	"grabvault/internal/platform"
	"grabvault/internal/testutil"
)

type memoryClipboard = testutil.MemoryClipboard

var testApp *nativeHost
var waitWindows = testutil.WaitWindows

// nativeHost supplies real windows to the capture module without importing the
// application shell or granting access to another feature's private state.
type nativeHost struct {
	*Controller
	desktop     *testutil.Desktop
	ctx         context.Context
	source      clipboard.ClipboardSource
	store       history.HistoryStore
	screens     platform.ScreenCapturer
	settings    history.Settings
	win         *mygo.Window
	history     *historyui.Controller
	paused      atomic.Bool
	status      string
	quitting    bool
	lastWarning time.Time
}

func (a *nativeHost) show() {
	if a.Active() {
		return
	}
	a.history.PrepareLatest()
	a.win.Show()
	a.win.Focus()
	a.history.Reload()
}
func (a *nativeHost) syncDependencies() {
	a.config.Store = a.store
	a.config.Clipboard = a.source
	a.config.Screens = a.screens
}
func (a *nativeHost) capture(full bool, chosen *platform.Display) {
	a.syncDependencies()
	a.Start(full, chosen)
}
func (a *nativeHost) openEditor(im image.Image, area image.Rectangle, restore []*mygo.Window) {
	a.syncDependencies()
	a.Controller.openEditor(im, area, restore)
}
func TestMain(m *testing.M) {
	if handled, err := ocr.RunHelper(os.Args[1:]); handled {
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	testutil.RunDesktop(m, func(d *testutil.Desktop) {
		a := &nativeHost{desktop: d, ctx: d.Context, source: d.Clipboard, store: d.Store, screens: testutil.SyntheticScreens{}, settings: history.DefaultSettings()}
		a.history = historyui.New(historyui.Config{Context: d.Context, Store: d.Store, Clipboard: d.Clipboard, Task: d.Task, Update: d.Update})
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault capture host", Width: 1000, Height: 680, Hidden: true, Content: ui.View(a.history.View)})
		a.history.SetWindow(a.win)
		a.Controller = New(Config{
			Context: d.Context, Store: d.Store, Clipboard: d.Clipboard, Screens: a.screens,
			Settings: func() history.Settings { return a.settings }, Paused: a.paused.Load, Quitting: func() bool { return a.quitting },
			Windows: func() []*mygo.Window { return []*mygo.Window{a.win} }, Task: d.Task, Update: d.Update,
			Notice: func(s string, _ bool) { a.status = s },
			HistoryChanged: func(id int64) {
				if id > 0 {
					a.history.Copied(id)
				} else {
					a.history.Reload()
				}
			},
		})
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
		a.show()
		testApp = a
	})
}
