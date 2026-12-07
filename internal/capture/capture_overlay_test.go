package capture

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/testutil"
)

func TestCaptureOverlayToolsAndAnnotationsShareSelection(t *testing.T) {
	s, tt := selectionTestView(1000, 700, 1000, 700)
	dragSelection(tt, image.Pt(100, 100), image.Pt(800, 500))
	e := s.edit
	if e == nil || e.owner != s || s.host.editor != e {
		t.Fatal("selection didn't create an embedded editor")
	}
	for _, label := range []string{"调整选区", "矩形", "箭头", "文字", "马赛克", "撤销", "重做", "另存 PNG", "复制", "关闭", "标注粗细"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 1001 || r.Y+r.H > 701 {
			t.Fatalf("overlay control missing/clipped: %s %+v", label, r)
		}
	}
	if err := tt.Click("矩形"); err != nil {
		t.Fatal(err)
	}
	dragSelection(tt, image.Pt(150, 150), image.Pt(350, 300))
	if len(e.doc.Marks) != 1 || e.doc.Marks[0].Tool != annotate.Rectangle || e.doc.Marks[0].From != image.Pt(150, 150) || s.area() != image.Rect(100, 100, 800, 500) {
		t.Fatal("rectangle gesture changed crop / lost screen coordinates")
	}
	if err := tt.Click("箭头"); err != nil {
		t.Fatal(err)
	}
	dragSelection(tt, image.Pt(600, 400), image.Pt(400, 300))
	if len(e.doc.Marks) != 2 || e.doc.Marks[1].Tool != annotate.Arrow {
		t.Fatal("arrow wasn't added in the overlay")
	}
	if err := tt.Click("马赛克"); err != nil {
		t.Fatal(err)
	}
	dragSelection(tt, image.Pt(500, 150), image.Pt(700, 250))
	if len(e.doc.Marks) != 3 || e.doc.Marks[2].Tool != annotate.Mosaic {
		t.Fatal("mosaic wasn't added")
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	if len(e.doc.Marks) != 2 {
		t.Fatal("overlay undo didn't affect marks")
	}
	if err := tt.Click("重做"); err != nil {
		t.Fatal(err)
	}
	marks := append([]annotate.Mark(nil), e.doc.Marks...)
	if err := tt.Click("调整选区"); err != nil {
		t.Fatal(err)
	}
	dragSelection(tt, image.Pt(450, 400), image.Pt(500, 450))
	if s.area() != image.Rect(150, 150, 850, 550) || e != s.edit || len(e.doc.Marks) != 3 || e.doc.Marks[0] != marks[0] {
		t.Fatal("adjusting crop moved/deleted annotations or recreated editor")
	}
	// Border handles remain usable with an annotation tool selected.
	if err := tt.Click("箭头"); err != nil {
		t.Fatal(err)
	}
	dragSelection(tt, image.Pt(850, 550), image.Pt(900, 600))
	if s.area() != image.Rect(150, 150, 900, 600) || len(e.doc.Marks) != 3 {
		t.Fatal("border resize was mistaken for an annotation")
	}
	e.bitmap.Update(editorPreview(renderRegion(e.doc.Base, e.previewMarks(), s.area())))
	e.previewArea = s.area()
	tt.Frame()
	testutil.WritePreview(t, tt.Image(), "capture-overlay.png")
	if err := tt.Click("重新选择区域"); err != nil {
		t.Fatal(err)
	}
	if !e.closed || s.edit != nil || s.host.editor != nil || s.selected {
		t.Fatal("reselect retained the old annotation document")
	}
}

func TestCaptureOverlayInlineTextAndShortcuts(t *testing.T) {
	s, tt := selectionTestView(900, 600, 900, 600)
	dragSelection(tt, image.Pt(100, 100), image.Pt(750, 430))
	e := s.edit
	e.width = "3"
	tt.Frame()
	if err := tt.Click("文字"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(ui.Point{X: 150, Y: 150})
	if e.textEdit == nil || !tt.Focused("图中文字编辑框") {
		t.Fatal("overlay text field wasn't focused at the click")
	}
	tt.Type("同屏标注")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("第二行")
	tt.Key(0, ui.KeyEnter)
	if s.closed || e.busy || e.textEdit != nil || len(e.doc.Marks) != 1 || e.doc.Marks[0].Text != "同屏标注\n第二行" {
		t.Fatal("Enter copied screenshot instead of confirming text")
	}
	tt.ClickAt(ui.Point{X: 154, Y: 154})
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("取消修改")
	tt.Key(0, ui.KeyEscape)
	if s.closed || e.doc.Marks[0].Text != "同屏标注\n第二行" {
		t.Fatal("Escape closed the capture instead of canceling text editing")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if len(e.doc.Marks) != 0 {
		t.Fatal("overlay shortcut undo failed")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if len(e.doc.Marks) != 1 {
		t.Fatal("overlay shortcut redo failed")
	}
	tt.ClickAt(ui.Point{X: 154, Y: 154})
	testutil.WritePreview(t, tt.Image(), "capture-overlay-text.png")
}

func TestCaptureOverlayTransparentTextAndDrag(t *testing.T) {
	s, tt := selectionTestView(900, 600, 900, 600)
	dragSelection(tt, image.Pt(100, 100), image.Pt(750, 430))
	e := s.edit
	e.width = "3"
	if err := tt.Click("文字"); err != nil {
		t.Fatal(err)
	}
	before := tt.Image()
	tt.ClickAt(ui.Point{X: 150, Y: 150})
	tt.Type("移动文字")
	field, _ := tt.Find("图中文字编辑框")
	// Sample unused input space over the patterned screenshot, including white
	// text, which previously switched to an opaque dark background.
	for _, name := range []string{"红色", "白色"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		x, y := int(field.X+field.W-10), int(field.Y+field.H-10)
		if got, want := tt.Image().RGBAAt(x, y), before.RGBAAt(x, y); got != want {
			t.Fatalf("%s input obscures the screenshot: got %v, want %v", name, got, want)
		}
	}
	handle, ok := tt.Find("拖动文字")
	if !ok {
		t.Fatal("text drag handle missing")
	}
	x, y := handle.X+handle.W/2, handle.Y+handle.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 30, Y: y + 20})
	tt.MoveTo(ui.Point{X: x + 70, Y: y + 50}) // The moving handle must not compound the pointer delta.
	tt.Release(ui.Point{X: x + 70, Y: y + 50})
	if e.textEdit == nil || e.textEdit.mark.From != image.Pt(220, 200) || s.area() != image.Rect(100, 100, 750, 430) || !tt.Focused("图中文字编辑框") {
		t.Fatalf("drag changed the crop, misplaced text or lost focus: %+v", e.textEdit)
	}
	tt.Type("继续输入")
	testutil.WritePreview(t, tt.Image(), "capture-overlay-text-move.png")
	tt.Key(0, ui.KeyEnter)
	if len(e.doc.Marks) != 1 || e.doc.Marks[0].From != image.Pt(220, 200) || e.doc.Marks[0].Text != "移动文字继续输入" {
		t.Fatalf("moved text wasn't committed for export: %+v", e.doc.Marks)
	}
	original := e.doc.Marks[0]
	tt.ClickAt(ui.Point{X: 224, Y: 204})
	handle, _ = tt.Find("拖动文字")
	x, y = handle.X+handle.W/2, handle.Y+handle.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 40, Y: y + 30})
	tt.CancelPress()
	if e.textEdit == nil || e.textEdit.mark.From != original.From {
		t.Fatal("canceled drag didn't restore the text position")
	}
	// Keep the anchor within the selected screenshot, even after a large drag.
	dragSelection(tt, image.Pt(int(x), int(y)), image.Pt(-100, -100))
	if e.textEdit == nil || e.textEdit.mark.From != s.area().Min {
		t.Fatal("drag escaped the selected screenshot")
	}
	tt.Key(0, ui.KeyEscape)
	if e.doc.Marks[0] != original {
		t.Fatal("canceling text editing persisted a moved position")
	}
	tt.ClickAt(ui.Point{X: 224, Y: 204})
	handle, _ = tt.Find("拖动文字")
	x, y = handle.X+handle.W/2, handle.Y+handle.H/2
	dragSelection(tt, image.Pt(int(x), int(y)), image.Pt(int(x+40), int(y+30)))
	tt.Key(0, ui.KeyEnter)
	if len(e.doc.Marks) != 1 || e.doc.Marks[0].From != original.From.Add(image.Pt(40, 30)) {
		t.Fatal("moving existing text duplicated or misplaced it")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.doc.Marks[0] != original {
		t.Fatal("undo didn't restore the text position")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if e.doc.Marks[0].From != original.From.Add(image.Pt(40, 30)) {
		t.Fatal("redo didn't restore the moved position")
	}
}

func TestCaptureRegionExportClipsWithoutMovingAnnotations(t *testing.T) {
	base := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for i := 0; i < len(base.Pix); i += 4 {
		base.Pix[i], base.Pix[i+1], base.Pix[i+2], base.Pix[i+3] = uint8(i%251), 130, 210, 255
	}
	marks := []annotate.Mark{
		{Tool: annotate.Rectangle, From: image.Pt(20, 20), To: image.Pt(250, 200), Width: 5, Color: color.NRGBA{R: 255, A: 255}},
		{Tool: annotate.Mosaic, From: image.Pt(60, 60), To: image.Pt(230, 170), Width: 3},
		{Tool: annotate.Arrow, From: image.Pt(30, 250), To: image.Pt(300, 50), Width: 8, Color: color.NRGBA{G: 255, A: 255}},
		{Tool: annotate.Text, From: image.Pt(90, 180), Text: "中文 Test", Width: 3, Color: color.NRGBA{B: 255, A: 255}},
	}
	full := annotate.Render(base, marks)
	for _, area := range []image.Rectangle{image.Rect(100, 80, 300, 240), image.Rect(40, 40, 180, 150), base.Bounds()} {
		got := renderRegion(base, marks, area)
		want, err := annotate.New(full, area)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Pix, want.Base.Pix) || got.Bounds() != image.Rect(0, 0, area.Dx(), area.Dy()) {
			t.Fatal("export moved marks or changed clipped borders/mosaic alignment")
		}
	}
}
