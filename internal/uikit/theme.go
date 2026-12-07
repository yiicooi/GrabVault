package uikit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var panelLight = makePanelTheme(false)
var panelDark = makePanelTheme(true)

func PanelTheme(dark bool) *ui.Theme {
	if dark {
		return panelDark
	}
	return panelLight
}
func makePanelTheme(dark bool) *ui.Theme {
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
		t.Background, t.Surface = s.Hex("#101114"), s.Hex("#1a1c22")
		t.SurfaceHover, t.SurfacePressed = s.Hex("#242730"), s.Hex("#2c303a")
		t.Border, t.Text, t.TextMuted = s.Hex("#2d3039"), s.Hex("#eceef3"), s.Hex("#9398a8")
		t.Accent, t.AccentHover, t.AccentPressed = s.Hex("#858bff"), s.Hex("#979dff"), s.Hex("#7379eb")
	} else {
		t.Background, t.Surface = s.Hex("#f4f5f8"), s.Hex("#ffffff")
		t.SurfaceHover, t.SurfacePressed = s.Hex("#eef0f5"), s.Hex("#e5e8f0")
		t.Border, t.Text, t.TextMuted = s.Hex("#e0e3eb"), s.Hex("#20232d"), s.Hex("#747b8c")
		t.Accent, t.AccentHover, t.AccentPressed = s.Hex("#5b60e8"), s.Hex("#4c51d4"), s.Hex("#3f44bd")
	}
	t.InactiveAccent = t.Accent
	t.AccentText = s.Hex("#ffffff")
	t.Selection, t.Focus = t.Accent.Alpha(.18), t.Accent.Alpha(.55)
	t.Radius, t.FontSize = 9, 13
	return t
}
