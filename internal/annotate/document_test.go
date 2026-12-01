package annotate

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func TestRenderUndoRedoAndExport(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 220, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 220; x++ {
			src.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255})
		}
	}
	d, err := New(src, image.Rect(10, 10, 210, 150))
	if err != nil {
		t.Fatal(err)
	}
	if d.Base.Bounds() != image.Rect(0, 0, 200, 140) || d.Base.RGBAAt(0, 0) != src.RGBAAt(10, 10) {
		t.Fatal("crop coordinates changed")
	}
	red := color.NRGBA{R: 255, A: 255}
	for _, m := range []Mark{
		{Tool: Rectangle, From: image.Pt(10, 10), To: image.Pt(90, 80), Color: red, Width: 3},
		{Tool: Arrow, From: image.Pt(15, 90), To: image.Pt(150, 95), Color: red, Width: 5},
		{Tool: Mosaic, From: image.Pt(110, 10), To: image.Pt(195, 65), Width: 3},
		{Tool: Text, From: image.Pt(10, 105), Text: "你好 Test", Color: red, Width: 3},
	} {
		d.Add(m)
	}
	preview := d.Render(nil)
	if preview.RGBAAt(10, 10) != (color.RGBA{R: 255, A: 255}) {
		t.Fatal("rectangle absent")
	}
	if preview.RGBAAt(111, 11) != preview.RGBAAt(113, 13) {
		t.Fatal("mosaic isn't pixelated")
	}
	if preview.RGBAAt(10, 10) == d.Base.RGBAAt(10, 10) {
		t.Fatal("base was mutated")
	}
	d.Undo()
	if len(d.Marks) != 3 || !d.CanRedo() {
		t.Fatal("undo failed")
	}
	d.Redo()
	exported := d.Render(nil)
	if !bytes.Equal(preview.Pix, exported.Pix) {
		t.Fatal("redo doesn't restore preview")
	}
	var b bytes.Buffer
	if err = png.Encode(&b, exported); err != nil {
		t.Fatal(err)
	}
	roundTrip, err := png.Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 140; y++ {
		for x := 0; x < 200; x++ {
			if color.RGBAModel.Convert(roundTrip.At(x, y)) != preview.RGBAAt(x, y) {
				t.Fatal("PNG differs from preview")
			}
		}
	}
	d.Undo()
	d.Add(Mark{Tool: Rectangle, From: image.Pt(1, 1), To: image.Pt(8, 8), Color: red, Width: 2})
	if d.CanRedo() {
		t.Fatal("new mark retained abandoned redo branch")
	}
}

func TestCapturedOwnershipAndCrop(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 400, 300))
	im.SetRGBA(30, 40, color.RGBA{R: 255, A: 255})
	full, err := NewCaptured(im, im.Bounds())
	if err != nil || full.Base != im {
		t.Fatal("full screenshot should reuse its owned pixel buffer", err)
	}
	crop, err := NewCaptured(im, image.Rect(30, 40, 50, 60))
	if err != nil || len(crop.Base.Pix) != 20*20*4 || cap(crop.Base.Pix) != 20*20*4 || crop.Base.RGBAAt(0, 0) != im.RGBAAt(30, 40) {
		t.Fatal("crop must retain only selected pixels", err)
	}
	full.Add(Mark{Tool: Rectangle, From: image.Pt(1, 1), To: image.Pt(20, 20), Color: color.NRGBA{G: 255, A: 255}, Width: 2})
	full.Render(nil)
	if im.RGBAAt(1, 1) != (color.RGBA{}) {
		t.Fatal("render mutated the owned original")
	}
}

func TestArrowClippingAndTranslation(t *testing.T) {
	area := image.Rect(50, 40, 110, 100)
	for _, points := range [][2]image.Point{
		{image.Pt(55, 50), image.Pt(105, 85)},
		{image.Pt(105, 85), image.Pt(55, 50)},
		{image.Pt(10, 60), image.Pt(150, 60)},
		{image.Pt(80, 120), image.Pt(80, 20)},
		{image.Pt(20, 20), image.Pt(120, 110)},
	} {
		m := Mark{Tool: Arrow, From: points[0], To: points[1], Width: 5, Color: color.NRGBA{R: 255, A: 255}}
		large := Render(image.NewRGBA(image.Rect(0, 0, 160, 140)), []Mark{m})
		m.From, m.To = m.From.Sub(area.Min), m.To.Sub(area.Min)
		small := Render(image.NewRGBA(image.Rect(0, 0, area.Dx(), area.Dy())), []Mark{m})
		painted := false
		for y := 0; y < area.Dy(); y++ {
			for x := 0; x < area.Dx(); x++ {
				a, b := large.RGBAAt(x+area.Min.X, y+area.Min.Y), small.RGBAAt(x, y)
				if math.Abs(float64(a.R)-float64(b.R)) > 1 || math.Abs(float64(a.A)-float64(b.A)) > 1 {
					t.Fatalf("arrow clipping changed pixels at %d,%d: %v %v", x, y, a, b)
				}
				painted = painted || b.A != 0
			}
		}
		if !painted {
			t.Fatal("arrow disappeared")
		}
	}
}

func TestFitMixedDPIAndLetterboxing(t *testing.T) {
	for _, tc := range []struct {
		w, h           float64
		imageW, imageH int
		want           image.Point
	}{{1920, 1080, 1920, 1080, image.Pt(960, 540)}, {1280, 720, 1920, 1080, image.Pt(960, 540)}, {960, 540, 1920, 1080, image.Pt(960, 540)}, {1000, 800, 3840, 2160, image.Pt(1920, 1080)}} {
		fit := FitImage(tc.w, tc.h, tc.imageW, tc.imageH)
		p, inside := fit.Pixel(tc.w/2, tc.h/2)
		if !inside || p != tc.want {
			t.Fatalf("fit %+v: %v %t", tc, p, inside)
		}
		p, inside = fit.Pixel(-30, -40)
		if inside || p != image.Pt(0, 0) {
			t.Fatal("out of bounds pointer not clamped")
		}
	}
	fit := FitImage(1000, 800, 3840, 2160)
	if _, inside := fit.Pixel(500, 10); inside {
		t.Fatal("letterbox margin accepted as image")
	}
	if _, err := New(image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Rect(20, 20, 30, 30)); err == nil {
		t.Fatal("empty crop accepted")
	}
}

func TestTextEditsPreserveOrderAndUndoBranch(t *testing.T) {
	d, _ := New(image.NewRGBA(image.Rect(0, 0, 400, 200)), image.Rect(0, 0, 400, 200))
	a := Mark{Tool: Text, From: image.Pt(10, 10), Text: "原文", Width: 3, Color: color.NRGBA{R: 255, A: 255}}
	b := Mark{Tool: Rectangle, From: image.Pt(2, 2), To: image.Pt(300, 180), Width: 3}
	d.Add(a)
	d.Add(b)
	edited := a
	edited.Text, edited.Width = "修改\n第二行", 5
	d.EditText(0, edited)
	if len(d.Marks) != 2 || d.Marks[0] != edited || d.Marks[1] != b {
		t.Fatal("editing changed layer order")
	}
	d.Undo()
	if d.Marks[0] != a {
		t.Fatal("text edit wasn't reversible")
	}
	d.Redo()
	if d.Marks[0] != edited {
		t.Fatal("text redo failed")
	}
	edited.Text = "  \n "
	d.EditText(0, edited)
	if len(d.Marks) != 1 || d.Marks[0] != b {
		t.Fatal("blank text didn't remove just the target layer")
	}
	d.Undo()
	if len(d.Marks) != 2 || d.Marks[0].Text != "修改\n第二行" || d.Marks[1] != b {
		t.Fatal("deletion undo didn't restore layer order")
	}
	d.EditText(0, a)
	if d.CanRedo() {
		t.Fatal("new text edit retained the abandoned redo branch")
	}
	before := d.Render(nil)
	d.EditText(0, a) // A no-op should not add another history step.
	d.Undo()
	if d.Marks[0].Text != "修改\n第二行" {
		t.Fatal("unchanged text created a history step")
	}
	d.Redo()
	if !bytes.Equal(before.Pix, d.Render(nil).Pix) {
		t.Fatal("text edit redo changed export pixels")
	}
	r := TextBounds(a)
	if r.Min != a.From || r.Dx() < TextSize(a) || r.Dy() < TextSize(a) {
		t.Fatalf("text hit bounds don't contain the glyphs: %v", r)
	}
}
