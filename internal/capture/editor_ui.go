package capture

import (
	"fmt"
	"image"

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

func (e *Editor) view(c *ui.Context) {
	if e.closed {
		return
	}
	w, h := c.Size()
	canvasW, canvasH := max(1, w-16), max(1, h-float32(editorChrome(w)))
	sidebarW := min(float32(360), max(float32(180), (w-24)*0.45))
	if e.ocr != nil {
		canvasW = max(1, w-24-sidebarW)
	}
	fit := annotate.FitImage(float64(canvasW), float64(canvasH), e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())
	ui.Column(c).Fill().Padding(8).Gap(6).Background(c.Theme().Background).Children(func() {
		ui.Row(c).Grow(1).FillWidth().MinHeight(0).Gap(8).Children(func() {
			ui.Box(c.Key("canvas")).Label(l10n.T("截图画布")).Grow(1).FillHeight().MinWidth(0).MinHeight(0).Focusable().Cursor(ui.CursorCrosshair).Bind(&e.canvas).Draw(func(p *ui.Painter, r ui.Rect) {
				f := annotate.FitImage(float64(r.W), float64(r.H), e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())
				area := ui.Rect{X: r.X + float32(f.X), Y: r.Y + float32(f.Y), W: float32(f.W), H: float32(f.H)}
				p.Image(e.bitmap, area, ui.FillBox)
				p.Stroke(area, ui.RGB(55, 132, 255), 0, 1)
			}).HandleInput(func(ev ui.InputEvent) bool {
				if e.busy {
					return false
				}
				bounds := e.canvas.Bounds(c)
				f := annotate.FitImage(float64(bounds.W), float64(bounds.H), e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())
				p, inside := f.Pixel(float64(ev.X), float64(ev.Y))
				return e.pointer(ev, p, inside)
			}).Children(func() { e.inlineText(c, fit, canvasW, canvasH) })
			if session := e.ocr; session != nil {
				ui.Box(c.Key("ocr-sidebar")).Label(l10n.T("文字识别侧栏")).Width(sidebarW).Shrink(0).FillHeight().MinHeight(0).Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(10).Children(func() { session.sidebar(c, sidebarW-2, canvasH-2) })
			}
		})
		e.toolbar(c, w < 680)
		ui.Row(c).FillWidth().Height(18).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, l10n.T(e.message)).Tooltip(l10n.T(e.message)).FontSize(11).MaxLines(1).TextColor(c.Theme().TextMuted).Grow(1)
			ui.Text(c, fmt.Sprintf("%d × %d px", e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())).FontSize(11).TextColor(c.Theme().TextMuted)
		})
	})
	e.shortcuts(c)
}

func (e *Editor) pointer(ev ui.InputEvent, p image.Point, inside bool) bool {
	if e.busy || e.closed {
		return false
	}
	switch ev.Kind {
	case ui.InputPointerDown:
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
	case ui.InputPointerMove:
		if e.draft != nil {
			e.draft.To = p
			e.render()
			return true
		}
	case ui.InputPointerUp:
		if e.draft != nil {
			m := *e.draft
			e.draft = nil
			if !ev.Canceled {
				m.To = p
				e.doc.Add(m)
			}
			e.render()
			return true
		}
	}
	return false
}

func (e *Editor) shortcuts(c *ui.Context) {
	if e.closed {
		return
	}
	if e.ocr != nil && c.Shortcut(0, ui.KeyEscape) {
		e.ocr.back()
		return
	}
	if !c.FocusTakesText() && !e.busy {
		if c.Shortcut(ui.Cmd, ui.KeyZ) {
			e.undo(false)
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) || c.Shortcut(ui.Cmd, ui.KeyY) {
			e.undo(true)
		}
		if c.Shortcut(ui.Cmd, ui.KeyC) {
			e.export(false)
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) && !e.busy {
		e.export(true)
	}
	if !e.textComposing && c.Shortcut(0, ui.KeyEscape) && !e.busy {
		if e.textEdit != nil {
			e.cancelText()
			e.canvas.Focus()
		} else if e.draft != nil {
			e.draft = nil
			e.render()
		} else {
			e.close()
		}
	}
}
