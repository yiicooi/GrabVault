package capture

import (
	"image"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

var (
	arrowIcon     = uikit.ActionSVG(`<path d="M5 19 19 5M7 5h12v12"/>`, false)
	rectangleIcon = uikit.ActionSVG(`<rect x="4" y="4" width="16" height="16" rx="1"/>`, false)
	textIcon      = uikit.ActionSVG(`<path d="M4 5h16M12 5v15M8 20h8"/>`, false)
	moveTextIcon  = uikit.ActionSVG(`<path d="M12 3v18M3 12h18M9 6l3-3 3 3M9 18l3 3 3-3M6 9l-3 3 3 3M18 9l3 3-3 3"/>`, false)
	mosaicIcon    = uikit.ActionSVG(`<rect x="3" y="3" width="18" height="18" rx="1"/><path d="M3 9h18M3 15h18M9 3v18M15 3v18"/>`, false)
	undoIcon      = uikit.ActionSVG(`<path d="m9 5-5 5 5 5M4 10h10a6 6 0 0 1 0 12"/>`, false)
	redoIcon      = uikit.ActionSVG(`<path d="m15 5 5 5-5 5M20 10H10a6 6 0 0 0 0 12"/>`, false)
	saveIcon      = uikit.ActionSVG(`<path d="M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5"/>`, false)
	closeIcon     = uikit.ActionSVG(`<path d="m6 6 12 12M18 6 6 18"/>`, false)
)

func editorChrome(width float32) int {
	if width < 680 {
		return 124
	}
	return 90
}

func (e *Editor) undo(redo bool) {
	e.commitText()
	if redo {
		e.doc.Redo()
	} else {
		e.doc.Undo()
	}
	e.render()
}

func (e *Editor) close() {
	if e.closed {
		return
	}
	if e.owner != nil {
		e.owner.cancel()
		return
	}
	if e.win != nil {
		e.win.Close()
	}
}

func (e *Editor) view() {
	e.state.Mount()
	c := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Gap(6), s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
			uikit.Pointer(ui.Box().Key("canvas").Label(l10n.T("截图画布")).Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Cursor(s.CursorCrosshair)).Focusable().Ref(&e.canvas).Draw(func(p *ui.Painter, r ui.Rect) {
				f := annotate.FitImage(float64(r.W), float64(r.H), e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())
				area := ui.Rect{X: r.X + float32(f.X), Y: r.Y + float32(f.Y), W: float32(f.W), H: float32(f.H)}
				p.Image(e.bitmap, area, ui.FillBox)
				p.Border(area, s.RGB(55, 132, 255), 1, 0)
			}), func(ev ui.PointerEvent) bool {
				if e.busy {
					return false
				}
				r := e.canvas.Bounds()
				f := annotate.FitImage(float64(r.W), float64(r.H), e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())
				p, inside := f.Pixel(float64(ev.X), float64(ev.Y))
				return e.pointer(ev, p, inside)
			}).Children(func() { e.inlineText() })
			ui.Effect(func() { e.state.Track(); e.canvas.Repaint() })
			uikit.Dynamic(&e.state, func() *ocrSession { return e.ocr }, func() {
				if e.ocr == nil {
					return
				}
				session := e.ocr
				ui.Box().Label(l10n.T("文字识别侧栏")).Style(s.Width(func() s.Length { return s.Px(min(float32(360), max(float32(180), (c.Size().Get().Width-24)*.45))) }), s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10)).Children(func() {
					size := c.Size().Peek()
					session.sidebar(min(float32(360), max(float32(180), (size.Width-24)*.45))-2, size.Height-float32(editorChrome(size.Width))-2)
				})
			})
		})
		ui.DynamicOn(func() bool { return c.Size().Get().Width < 680 }, func(compact bool) { e.toolbar(compact) })
		ui.Row().Style(s.Width(s.Fill), s.Height(18), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { e.state.Track(); return l10n.T(e.message) }).Tooltip(func() string { e.state.Track(); return l10n.T(e.message) }).Style(s.FontSize(11), s.MaxLines(1), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Textf("%d × %d px", e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
	e.shortcuts()
}

func (e *Editor) pointer(ev ui.PointerEvent, p image.Point, inside bool) bool {
	defer e.state.Refresh()
	if e.busy || e.closed {
		return false
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return false
		}
		if !inside {
			e.commitText()
			return true
		}
		if e.tool == annotate.Text {
			e.beginText(p)
		} else {
			e.commitText()
			m := e.newMark(p)
			e.draft = &m
		}
		return true
	case ui.PointerMove:
		if e.draft != nil {
			e.draft.To = p
			e.render()
			return true
		}
	case ui.PointerRelease, ui.PointerCancel:
		if e.draft != nil {
			m := *e.draft
			e.draft = nil
			if !(ev.Kind == ui.PointerCancel) {
				m.To = p
				e.doc.Add(m)
			}
			e.render()
			return true
		}
	}
	return false
}

func (e *Editor) shortcuts() {
	c := ui.Current()
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if !c.FocusTakesText() && !e.busy {
			e.undo(false)
		}
	})
	for _, key := range []struct {
		mods ui.Modifiers
		key  ui.Key
	}{{ui.Cmd | ui.Shift, ui.KeyZ}, {ui.Cmd, ui.KeyY}} {
		ui.Shortcut(key.mods, key.key, func() {
			if !c.FocusTakesText() && !e.busy {
				e.undo(true)
			}
		})
	}
	ui.Shortcut(ui.Cmd, ui.KeyC, func() {
		if !c.FocusTakesText() && !e.busy {
			e.export(false)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if !e.busy {
			e.export(true)
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if e.closed || e.textComposing {
			return
		}
		if e.ocr != nil {
			e.ocr.back()
			return
		}
		if e.busy {
			return
		}
		if e.textEdit != nil {
			e.cancelText()
			e.canvas.Focus()
		} else if e.draft != nil {
			e.draft = nil
			e.render()
		} else {
			e.close()
		}
		e.state.Refresh()
	})
}
