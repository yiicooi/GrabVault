package historyui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/uikit"
)

// History and settings share the same appearance palette.
var historyLightTheme = uikit.PanelTheme(false)
var historyDarkTheme = uikit.PanelTheme(true)

func historyPane(pane ui.Element) ui.Element {
	c := ui.Current()
	t := c.Theme()
	depth := float32(.035)
	if t.Dark {
		depth = .12
	}
	return pane.Style(s.Radius(14)).Style(s.Background(s.Palette.Surface)).Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
		Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: s.RGB(0, 0, 0).Alpha(depth)}))
}

var (
	historyTextIcon  = uikit.ActionSVG(`<path d="M5 6h14M5 12h14M5 18h9"/>`, false)
	historyLinkIcon  = uikit.ActionSVG(`<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>`, false)
	historyCodeIcon  = uikit.ActionSVG(`<path d="m8 6-6 6 6 6m8-12 6 6-6 6m-3-14-2 16"/>`, false)
	historyImageIcon = uikit.ActionSVG(`<rect x="3" y="4" width="18" height="16" rx="3"/><circle cx="9" cy="10" r="1.5"/><path d="m4 18 5-5 4 4 3-3 4 5"/>`, false)
	historyFileIcon  = uikit.ActionSVG(`<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6M8 13h8M8 17h6"/>`, false)
)

func categoryAppearance(e history.Entry, dark bool) (*ui.SVG, s.Color) {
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
		return icon, s.Oklch(.77, .12, hue).SRGB()
	}
	return icon, s.Oklch(.54, .15, hue).SRGB()
}

func categoryBadge(e history.Entry, size float32) {
	c := ui.Current()
	icon, color := categoryAppearance(e, c.Theme().Dark)
	ui.Box().Style(s.Width(size), s.Height(size)).Style(s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(color.Alpha(.13))).Children(func() {
		ui.Icon(icon).Style(s.FontSize(size*.5), s.TextColor(color))
	})
}
