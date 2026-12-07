package capture

import (
	"image"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
)

type selectionDrag uint8

const selectionDraw selectionDrag = 0

const (
	selectionMove selectionDrag = 1 << iota
	selectionLeft
	selectionRight
	selectionTop
	selectionBottom
)

type selectionState struct {
	active     int
	start, end image.Point
	selected   bool
}

func (s *selection) area() image.Rectangle { return annotate.Bounds(s.start, s.end) }

func (s *selection) invalidate() {
	for _, win := range s.windows {
		win.Invalidate()
	}
}

func (s *selection) confirm() {
	if s.selected && !s.dragging {
		s.finish(s.active)
	}
}

func (s *selection) reset() {
	defer s.state.Refresh()
	s.dropEditor()
	s.selected, s.dragging, s.active = false, false, -1
	s.start, s.end = image.Point{}, image.Point{}
	s.cursor = style.CursorCrosshair
	s.invalidate()
}

// Selection endpoints are pixel boundaries: unlike an annotation point, the
// right/bottom endpoint may equal Width/Height to include the final pixel.
func selectionPoint(fit annotate.Fit, x, y float64) (image.Point, bool) {
	if fit.Scale <= 0 {
		return image.Point{}, false
	}
	inside := x >= fit.X && y >= fit.Y && x < fit.X+fit.W && y < fit.Y+fit.H
	return image.Pt(
		max(0, min(fit.Width, int(math.Round((x-fit.X)/fit.Scale)))),
		max(0, min(fit.Height, int(math.Round((y-fit.Y)/fit.Scale)))),
	), inside
}

func selectionHit(area image.Rectangle, p image.Point, tolerance int) selectionDrag {
	if area.Empty() || !p.In(area.Inset(-tolerance-1)) {
		return selectionDraw
	}
	var mode selectionDrag
	left, right := abs(p.X-area.Min.X), abs(p.X-area.Max.X)
	top, bottom := abs(p.Y-area.Min.Y), abs(p.Y-area.Max.Y)
	if left <= tolerance && left <= right {
		mode |= selectionLeft
	} else if right <= tolerance {
		mode |= selectionRight
	}
	if top <= tolerance && top <= bottom {
		mode |= selectionTop
	} else if bottom <= tolerance {
		mode |= selectionBottom
	}
	if mode != selectionDraw {
		return mode
	}
	if p.In(area) {
		return selectionMove
	}
	return selectionDraw
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func selectionCursor(mode selectionDrag) style.CursorShape {
	switch mode {
	case selectionMove:
		return style.CursorMove
	case selectionLeft | selectionTop, selectionRight | selectionBottom:
		return style.CursorResizeNWSE
	case selectionRight | selectionTop, selectionLeft | selectionBottom:
		return style.CursorResizeNESW
	case selectionLeft, selectionRight:
		return style.CursorResizeEW
	case selectionTop, selectionBottom:
		return style.CursorResizeNS
	default:
		return style.CursorCrosshair
	}
}

func (s *selection) beginDrag(index int, p image.Point, tolerance, clicks int) {
	defer s.state.Refresh()
	mode := selectionDraw
	if s.selected && s.active == index {
		mode = selectionHit(s.area(), p, tolerance)
	}
	if mode == selectionMove && clicks >= 2 {
		s.confirm()
		return
	}
	s.beforeDrag = selectionState{s.active, s.start, s.end, s.selected}
	s.dragFrom, s.dragArea, s.dragMode = p, s.area(), mode
	s.dragTolerance = tolerance
	s.active, s.dragging = index, true
	if mode == selectionDraw {
		s.start, s.end, s.selected = p, p, false
	}
	s.cursor = selectionCursor(mode)
	s.invalidate()
}

func (s *selection) updateDrag(p image.Point) {
	defer s.state.Refresh()
	defer s.refreshRegion()
	if s.dragMode == selectionDraw {
		s.end = p
		return
	}
	area, bounds := s.dragArea, s.frames[s.active].image.Bounds()
	if s.dragMode == selectionMove {
		delta := p.Sub(s.dragFrom)
		delta.X = max(bounds.Min.X-area.Min.X, min(bounds.Max.X-area.Max.X, delta.X))
		delta.Y = max(bounds.Min.Y-area.Min.Y, min(bounds.Max.Y-area.Max.Y, delta.Y))
		area = area.Add(delta)
	} else {
		if s.dragMode&selectionLeft != 0 {
			area.Min.X = max(bounds.Min.X, min(area.Max.X-2, p.X))
		}
		if s.dragMode&selectionRight != 0 {
			area.Max.X = min(bounds.Max.X, max(area.Min.X+2, p.X))
		}
		if s.dragMode&selectionTop != 0 {
			area.Min.Y = max(bounds.Min.Y, min(area.Max.Y-2, p.Y))
		}
		if s.dragMode&selectionBottom != 0 {
			area.Max.Y = min(bounds.Max.Y, max(area.Min.Y+2, p.Y))
		}
	}
	s.start, s.end = area.Min, area.Max
}

func (s *selection) endDrag(p image.Point, canceled bool) {
	defer s.state.Refresh()
	if canceled {
		old := s.beforeDrag
		s.active, s.start, s.end, s.selected = old.active, old.start, old.end, old.selected
	} else {
		s.updateDrag(p)
		area := s.area()
		s.selected = area.Dx() >= 2 && area.Dy() >= 2
		s.start, s.end = area.Min, area.Max
	}
	s.dragging = false
	if s.selected {
		s.ensureEditor(s.active)
		if s.edit != nil && s.edit.ocr != nil {
			s.edit.ocr.regionChanged()
		}
	}
	s.cursor = style.CursorCrosshair
	if s.selected && !canceled {
		s.cursor = selectionCursor(selectionHit(s.area(), p, s.dragTolerance))
	}
	s.invalidate()
}

func selectionRect(fit annotate.Fit, area image.Rectangle) ui.Rect {
	return ui.Rect{X: float32(fit.X + float64(area.Min.X)*fit.Scale), Y: float32(fit.Y + float64(area.Min.Y)*fit.Scale), W: float32(float64(area.Dx()) * fit.Scale), H: float32(float64(area.Dy()) * fit.Scale)}
}
