package capture

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/platform"
)

func (a *Controller) Start(full bool, chosen *platform.Display) {
	if a.config.Store == nil || a.capturing {
		return
	}
	if a.editor != nil && !a.editor.win.IsDestroyed() {
		a.editor.win.Show()
		a.editor.win.Focus()
		a.config.Notice("请先完成或关闭当前截图", false)
		return
	}
	var displays []platform.Display
	var err error
	if full {
		var d platform.Display
		if chosen != nil {
			d = *chosen
		} else {
			d, err = a.config.Screens.CursorDisplay()
		}
		displays = []platform.Display{d}
	} else {
		displays, err = a.config.Screens.Displays()
	}
	if err != nil {
		a.config.Report(err)
		return
	}
	a.capturing = true
	a.captureEpoch++
	epoch := a.captureEpoch
	var restore []*mygo.Window
	var hidden []uintptr
	for i, win := range a.config.Windows() {
		if i == 0 && !a.config.Settings().HideMainOnCapture {
			continue
		}
		if win != nil && !win.IsDestroyed() && win.IsVisible() {
			restore = append(restore, win)
			hidden = append(hidden, win.NativeHandle())
		}
	}
	a.config.Task(func() {
		// Posting this work allows the tray/menu activation callback to finish.
		// Hide and composition synchronization stay on the owning UI thread.
		release := func() {}
		mygo.RunOnMain(func() {
			if a.config.Context.Err() != nil {
				err = a.config.Context.Err()
				return
			}
			release, err = platform.DisableCaptureTransitions(hidden)
			if err != nil {
				return
			}
			for _, win := range restore {
				if !win.IsDestroyed() {
					win.Hide()
				}
			}
			err = platform.SettleCapture(a.config.Context, hidden)
		})
		frames := make([]frozen, 0, len(displays))
		for _, d := range displays {
			if err != nil || a.config.Context.Err() != nil {
				break
			}
			im, e := a.config.Screens.Capture(a.config.Context, d)
			if e != nil {
				err = e
				break
			}
			f := frozen{display: d, image: im}
			f.bitmap = ui.NewBitmap(im)
			frames = append(frames, f)
		}
		mygo.RunOnMain(release)
		a.config.Update(func() {
			if epoch != a.captureEpoch {
				a.capturing = false
				restoreWindows(restore)
				a.config.Notice("显示器配置已变化，请重新截图", false)
				return
			}
			if err != nil {
				a.capturing = false
				restoreWindows(restore)
				a.config.Report(err)
				return
			}
			s := &selection{host: a, frames: frames, returnWindows: restore, active: -1, canvases: make([]ui.Element, len(frames))}
			if full {
				s.active, s.selected = 0, true
				s.start, s.end = frames[0].image.Bounds().Min, frames[0].image.Bounds().Max
			}
			a.selection = s
			s.open()
		})
	})
}

func restoreWindows(wins []*mygo.Window) {
	for _, win := range wins {
		if !win.IsDestroyed() {
			win.Show()
		}
	}
}
