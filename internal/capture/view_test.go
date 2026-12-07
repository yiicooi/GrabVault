package capture

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/platform"
	"grabvault/internal/testutil"
)

func TestEditorPreviewBoundsKeepOriginalExport(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 3840, 2160))
	im.SetRGBA(20, 20, color.RGBA{R: 255, A: 255})
	preview := editorPreview(im)
	if preview.Bounds() != image.Rect(0, 0, 1920, 1080) {
		t.Fatal("editor upload isn't bounded", preview.Bounds())
	}
	doc, err := annotate.NewCaptured(im, im.Bounds())
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err = png.Encode(&data, doc.Render(nil)); err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(&data)
	if err != nil || cfg.Width != 3840 || cfg.Height != 2160 || im.RGBAAt(20, 20) != (color.RGBA{R: 255, A: 255}) {
		t.Fatal("bounded preview altered export resolution or source pixels", cfg, err)
	}
}

func TestEditorLayoutAndTools(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 900, 500))
	for y := 0; y < 500; y++ {
		for x := 0; x < 900; x++ {
			im.SetRGBA(x, y, color.RGBA{R: uint8(225 + x/40), G: uint8(225 + y/30), B: 245, A: 255})
		}
	}
	doc, err := annotate.New(im, im.Bounds())
	if err != nil {
		t.Fatal(err)
	}
	doc.Add(annotate.Mark{Tool: annotate.Rectangle, From: image.Pt(80, 90), To: image.Pt(420, 320), Width: 5, Color: color.NRGBA{R: 240, G: 65, B: 75, A: 255}})
	doc.Add(annotate.Mark{Tool: annotate.Arrow, From: image.Pt(700, 100), To: image.Pt(450, 200), Width: 5, Color: color.NRGBA{R: 50, G: 110, B: 245, A: 255}})
	e := &Editor{doc: doc, bitmap: ui.NewBitmap(doc.Render(nil)), tool: annotate.Arrow, color: "红色", width: "3", message: "拖动添加标注 · 文字工具点击图片输入"}
	tt := ui.NewTester(e.view, float32(916), float32(590))
	for _, label := range []string{"箭头", "矩形", "文字", "马赛克", "另存 PNG", "复制", "关闭"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing editor control: %q", label)
		}
	}
	if err = tt.Click("文字"); err != nil {
		t.Fatal(err)
	}
	if e.tool != annotate.Text {
		t.Fatal("text tool wasn't selected")
	}
	if _, ok := tt.Find("图中文字编辑框"); ok {
		t.Fatal("text field should open only after clicking the image")
	}
	if err = tt.Click("马赛克"); err != nil {
		t.Fatal(err)
	}
	if e.tool != annotate.Mosaic {
		t.Fatal("mosaic tool wasn't selected")
	}
	testutil.WritePreview(t, tt.Image(), "editor.png")
}

func TestEditorGesturesUseImagePixelsAndCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Keep raster work out of this input-only test.
	doc, _ := annotate.New(image.NewRGBA(image.Rect(0, 0, 1920, 1080)), image.Rect(0, 0, 1920, 1080))
	e := &Editor{host: New(Config{Context: ctx}), doc: doc, bitmap: ui.NewBitmap(doc.Base), tool: annotate.Rectangle, color: "红色", width: "3"}
	var bounds ui.Rect
	tt := ui.NewTester(e.view, float32(1120), float32(800))
	tt.Frame()
	bounds = e.canvas.Bounds()
	fit := annotate.FitImage(float64(bounds.W), float64(bounds.H), 1920, 1080)
	x1, y1 := bounds.X+300, bounds.Y+200
	x2, y2 := bounds.X+650, bounds.Y+400
	from, _ := fit.Pixel(float64(x1-bounds.X), float64(y1-bounds.Y))
	to, _ := fit.Pixel(float64(x2-bounds.X), float64(y2-bounds.Y))
	tt.Press(ui.Point{X: x1, Y: y1}, 0)
	tt.MoveTo(ui.Point{X: x2, Y: y2})
	tt.Release(ui.Point{X: x2, Y: y2})
	if len(doc.Marks) != 1 || doc.Marks[0].From != from || doc.Marks[0].To != to {
		t.Fatalf("gesture mismatch: %+v", doc.Marks)
	}
	tt.Press(ui.Point{X: x1, Y: y1}, 0)
	tt.MoveTo(ui.Point{X: x2, Y: y2})
	tt.CancelPress()
	if len(doc.Marks) != 1 || e.draft != nil {
		t.Fatal("canceled gesture committed a mark")
	}
}

func TestSelectionKeepsFrozenScreenVisible(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = 100, 150, 220, 255
	}
	s := &selection{active: -1, frames: []frozen{{display: platform.Display{}, image: im, bitmap: ui.NewBitmap(im)}}, canvases: make([]ui.Element, 1)}
	tt := ui.NewTester(func() { s.view(0) }, float32(640), float32(480))
	pixel := tt.Image().RGBAAt(500, 400)
	if pixel.R == 0 || pixel.R >= 100 || pixel.A != 255 {
		t.Fatalf("selection shade hid the frozen screen: %+v", pixel)
	}
	tt.Press(ui.Point{X: 100, Y: 120}, 0)
	tt.MoveTo(ui.Point{X: 300, Y: 320})
	selected := tt.Image().RGBAAt(200, 200)
	if selected != (color.RGBA{R: 100, G: 150, B: 220, A: 255}) {
		t.Fatalf("selected screen was changed: %+v", selected)
	}
}
