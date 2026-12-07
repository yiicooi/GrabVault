package capture

import (
	"context"
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/testutil"
)

func textTestEditor(t *testing.T) (*Editor, *ui.Tester) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Exercise input synchronously without starting native render jobs.
	doc, err := annotate.New(image.NewRGBA(image.Rect(0, 0, 600, 320)), image.Rect(0, 0, 600, 320))
	if err != nil {
		t.Fatal(err)
	}
	e := &Editor{host: New(Config{Context: ctx}), doc: doc, bitmap: ui.NewBitmap(doc.Base), tool: annotate.Text, color: "红色", width: "3"}
	return e, ui.NewTester(e.view, float32(616), float32(444))
}

func TestEditorInlineTextCreateEditCancelUndo(t *testing.T) {
	e, tt := textTestEditor(t)
	tt.ClickAt(ui.Point{X: 108, Y: 88})
	field, ok := tt.Find("图中文字编辑框")
	if !ok || field.X < 100 || field.X > 108 || field.Y < 80 || field.Y > 88 || !tt.Focused("图中文字编辑框") {
		t.Fatalf("text field isn't focused at the click: %+v, %t", field, ok)
	}
	if e.textEdit.mark.From != image.Pt(100, 80) || len(e.doc.Marks) != 0 {
		t.Fatal("click didn't create an uncommitted draft at image coordinates")
	}
	tt.Type("中文标注")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("第二行")
	testutil.WritePreview(t, tt.Image(), "editor-inline-text.png")
	tt.Key(0, ui.KeyEnter)
	if e.textEdit != nil || len(e.doc.Marks) != 1 || e.doc.Marks[0].Text != "中文标注\n第二行" {
		t.Fatalf("text wasn't committed with explicit newlines: %+v", e.doc.Marks)
	}
	original := e.doc.Marks[0]
	tt.ClickAt(ui.Point{X: 110, Y: 90})
	if e.textEdit == nil || e.textEdit.index != 0 || len(e.previewMarks()) != 0 {
		t.Fatal("existing text wasn't opened in place / excluded from preview")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("放弃的修改")
	tt.Key(0, ui.KeyEscape)
	if e.textEdit != nil || e.doc.Marks[0] != original || len(e.previewMarks()) != 1 {
		t.Fatal("Escape changed the existing annotation")
	}
	tt.ClickAt(ui.Point{X: 110, Y: 90})
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("修改后的中文")
	tt.Key(0, ui.KeyEnter)
	if len(e.doc.Marks) != 1 || e.doc.Marks[0].Text != "修改后的中文" {
		t.Fatal("editing created a duplicate annotation")
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	if e.doc.Marks[0] != original {
		t.Fatal("undo didn't restore original text")
	}
	if err := tt.Click("重做"); err != nil {
		t.Fatal(err)
	}
	if e.doc.Marks[0].Text != "修改后的中文" {
		t.Fatal("redo didn't restore edited text")
	}
	tt.ClickAt(ui.Point{X: 110, Y: 90})
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyEnter)
	if len(e.doc.Marks) != 0 {
		t.Fatal("clearing text didn't remove the annotation")
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	if len(e.doc.Marks) != 1 || e.doc.Marks[0].Text != "修改后的中文" {
		t.Fatal("text deletion wasn't undoable")
	}
}

func TestEditorInlineTextSwitchToolsAndStyle(t *testing.T) {
	e, tt := textTestEditor(t)
	tt.ClickAt(ui.Point{X: 108, Y: 88})
	tt.Type("直接输入")
	if err := tt.Click("蓝色"); err != nil {
		t.Fatal(err)
	}
	if e.textEdit == nil || e.textEdit.mark.Color.B != 245 {
		t.Fatal("color selection lost the draft")
	}
	tt.Type("颜色") // Color changes should keep typing in the in-image field.
	if err := tt.Click("矩形"); err != nil {
		t.Fatal(err)
	}
	if e.textEdit != nil || len(e.doc.Marks) != 1 || e.doc.Marks[0].Text != "直接输入颜色" || e.doc.Marks[0].Color.B != 245 {
		t.Fatal("switching tools didn't commit the styled text")
	}
	if err := tt.Click("文字"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(ui.Point{X: 400, Y: 200})
	tt.Type("取消新文字")
	tt.Key(0, ui.KeyEscape)
	if len(e.doc.Marks) != 1 {
		t.Fatal("canceling new text added a mark")
	}
}

func TestEditorInlineTextIMEEnterDoesNotCommit(t *testing.T) {
	e, tt := textTestEditor(t)
	tt.ClickAt(ui.Point{X: 108, Y: 88})
	tt.Compose("zhong", 5)
	tt.Key(0, ui.KeyEnter)
	if e.textEdit == nil || len(e.doc.Marks) != 0 {
		t.Fatal("IME candidate confirmation committed the annotation")
	}
	tt.Compose("", 0)
	tt.Type("中")
	tt.Key(0, ui.KeyEnter)
	if e.textEdit != nil || len(e.doc.Marks) != 1 || e.doc.Marks[0].Text != "中" {
		t.Fatalf("text didn't commit after composition: %+v", e.doc.Marks)
	}
}

func TestEditorWindowFitsCaptureAndToolbar(t *testing.T) {
	for _, tc := range []struct {
		w, h         int
		scale        float64
		workW, workH int
	}{
		{320, 120, 1, 1920, 1040}, {900, 500, 1, 1920, 1040},
		{3840, 2160, 2, 1920, 1040}, {120, 1800, 1.5, 1280, 800},
		{1800, 100, 1.5, 1280, 800},
	} {
		display := mygo.Display{ScaleFactor: tc.scale, WorkArea: mygo.Rectangle{Width: tc.workW, Height: tc.workH}}
		w, h := editorWindowSize(tc.w, tc.h, display)
		if w > tc.workW-32 || h > tc.workH-72 {
			t.Fatalf("editor exceeds work area: %dx%d", w, h)
		}
		doc, _ := annotate.New(image.NewRGBA(image.Rect(0, 0, tc.w, tc.h)), image.Rect(0, 0, tc.w, tc.h))
		e := &Editor{doc: doc, bitmap: ui.NewBitmap(editorPreview(doc.Base)), tool: annotate.Arrow, color: "红色", width: "3"}
		tt := ui.NewTester(e.view, float32(w), float32(h))
		for _, label := range []string{"矩形", "箭头", "文字", "马赛克", "撤销", "重做", "复制", "另存 PNG", "关闭", "红色", "黑色", "标注粗细"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(w)+1 || r.Y+r.H > float32(h)+1 {
				t.Fatalf("%q clipped for capture %+v in %dx%d: %+v", label, tc, w, h, r)
			}
		}
		canvas, _ := tt.Find("截图画布")
		fit := annotate.FitImage(float64(canvas.W), float64(canvas.H), tc.w, tc.h)
		if fit.Y > 1 {
			t.Fatalf("unnecessary vertical canvas margin for %+v: %+v", tc, fit)
		}
		if tc.w == 320 {
			if h >= 300 {
				t.Fatalf("small capture still opens a tall editor: %d", h)
			}
			testutil.WritePreview(t, tt.Image(), "editor-small.png")
		}
	}
}

func TestEditorInlineTextStaysAtImageAnchorAfterResize(t *testing.T) {
	e, tt := textTestEditor(t)
	tt.ClickAt(ui.Point{X: 508, Y: 258})
	tt.Type("靠近边缘的文字")
	tt.Resize(416, 300)
	tt.Frame()
	canvas, _ := tt.Find("截图画布")
	field, ok := tt.Find("图中文字编辑框")
	fit := annotate.FitImage(float64(canvas.W), float64(canvas.H), 600, 320)
	x := float64(canvas.X) + fit.X + 500*fit.Scale
	y := float64(canvas.Y) + fit.Y + 250*fit.Scale
	if !ok || math.Abs(float64(field.X+4)-x) > 1 || math.Abs(float64(field.Y+4)-y) > 1 || field.X+field.W > canvas.X+canvas.W+1 || field.Y+field.H > canvas.Y+canvas.H+1 {
		t.Fatalf("inline text moved away from its image anchor: field=%+v, image=(%f,%f)", field, x, y)
	}
	tt.Key(0, ui.KeyEnter)
	if len(e.doc.Marks) != 1 || e.doc.Marks[0].From != image.Pt(500, 250) || e.doc.Marks[0].Text != "靠近边缘的文字" {
		t.Fatal("resizing changed the text / export coordinates")
	}
}

func TestEditorInlineTextDragUsesImageScale(t *testing.T) {
	e, tt := textTestEditor(t)
	tt.Resize(416, 300)
	tt.Frame()
	tt.ClickAt(ui.Point{X: 108, Y: 88})
	tt.Type("缩放后移动")
	from := e.textEdit.mark.From
	canvas, _ := tt.Find("截图画布")
	fit := annotate.FitImage(float64(canvas.W), float64(canvas.H), 600, 320)
	handle, ok := tt.Find("拖动文字")
	if !ok {
		t.Fatal("text drag handle missing")
	}
	x, y := handle.X+handle.W/2, handle.Y+handle.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 40, Y: y + 20})
	tt.MoveTo(ui.Point{X: x + 80, Y: y + 40})
	tt.Release(ui.Point{X: x + 80, Y: y + 40})
	want := from.Add(image.Pt(int(math.Round(80/fit.Scale)), int(math.Round(40/fit.Scale))))
	if e.textEdit == nil || e.textEdit.mark.From != want || !tt.Focused("图中文字编辑框") {
		t.Fatalf("scaled drag didn't track image pixels: got %+v, want %v", e.textEdit, want)
	}
	tt.Key(0, ui.KeyEnter)
	if len(e.doc.Marks) != 1 || e.doc.Marks[0].From != want {
		t.Fatal("scaled drag wasn't committed at image coordinates")
	}
}

func TestEditorThicknessRangeAndInlineStyle(t *testing.T) {
	e, tt := textTestEditor(t)
	tt.ClickAt(ui.Point{X: 108, Y: 88})
	tt.Type("文字粗细")
	for _, want := range []int{4, 9, 16, 3} {
		if err := tt.Click("标注粗细"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyHome)
		for width := 3; width < want; width++ {
			tt.Key(0, ui.KeyDown)
		}
		tt.Key(0, ui.KeyEnter)
		if e.textEdit == nil || e.textEdit.mark.Width != want || e.newMark(image.Point{}).Width != want || !tt.Focused("图中文字编辑框") {
			t.Fatalf("width %d wasn't available/applied or lost text focus: %s %+v", want, e.width, e.textEdit)
		}
	}
	tt.Key(0, ui.KeyEnter)
	if len(e.doc.Marks) != 1 || e.doc.Marks[0].Width != 3 || e.doc.Marks[0].Text != "文字粗细" {
		t.Fatal("changing thickness modified or prematurely committed text")
	}
}
