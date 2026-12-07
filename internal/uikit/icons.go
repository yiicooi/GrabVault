package uikit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/l10n"
)

func ActionSVG(path string, filled bool) *ui.SVG {
	fill := "none"
	if filled {
		fill = "currentColor"
	}
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="` + fill + `" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + path + `</svg>`))
}

var (
	CopyIcon       = ActionSVG(`<rect x="8" y="8" width="12" height="13" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h3"/>`, false)
	StarIcon       = ActionSVG(`<path d="m12 3 2.8 5.7 6.3.9-4.5 4.4 1.1 6.2-5.7-3-5.7 3 1.1-6.2L3.2 9.6l6-.9Z"/>`, false)
	StarFilledIcon = ActionSVG(`<path d="m12 3 2.8 5.7 6.3.9-4.5 4.4 1.1 6.2-5.7-3-5.7 3 1.1-6.2L3.2 9.6l6-.9Z"/>`, true)
	PinIcon        = ActionSVG(`<path d="m8 3 8 0-1 6 4 4v2H5v-2l4-4-1-6Z"/><path d="M12 15v7"/>`, false)
	NoteIcon       = ActionSVG(`<path d="M14 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-9"/><path d="m9 15 1-4 8-8 3 3-8 8-4 1ZM15 6l3 3M7 17h7"/>`, false)
	TrashIcon      = ActionSVG(`<path d="M3 6h18M9 6V3h6v3M5 6l1 14h12l1-14M10 10v6M14 10v6"/>`, false)
	CleanIcon      = ActionSVG(`<path d="m14 3 7 7-8 8-7-7 8-8ZM6 11l-4 7 4 4 7-4M9 14l-5 6M13 6l5 5"/>`, false)
)

func IconAction(icon *ui.SVG, label string, active, primary bool) ui.Element {
	var b ui.Element
	if primary {
		b = ui.PrimaryButton("")
	} else {
		b = ui.Button("")
	}
	b = b.Label(l10n.T(label)).Tooltip(l10n.T(label)).Style(s.Width(38), s.Height(38)).Style(s.Padding(8)).Style(s.Radius(9))
	if active {
		b = b.Style(s.Background(s.Palette.Selection)).Style(s.TextColor(s.Palette.Accent))
	}
	return b.Children(func() { ui.Icon(icon).Style(s.FontSize(19)) })
}
