package uikit

import "github.com/egoist/mygo/ui"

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
		t.Background, t.Surface = ui.Hex("#101114"), ui.Hex("#1a1c22")
		t.SurfaceHover, t.SurfacePressed = ui.Hex("#242730"), ui.Hex("#2c303a")
		t.Border, t.Text, t.TextMuted = ui.Hex("#2d3039"), ui.Hex("#eceef3"), ui.Hex("#9398a8")
		t.Accent, t.AccentHover, t.AccentPressed = ui.Hex("#858bff"), ui.Hex("#979dff"), ui.Hex("#7379eb")
	} else {
		t.Background, t.Surface = ui.Hex("#f4f5f8"), ui.Hex("#ffffff")
		t.SurfaceHover, t.SurfacePressed = ui.Hex("#eef0f5"), ui.Hex("#e5e8f0")
		t.Border, t.Text, t.TextMuted = ui.Hex("#e0e3eb"), ui.Hex("#20232d"), ui.Hex("#747b8c")
		t.Accent, t.AccentHover, t.AccentPressed = ui.Hex("#5b60e8"), ui.Hex("#4c51d4"), ui.Hex("#3f44bd")
	}
	t.InactiveAccent = t.Accent
	t.AccentText = ui.Hex("#ffffff")
	t.Selection, t.Focus = t.Accent.Alpha(.18), t.Accent.Alpha(.55)
	t.Radius, t.FontSize = 9, 13
	return t
}
