package historyui

import (
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/uikit"
)

// Keep the history palette local so capture and settings retain their own UI.
var historyLightTheme = historyTheme(false)
var historyDarkTheme = historyTheme(true)

func historyTheme(dark bool) *ui.Theme {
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

func historyPane(c *ui.Context, pane ui.Element) ui.Element {
	t := c.Theme()
	depth := float32(.035)
	if t.Dark {
		depth = .12
	}
	return pane.Radius(14).Background(t.Surface).Border(1, t.Border).
		Shadow(0, 2, 6, 0, ui.RGB(0, 0, 0).Alpha(depth))
}

var (
	historyTextIcon  = uikit.ActionSVG(`<path d="M5 6h14M5 12h14M5 18h9"/>`, false)
	historyLinkIcon  = uikit.ActionSVG(`<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>`, false)
	historyCodeIcon  = uikit.ActionSVG(`<path d="m8 6-6 6 6 6m8-12 6 6-6 6m-3-14-2 16"/>`, false)
	historyImageIcon = uikit.ActionSVG(`<rect x="3" y="4" width="18" height="16" rx="3"/><circle cx="9" cy="10" r="1.5"/><path d="m4 18 5-5 4 4 3-3 4 5"/>`, false)
	historyFileIcon  = uikit.ActionSVG(`<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6M8 13h8M8 17h6"/>`, false)
)

func categoryAppearance(e history.Entry, dark bool) (*ui.SVG, ui.Color) {
	icon, hue := historyTextIcon, float32(262)
	switch categoryLabel(e) {
	case "链接":
		icon, hue = historyLinkIcon, 172
	case "代码":
		icon, hue = historyCodeIcon, 145
	case "图片":
		icon, hue = historyImageIcon, 312
	case "文件":
		icon, hue = historyFileIcon, 68
	}
	if dark {
		return icon, ui.Oklch(.77, .12, hue).SRGB()
	}
	return icon, ui.Oklch(.54, .15, hue).SRGB()
}

func categoryBadge(c *ui.Context, e history.Entry, size float32) {
	icon, color := categoryAppearance(e, c.Theme().Dark)
	ui.Box(c).Size(size, size).Shrink(0).Center().Radius(8).Background(color.Alpha(.13)).Children(func() {
		ui.Icon(c, icon).FontSize(size * .5).TextColor(color)
	})
}
