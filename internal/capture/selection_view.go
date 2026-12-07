package capture

import (
	"fmt"
	"grabvault/internal/uikit"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/l10n"
)

func (s *selection) view(index int) {
	s.state.Mount()
	c := ui.Current()
	if s.closed {
		return
	}
	f := s.frames[index]
	if s.selected && s.active == index {
		s.ensureEditor(index)
	}
	// The toolbar is a sibling of the raw-input canvas so its buttons receive
	// their own clicks instead of starting another selection gesture.
	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		uikit.Pointer(ui.Box().Key("selection").Label(l10n.T("截图选区画布")).Style(style.Width(style.Fill), style.Height(style.Fill), style.Cursor(func() style.CursorShape {
			s.state.Track()
			if s.cursor == style.CursorDefault {
				return style.CursorCrosshair
			}
			return s.cursor
		})).Focusable().AutoFocus().Ref(&s.canvases[index]).Draw(func(p *ui.Painter, r ui.Rect) {
			fit := annotate.FitImage(float64(r.W), float64(r.H), f.image.Bounds().Dx(), f.image.Bounds().Dy())
			p.Image(f.bitmap, ui.Rect{X: r.X + float32(fit.X), Y: r.Y + float32(fit.Y), W: float32(fit.W), H: float32(fit.H)}, ui.FillBox)
			shade := style.RGBA(0, 0, 0, 0.55)
			if s.active != index || !s.dragging && !s.selected {
				p.Fill(r, shade, 0)
			} else {
				area := s.area()
				cut := selectionRect(fit, area)
				cut.X, cut.Y = cut.X+r.X, cut.Y+r.Y
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: cut.Y - r.Y}, shade, 0)
				p.Fill(ui.Rect{X: r.X, Y: cut.Y + cut.H, W: r.W, H: r.Y + r.H - cut.Y - cut.H}, shade, 0)
				p.Fill(ui.Rect{X: r.X, Y: cut.Y, W: cut.X - r.X, H: cut.H}, shade, 0)
				p.Fill(ui.Rect{X: cut.X + cut.W, Y: cut.Y, W: r.X + r.W - cut.X - cut.W, H: cut.H}, shade, 0)
				if s.edit != nil && s.editIndex == index && (len(s.edit.doc.Marks) > 0 || s.edit.draft != nil) {
					preview := selectionRect(fit, s.edit.previewArea)
					preview.X, preview.Y = preview.X+r.X, preview.Y+r.Y
					p.Clip(cut, 0, func() { p.Image(s.edit.bitmap, preview, ui.FillBox) })
				}
				blue := style.RGB(55, 132, 255)
				p.Border(cut, blue, 1.5, 0)
				for _, point := range []ui.Point{
					{X: cut.X, Y: cut.Y}, {X: cut.X + cut.W/2, Y: cut.Y}, {X: cut.X + cut.W, Y: cut.Y},
					{X: cut.X, Y: cut.Y + cut.H/2}, {X: cut.X + cut.W, Y: cut.Y + cut.H/2},
					{X: cut.X, Y: cut.Y + cut.H}, {X: cut.X + cut.W/2, Y: cut.Y + cut.H}, {X: cut.X + cut.W, Y: cut.Y + cut.H},
				} {
					p.Fill(ui.Rect{X: point.X - 5, Y: point.Y - 5, W: 10, H: 10}, style.RGB(255, 255, 255), 5)
					p.Fill(ui.Rect{X: point.X - 3.5, Y: point.Y - 3.5, W: 7, H: 7}, blue, 3.5)
				}
				labelW := min(float32(252), r.W-16)
				labelX := max(r.X+8, min(r.X+r.W-labelW-8, cut.X))
				labelY := cut.Y - 34
				if labelY < r.Y+8 {
					labelY = cut.Y + 10
				}
				labelY = max(r.Y+8, min(r.Y+r.H-36, labelY))
				if s.selected && !s.dragging {
					actions, _ := overlayPanelRects(selectionRect(fit, area), r.W, r.H, s.edit != nil && s.edit.ocr != nil)
					actions.X, actions.Y = actions.X+r.X, actions.Y+r.Y
					if labelX < actions.X+actions.W && labelX+labelW > actions.X && labelY < actions.Y+actions.H && labelY+28 > actions.Y {
						labelY = actions.Y + actions.H + 8
						if labelY+28 > r.Y+r.H-8 {
							labelY = max(r.Y+8, actions.Y-36)
						}
					}
				}
				position := area.Min.Add(f.display.Bounds.Min)
				p.Fill(ui.Rect{X: labelX, Y: labelY, W: labelW, H: 28}, style.RGBA(15, 20, 30, 0.86), 10)
				p.Text(p.ShapeText(fmt.Sprintf("%d, %d · %d × %d px", position.X, position.Y, area.Dx(), area.Dy()), style.Of(style.FontSize(13)), 0), labelX+10, labelY+6, style.RGB(255, 255, 255))
			}
			if !s.selected {
				p.Fill(ui.Rect{X: r.X + 20, Y: r.Y + 20, W: min(350, r.W-40), H: 40}, style.RGBA(15, 20, 30, 0.86), 8)
				p.Text(p.ShapeText("拖动框选区域 · 松开后可调整 · Esc 取消", style.Of(style.FontSize(14)), 0), r.X+32, r.Y+30, style.RGB(255, 255, 255))
			}
		}), func(ev ui.PointerEvent) bool {
			defer s.state.Refresh()
			if s.closed {
				return false
			}
			if s.edit != nil && s.edit.busy {
				return true
			}
			bounds := s.canvases[index].Bounds()
			fit := annotate.FitImage(float64(bounds.W), float64(bounds.H), f.image.Bounds().Dx(), f.image.Bounds().Dy())
			if fit.Scale <= 0 {
				return false
			}
			point, inside := selectionPoint(fit, float64(ev.X), float64(ev.Y))
			tolerance := max(1, int(math.Ceil(8/fit.Scale)))
			// Border handles always adjust the crop. Interior gestures use the
			// selected annotation tool; crop mode keeps ordinary dragging.
			if s.edit != nil && s.editIndex == index && s.selected && !s.dragging {
				e := s.edit
				if e.draft != nil && (ev.Kind == ui.PointerMove || ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel) {
					return s.annotationInput(index, ev, point, tolerance)
				}
				if ev.Kind == ui.PointerPress && ev.Button == 0 && e.tool != adjustSelection {
					hit := selectionHit(s.area(), point, tolerance)
					if hit != selectionDraw && hit != selectionMove {
						e.commitText()
						s.beginDrag(index, point, tolerance, 1)
						return true
					}
					if point.In(s.area()) {
						return s.annotationInput(index, ev, point, tolerance)
					}
					e.commitText()
					return true
				}
			}
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 || !inside {
					return false
				}
				if s.edit != nil {
					s.edit.commitText()
				}
				s.beginDrag(index, point, tolerance, ev.Clicks)
				return true
			case ui.PointerMove:
				if s.dragging && s.active == index {
					s.updateDrag(point)
					s.invalidate()
					return true
				}
				cursor := style.CursorCrosshair
				if s.selected && s.active == index {
					hit := selectionHit(s.area(), point, tolerance)
					cursor = selectionCursor(hit)
					if s.edit != nil && s.edit.tool != adjustSelection && hit == selectionMove {
						cursor = style.CursorCrosshair
					}
				}
				if cursor != s.cursor {
					s.cursor = cursor
					return true
				}
			case ui.PointerRelease, ui.PointerCancel:
				if s.dragging && s.active == index {
					s.endDrag(point, (ev.Kind == ui.PointerCancel))
					return true
				}
			}
			return false
		}).Children(func() {
			ui.DynamicOn(func() *Editor {
				s.state.Track()
				if s.selected && !s.dragging && s.editIndex == index {
					return s.edit
				}
				return nil
			}, func(e *Editor) {
				if e != nil {
					e.canvas = s.canvases[index]
					e.inlineText()
				}
			})
		})
		if s.edit != nil {
			s.edit.state.Mount()
		}
		ui.Effect(func() {
			s.state.Track()
			if s.edit != nil {
				s.edit.state.Track()
			}
			s.canvases[index].Repaint()
		})

		s.overlayControls(index)
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if s.edit != nil && s.editIndex == index && s.selected {
			return
		}
		s.cancel()
	})
	ui.DynamicOn(func() *Editor { s.state.Track(); return s.edit }, func(e *Editor) {
		if e == nil {
			return
		}
		e.shortcuts()
		ui.Shortcut(0, ui.KeyEnter, func() {
			if !e.closed && !e.busy && !e.textComposing && !c.FocusTakesText() {
				s.confirm()
			}
		})
	})
}
