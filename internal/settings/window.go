package settings

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/uikit"
)

const (
	windowWidth     = 640
	windowHeight    = 560
	windowMinWidth  = 520
	windowMinHeight = 480
)

func (a *Controller) Open() {
	if a.config.CaptureActive() {
		return
	}
	a.opening = true
	defer func() { a.opening = false }()
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Show()
		a.win.Focus()
		return
	}
	theme, language := a.draft.Theme, a.draft.Language
	a.draft = a.config.Current()
	if a.appearanceSaving {
		a.draft.Theme, a.draft.Language = theme, language
	}
	a.limitInput = strconv.FormatInt(a.config.Current().Limit/1_000_000, 10)
	a.settingsMonths = strconv.Itoa(a.config.Current().KeepMonths)
	a.annotationWidthInput = strconv.Itoa(a.config.Current().DefaultAnnotationWidth)
	a.startup = mygo.App.OpenAtLogin()
	a.win = mygo.NewWindow(mygo.WindowOptions{Title: a.tr(nil, "GrabVault · 设置"), Width: windowWidth, Height: windowHeight, UseContentSize: true, MinWidth: windowMinWidth, MinHeight: windowMinHeight, Content: ui.View(a.view)})
	uikit.SetWindowIcon(a.win)
	a.win.OnClosed(func() { a.stopRecording(false); a.cancelUpdate(); a.config.Closed() })
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if a.updateInstalling && !a.config.Quitting() {
			e.PreventDefault()
		}
	})
	a.win.OnBlur(func() { a.stopRecording(false); a.config.Blurred() })
	// Finish showing while opening is still true, so the main window's blur
	// handler sees the settings transition and does not compete for focus.
	a.win.Show()
	a.win.Focus()
}

func retentionMonths(s history.Settings) string { return strconv.Itoa(s.KeepMonths) }
