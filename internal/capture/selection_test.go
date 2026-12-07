package capture

import (
	"context"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/testutil"
)

func selectionTestView(w, h, viewW, viewH int) (*selection, *ui.Tester) {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.SetRGBA(x, y, color.RGBA{R: uint8(80 + x%100), G: uint8(110 + y%100), B: 220, A: 255})
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Keep native background work out of the input-only fixtures.
	a := New(Config{Context: ctx})
	a.capturing = true
	s := &selection{host: a, active: -1, frames: []frozen{{image: im, bitmap: ui.NewBitmap(im)}}, canvases: make([]ui.Element, 1)}
	a.selection = s
	return s, ui.NewTester(func() { s.view(0) }, float32(viewW), float32(viewH))
}

func dragSelection(tt *ui.Tester, from, to image.Point) {
	tt.Advance(time.Second) // Distinct gestures, not a double-click confirmation.
	tt.Press(ui.Point{X: float32(from.X), Y: float32(from.Y)}, 0)
	tt.MoveTo(ui.Point{X: float32(to.X), Y: float32(to.Y)})
	tt.Release(ui.Point{X: float32(to.X), Y: float32(to.Y)})
}

func TestSelectionReleaseKeepsAdjustableFrozenArea(t *testing.T) {
	s, tt := selectionTestView(640, 480, 640, 480)
	dragSelection(tt, image.Pt(100, 120), image.Pt(300, 320))
	if !s.selected || s.closed || s.dragging || s.area() != image.Rect(100, 120, 300, 320) || !s.host.capturing || s.host.editor == nil || s.host.editor.owner != s {
		t.Fatalf("mouse release didn't keep an adjustable selection: %+v", s)
	}
	for _, label := range []string{"复制", "重新选择区域", "关闭"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 640 || r.Y+r.H > 480 {
			t.Fatalf("selection action clipped: %s %+v", label, r)
		}
	}
	if tt.Image().RGBAAt(200, 200) != s.frames[0].image.RGBAAt(200, 200) {
		t.Fatal("selected pixels changed after releasing the mouse")
	}
	tt.MoveTo(ui.Point{X: 200, Y: 220})
	if tt.Cursor() != style.CursorMove {
		t.Fatal("selection interior doesn't show a move cursor")
	}
	dragSelection(tt, image.Pt(200, 220), image.Pt(260, 250))
	if s.area() != image.Rect(160, 150, 360, 350) {
		t.Fatalf("move didn't preserve the area size: %v", s.area())
	}
	if tt.Image().RGBAAt(110, 200) == s.frames[0].image.RGBAAt(110, 200) {
		t.Fatal("old selection remained unshaded")
	}
	dragSelection(tt, image.Pt(360, 350), image.Pt(430, 410))
	if s.area() != image.Rect(160, 150, 430, 410) {
		t.Fatal("bottom-right handle didn't resize", s.area())
	}
	testutil.WritePreview(t, tt.Image(), "selection-adjust.png")
}

func TestSelectionAllResizeHandles(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to image.Point
		want     image.Rectangle
		cursor   style.CursorShape
	}{
		{"left", image.Pt(100, 200), image.Pt(50, 160), image.Rect(50, 100, 300, 300), style.CursorResizeEW},
		{"right", image.Pt(300, 200), image.Pt(370, 250), image.Rect(100, 100, 370, 300), style.CursorResizeEW},
		{"top", image.Pt(200, 100), image.Pt(240, 60), image.Rect(100, 60, 300, 300), style.CursorResizeNS},
		{"bottom", image.Pt(200, 300), image.Pt(240, 390), image.Rect(100, 100, 300, 390), style.CursorResizeNS},
		{"top-left", image.Pt(100, 100), image.Pt(50, 60), image.Rect(50, 60, 300, 300), style.CursorResizeNWSE},
		{"top-right", image.Pt(300, 100), image.Pt(350, 60), image.Rect(100, 60, 350, 300), style.CursorResizeNESW},
		{"bottom-left", image.Pt(100, 300), image.Pt(50, 350), image.Rect(50, 100, 300, 350), style.CursorResizeNESW},
		{"bottom-right", image.Pt(300, 300), image.Pt(350, 360), image.Rect(100, 100, 350, 360), style.CursorResizeNWSE},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, tt := selectionTestView(640, 480, 640, 480)
			dragSelection(tt, image.Pt(100, 100), image.Pt(300, 300))
			tt.MoveTo(ui.Point{X: float32(tc.from.X), Y: float32(tc.from.Y)})
			if tt.Cursor() != tc.cursor {
				t.Fatalf("wrong resize cursor: %v", tt.Cursor())
			}
			dragSelection(tt, tc.from, tc.to)
			if s.area() != tc.want || !s.selected || s.closed {
				t.Fatalf("resize got %v, want %v", s.area(), tc.want)
			}
		})
	}
}

func TestSelectionClampsMovesAndIncludesScreenEdges(t *testing.T) {
	s, tt := selectionTestView(640, 480, 640, 480)
	dragSelection(tt, image.Pt(300, 320), image.Pt(100, 120))
	dragSelection(tt, image.Pt(200, 220), image.Pt(-1000, -1000))
	if s.area() != image.Rect(0, 0, 200, 200) {
		t.Fatal("moving beyond screen changed the size / exceeded bounds", s.area())
	}
	dragSelection(tt, image.Pt(200, 200), image.Pt(5000, 5000))
	if s.area() != image.Rect(0, 0, 640, 480) {
		t.Fatal("resize excluded the last row/column or exceeded the screen", s.area())
	}
	dragSelection(tt, image.Pt(0, 200), image.Pt(640, 200))
	if s.area() != image.Rect(638, 0, 640, 480) {
		t.Fatal("resize crossed the opposite edge instead of keeping a minimum width", s.area())
	}
}

func TestSelectionCanceledAdjustmentsRestoreArea(t *testing.T) {
	s, tt := selectionTestView(640, 480, 640, 480)
	dragSelection(tt, image.Pt(100, 120), image.Pt(300, 320))
	for _, from := range []image.Point{image.Pt(200, 220), image.Pt(300, 320), image.Pt(500, 80)} {
		tt.Advance(time.Second)
		tt.Press(ui.Point{X: float32(from.X), Y: float32(from.Y)}, 0)
		tt.MoveTo(ui.Point{X: 550, Y: 400})
		tt.CancelPress()
		if !s.selected || s.active != 0 || s.area() != image.Rect(100, 120, 300, 320) {
			t.Fatal("canceled gesture changed the previous selection", s.area())
		}
	}
	if err := tt.Click("重新选择区域"); err != nil {
		t.Fatal(err)
	}
	if s.selected || s.active != -1 || s.closed {
		t.Fatal("reselect didn't reset just the area")
	}
	dragSelection(tt, image.Pt(50, 80), image.Pt(200, 180))
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if !s.closed || s.host.capturing || s.host.selection != nil || s.frames != nil {
		t.Fatal("cancel retained capture resources")
	}
}

func TestSelectionScaledPointerCoordinates(t *testing.T) {
	s, tt := selectionTestView(1920, 1080, 1280, 720)
	dragSelection(tt, image.Pt(100, 120), image.Pt(300, 320))
	if s.area() != image.Rect(150, 180, 450, 480) {
		t.Fatal("DPI-scaled draw uses view pixels", s.area())
	}
	dragSelection(tt, image.Pt(200, 220), image.Pt(260, 250))
	if s.area() != image.Rect(240, 225, 540, 525) {
		t.Fatal("DPI-scaled move uses view pixels", s.area())
	}
	dragSelection(tt, image.Pt(360, 350), image.Pt(1280, 720))
	if s.area() != image.Rect(240, 225, 1920, 1080) {
		t.Fatal("DPI-scaled resize didn't reach image boundaries", s.area())
	}
}

func TestSelectionCanRedrawOnAnotherDisplay(t *testing.T) {
	s, first := selectionTestView(640, 480, 640, 480)
	im := image.NewRGBA(image.Rect(0, 0, 800, 600))
	s.frames = append(s.frames, frozen{image: im, bitmap: ui.NewBitmap(im)})
	s.canvases = append(s.canvases, ui.Element{})
	second := ui.NewTester(func() { s.view(1) }, float32(800), float32(600))
	dragSelection(first, image.Pt(100, 120), image.Pt(300, 320))
	second.Press(ui.Point{X: 40, Y: 60}, 0)
	second.MoveTo(ui.Point{X: 240, Y: 260})
	second.CancelPress()
	if s.active != 0 || !s.selected || s.area() != image.Rect(100, 120, 300, 320) {
		t.Fatal("canceled cross-display redraw lost the original selection")
	}
	dragSelection(second, image.Pt(40, 60), image.Pt(240, 260))
	if s.active != 1 || !s.selected || s.area() != image.Rect(40, 60, 240, 260) {
		t.Fatal("another display couldn't replace the selection")
	}
	first.Frame()
	if first.Image().RGBAAt(200, 200) == s.frames[0].image.RGBAAt(200, 200) {
		t.Fatal("previous display kept an active unshaded area")
	}
}

func TestSelectionActionsStayInsideSmallAndEdgeSelections(t *testing.T) {
	for _, size := range []image.Point{image.Pt(200, 150), image.Pt(320, 240), image.Pt(640, 480)} {
		s, tt := selectionTestView(640, 480, size.X, size.Y)
		dragSelection(tt, image.Point{}, size)
		for _, label := range []string{"重新选择区域", "关闭", "复制"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size.X)+1 || r.Y+r.H > float32(size.Y)+1 {
				t.Fatalf("%s clipped at %v: %+v", label, size, r)
			}
		}
		if s.area() != image.Rect(0, 0, 640, 480) {
			t.Fatal("full-screen area changed to fit its controls", s.area())
		}
	}
}
