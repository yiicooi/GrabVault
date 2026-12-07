package capture

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/history"
	"grabvault/internal/ocr"
	"grabvault/internal/testutil"
)

type ocrRecorder struct {
	contents []history.Content
	err      error
}

func (r *ocrRecorder) Add(ctx context.Context, content history.Content) (history.Entry, error) {
	if err := ctx.Err(); err != nil {
		return history.Entry{}, err
	}
	if r.err != nil {
		return history.Entry{}, r.err
	}
	r.contents = append(r.contents, content)
	return history.Entry{ID: 42}, nil
}

func ocrEditor(t *testing.T, config Config) *Editor {
	t.Helper()
	host := New(config)
	im := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = uint8(i%251), 100, 200, 255
	}
	doc, err := annotate.NewCaptured(im, im.Bounds())
	if err != nil {
		t.Fatal(err)
	}
	e := host.newEditor(doc)
	host.editor = e
	t.Cleanup(e.release)
	return e
}

func TestOCRUsesIndependentOriginalSelection(t *testing.T) {
	e := ocrEditor(t, Config{})
	e.owner = &selection{start: image.Pt(110, 90), end: image.Pt(410, 290)}
	e.doc.Add(annotate.Mark{Tool: annotate.Mosaic, From: image.Pt(110, 90), To: image.Pt(410, 290), Width: 8})
	e.doc.Add(annotate.Mark{Tool: annotate.Text, From: image.Pt(120, 100), Text: "不能出现在识别输入", Width: 3, Color: color.NRGBA{R: 255, A: 255}})
	before := append([]byte(nil), e.doc.Base.Pix...)
	s := e.beginOCR()
	if s == nil || s.source.Bounds() != image.Rect(0, 0, 300, 200) {
		t.Fatal("incorrect physical crop")
	}
	for y := 0; y < 200; y++ {
		for x := 0; x < 300; x++ {
			if s.source.RGBAAt(x, y) != e.doc.Base.RGBAAt(110+x, 90+y) {
				t.Fatal("OCR included marks or wrong pixels")
			}
		}
	}
	if !bytes.Equal(before, e.doc.Base.Pix) || len(e.doc.Marks) != 2 {
		t.Fatal("OCR changed original or annotations")
	}
	e.doc.Base.SetRGBA(110, 90, color.RGBA{})
	if s.source.RGBAAt(0, 0) == (color.RGBA{}) {
		t.Fatal("snapshot aliases the original")
	}
	if e.beginOCR() != nil {
		t.Fatal("duplicate OCR session")
	}
	s.back()
	if e.busy || e.ocr != nil || !s.closed || len(e.doc.Marks) != 2 {
		t.Fatal("return didn't preserve editor")
	}
}

func TestOCRResultsFailuresAndRetry(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		err        error
		message    string
	}{
		{"text", "中文 Test\n  const x = 1;", nil, "识别完成"},
		{"empty", " \n", nil, "未识别到文字"},
		{"failure", "", errors.New("模型损坏"), "模型损坏"},
		{"timeout", "", context.DeadlineExceeded, "识别超时"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			e := ocrEditor(t, Config{OCR: ocr.Func(func(context.Context, image.Image) (string, error) { calls++; return tc.text, tc.err })})
			s := e.beginOCR()
			s.start()
			if s.running || !strings.Contains(s.message, tc.message) {
				t.Fatal(s.message)
			}
			if tc.name == "text" && s.text != tc.text {
				t.Fatal("lost spaces or line breaks")
			}
			if tc.name != "text" && s.text != "" {
				t.Fatal("failed recognition exposed text")
			}
			s.start()
			if calls != 2 {
				t.Fatal("retry was not dispatched")
			}
		})
	}
}

func TestOCRCancelAndLateResultDoNotTouchNewSession(t *testing.T) {
	var tasks, updates []func()
	var sawCanceled bool
	e := ocrEditor(t, Config{
		Task: func(fn func()) { tasks = append(tasks, fn) }, Update: func(fn func()) { updates = append(updates, fn) },
		OCR: ocr.Func(func(ctx context.Context, _ image.Image) (string, error) {
			sawCanceled = ctx.Err() != nil
			return "迟到结果", nil
		}),
	})
	s := e.beginOCR()
	s.start()
	s.start()
	if len(tasks) != 1 {
		t.Fatal("duplicate recognition job")
	}
	s.back()
	next := e.beginOCR()
	next.start()
	tasks[0]()
	updates[0]()
	if !sawCanceled || e.ocr != next || next.text != "" || !e.busy {
		t.Fatal("late result updated a newer session")
	}
	e.release()
	if !next.closed || next.source != nil {
		t.Fatal("closing editor retained OCR session")
	}
}

func TestOCRCopyUsesEditedTextAndHistoryRules(t *testing.T) {
	for _, tc := range []struct {
		name       string
		paused     bool
		historyErr error
	}{
		{"normal", false, nil}, {"paused", true, nil}, {"full", false, history.ErrCapacity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &ocrRecorder{err: tc.historyErr}
			clip := &testutil.MemoryClipboard{}
			changed := int64(-1)
			e := ocrEditor(t, Config{Store: store, Clipboard: clip, Paused: func() bool { return tc.paused },
				Settings:       func() history.Settings { s := history.DefaultSettings(); s.CloseEditorAfterCopy = false; return s },
				HistoryChanged: func(id int64) { changed = id },
			})
			s := e.beginOCR()
			s.text = "编辑后的中文\n  x := 1"
			s.copyText()
			got, _ := clip.Read(context.Background())
			if got.Kind != history.Text || string(got.Data) != s.text || s.copying {
				t.Fatal("didn't copy edited text")
			}
			if tc.paused || tc.historyErr != nil {
				if len(store.contents) != 0 || changed != 0 || !strings.Contains(s.message, "未写入历史") {
					t.Fatal("history rules ignored", s.message)
				}
			} else if len(store.contents) != 1 || changed != 42 || store.contents[0].Kind != history.Text {
				t.Fatal("text history was not refreshed")
			}
		})
	}
}

func TestOCRResultViewEditsAndReturns(t *testing.T) {
	e := ocrEditor(t, Config{})
	s := e.beginOCR()
	s.text = "原始识别"
	s.message = "识别完成"
	tt := ui.NewTester(s.view, float32(640), float32(480))
	if _, ok := tt.Find("识别结果"); !ok {
		t.Fatal("missing editable result")
	}
	if err := tt.Click("识别结果"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("修正后的结果")
	if s.text != "修正后的结果" {
		t.Fatal("text area did not edit result", s.text)
	}
	if err := tt.Click("收起文字侧栏"); err != nil {
		t.Fatal(err)
	}
	if !s.closed || e.busy {
		t.Fatal("return did not close OCR")
	}
}

func TestOCRToolbarFitsCompactLayouts(t *testing.T) {
	for _, width := range []int{416, 500, 680, 900} {
		e := ocrEditor(t, Config{})
		tt := ui.NewTester(e.view, float32(width), float32(280))
		for _, label := range []string{"提取文字", "另存 PNG", "复制", "关闭"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.X+r.W > float32(width)+1 {
				t.Fatalf("standalone %d: clipped %s: %+v", width, label, r)
			}
		}
	}
	for _, width := range []int{220, 300, 460, 500, 800} {
		s, tt := selectionTestView(width, 600, width, 600)
		dragSelection(tt, image.Pt(20, 100), image.Pt(width-20, 300))
		for _, label := range []string{"提取文字", "复制", "关闭"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.X+r.W > float32(width)+1 || r.Y+r.H > 601 {
				t.Fatalf("%d: clipped %s: %+v", width, label, r)
			}
		}
		_ = s
	}
}

func TestOCRSidebarStaysInsideOverlayAndPreservesCrop(t *testing.T) {
	for _, width := range []int{220, 640, 1000} {
		s, tt := selectionTestView(width, 600, width, 600)
		s.host.config.Context = context.Background()
		s.host.config.Task = func(fn func()) { fn() }
		s.host.config.Update = func(fn func()) { fn() }
		s.host.config.OCR = ocr.Func(func(context.Context, image.Image) (string, error) { return "截图文字\nEnglish 123", nil })
		dragSelection(tt, image.Pt(20, 80), image.Pt(min(400, width-20), 300))
		area := s.area()
		if err := tt.Click("提取文字"); err != nil {
			t.Fatal(err)
		}
		panel, ok := tt.Find("文字识别侧栏")
		if !ok || panel.X < 0 || panel.Y < 0 || panel.X+panel.W > float32(width) || panel.Y+panel.H > 600 {
			t.Fatalf("%d: sidebar is missing or off-screen: %+v", width, panel)
		}
		tools, ok := tt.Find("截图工具栏")
		if !ok || tools.X < 0 || tools.Y < 0 || tools.X+tools.W > float32(width)+1 || tools.Y+tools.H > 601 {
			t.Fatal("toolbar disappeared or left the display", tools)
		}
		if tools.X < panel.X+panel.W && tools.X+tools.W > panel.X && tools.Y < panel.Y+panel.H && tools.Y+tools.H > panel.Y {
			t.Fatal("sidebar covers the toolbar", tools, panel)
		}
		for _, label := range []string{"矩形", "箭头", "另存 PNG", "复制", "关闭"} {
			r, ok := tt.Find(label)
			if !ok || r.X < tools.X || r.Y < tools.Y || r.X+r.W > tools.X+tools.W+1 || r.Y+r.H > tools.Y+tools.H+1 {
				t.Fatalf("toolbar control is clipped: %s %+v", label, r)
			}
		}
		if err := tt.Click("矩形"); err != nil {
			t.Fatal(err)
		}
		if s.edit.tool != annotate.Rectangle || s.edit.busy || s.edit.ocr == nil {
			t.Fatal("toolbar stayed disabled after OCR")
		}
		for _, label := range []string{"识别结果", "收起文字侧栏"} {
			r, ok := tt.Find(label)
			if !ok || r.X < panel.X || r.Y < panel.Y || r.X+r.W > panel.X+panel.W+1 || r.Y+r.H > panel.Y+panel.H+1 {
				t.Fatalf("%d: sidebar control clipped: %s %+v in %+v", width, label, r, panel)
			}
		}
		button, _ := tt.Find("复制文字")
		if button.H == 0 || button.Y+button.H > panel.Y+panel.H {
			tt.Scroll(ui.Point{X: panel.X + panel.W - 4, Y: panel.Y + panel.H/2}, 0, 400)
		}
		for _, label := range []string{"复制文字", "重新识别"} {
			r, ok := tt.Find(label)
			if !ok || r.H == 0 || r.Y < panel.Y || r.Y+r.H > panel.Y+panel.H+1 {
				t.Fatalf("narrow sidebar action is inaccessible: %s %+v", label, r)
			}
		}
		if s.area() != area || s.edit.ocr == nil || s.edit.ocr.text != "截图文字\nEnglish 123" {
			t.Fatal("sidebar changed the crop or lost the result")
		}
		if width == 1000 && panel.X <= float32(area.Max.X) {
			t.Fatal("sidebar did not use free space to the right of the selection")
		}
		testutil.WritePreview(t, tt.Image(), "capture-ocr-sidebar.png")
		tt.Key(0, ui.KeyEscape)
		if s.closed || s.edit.ocr != nil || s.edit.busy || s.area() != area {
			t.Fatal("Escape closed the screenshot or changed its selection")
		}
	}
}

func TestOCRSidebarInStandaloneEditor(t *testing.T) {
	for _, width := range []int{416, 900} {
		clip := &testutil.MemoryClipboard{}
		e := ocrEditor(t, Config{
			OCR:   ocr.Func(func(context.Context, image.Image) (string, error) { return "可编辑的文字", nil }),
			Store: &ocrRecorder{}, Clipboard: clip,
			Settings: func() history.Settings {
				settings := history.DefaultSettings()
				settings.CloseEditorAfterCopy = false
				return settings
			},
		})
		tt := ui.NewTester(e.view, float32(width), float32(480))
		if err := tt.Click("提取文字"); err != nil {
			t.Fatal(err)
		}
		panel, ok := tt.Find("文字识别侧栏")
		canvas, _ := tt.Find("截图画布")
		if !ok || panel.X < canvas.X+canvas.W || panel.X+panel.W > float32(width)+1 || canvas.W <= 0 {
			t.Fatal("sidebar did not sit alongside the image", panel, canvas)
		}
		tools, ok := tt.Find("截图工具栏")
		if !ok || tools.Y < panel.Y+panel.H-1 {
			t.Fatal("standalone toolbar disappeared or overlaps sidebar", tools, panel)
		}
		if err := tt.Click("矩形"); err != nil {
			t.Fatal(err)
		}
		if e.tool != annotate.Rectangle || e.busy || e.ocr == nil {
			t.Fatal("standalone toolbar is disabled after OCR")
		}
		if err := tt.Click("识别结果"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("修改后的文字")
		if e.ocr.text != "修改后的文字" {
			t.Fatal("sidebar result was not editable")
		}
		if err := tt.Click("复制文字"); err != nil {
			t.Fatal(err)
		}
		copied, _ := clip.Read(context.Background())
		if copied.Kind != history.Text || string(copied.Data) != "修改后的文字" || e.ocr == nil {
			t.Fatal("sidebar did not copy edited text or ignored keep-open setting")
		}
		testutil.WritePreview(t, tt.Image(), "editor-ocr-sidebar.png")
		tt.Key(0, ui.KeyEscape)
		if e.ocr != nil || e.closed || e.busy {
			t.Fatal("Escape did not restore the editor")
		}
		if _, ok := tt.Find("另存 PNG"); !ok {
			t.Fatal("closing the sidebar did not restore the toolbar")
		}
	}
}

func TestOCRSidebarEscapeCancelsRunningTask(t *testing.T) {
	var jobs []func()
	var canceled bool
	e := ocrEditor(t, Config{
		Task: func(fn func()) { jobs = append(jobs, fn) },
		OCR: ocr.Func(func(ctx context.Context, _ image.Image) (string, error) {
			canceled = ctx.Err() != nil
			return "迟到文字", nil
		}),
	})
	tt := ui.NewTester(e.view, float32(900), float32(480))
	if err := tt.Click("提取文字"); err != nil {
		t.Fatal(err)
	}
	s := e.ocr
	if s == nil || !s.running || len(jobs) != 1 {
		t.Fatal("OCR was not started")
	}
	tt.Key(0, ui.KeyEscape)
	if e.ocr != nil || e.busy || e.closed || !s.closed {
		t.Fatal("Escape closed the editor or kept the task active")
	}
	jobs[0]()
	if !canceled || s.text != "" || e.ocr != nil {
		t.Fatal("canceled result was applied")
	}
}

func TestOCRSidebarRefreshesChangedSelection(t *testing.T) {
	s, tt := selectionTestView(1000, 700, 1000, 700)
	s.host.config.Context = context.Background()
	s.host.config.Task = func(fn func()) { fn() }
	s.host.config.Update = func(fn func()) { fn() }
	var recognized image.Image
	s.host.config.OCR = ocr.Func(func(_ context.Context, im image.Image) (string, error) { recognized = im; return "新结果", nil })
	dragSelection(tt, image.Pt(20, 80), image.Pt(400, 300))
	if err := tt.Click("提取文字"); err != nil {
		t.Fatal(err)
	}
	session := s.edit.ocr
	dragSelection(tt, image.Pt(100, 160), image.Pt(110, 170))
	if s.edit.ocr != session || session.text != "" || !strings.Contains(session.message, "选区已变化") {
		t.Fatal("changed crop kept stale OCR text or closed sidebar")
	}
	if err := tt.Click("重新识别"); err != nil {
		t.Fatal(err)
	}
	area := s.area()
	if session.text != "新结果" || session.area != area || recognized.Bounds() != image.Rect(0, 0, area.Dx(), area.Dy()) || recognized.At(0, 0) != s.edit.doc.Base.At(area.Min.X, area.Min.Y) {
		t.Fatal("recognition did not use the adjusted selection")
	}
}

func TestOCRControlsAvoidTaskbarAtEveryEdgeAndScale(t *testing.T) {
	for _, tc := range []struct {
		edge  string
		scale float64
		width int
	}{
		{"bottom", 1, 800}, {"bottom", 1.5, 800}, {"bottom", 2, 1000}, {"left", 1.5, 800}, {"right", 2, 800}, {"top", 1, 800}, {"bottom", 1, 220},
	} {
		physicalW, physicalH := int(float64(tc.width)*tc.scale), int(600*tc.scale)
		s, tt := selectionTestView(physicalW, physicalH, tc.width, 600)
		bounds := image.Rect(-physicalW, 120, 0, 120+physicalH)
		work := bounds
		bar := int(48 * tc.scale)
		switch tc.edge {
		case "bottom":
			work.Max.Y -= bar
		case "top":
			work.Min.Y += bar
		case "left":
			work.Min.X += bar
		case "right":
			work.Max.X -= bar
		}
		s.frames[0].display.Bounds, s.frames[0].display.WorkArea = bounds, work
		s.host.config.Context = context.Background()
		s.host.config.Task = func(fn func()) { fn() }
		s.host.config.Update = func(fn func()) { fn() }
		s.host.config.OCR = ocr.Func(func(context.Context, image.Image) (string, error) { return "OCR text", nil })
		dragSelection(tt, image.Pt(20, 440), image.Pt(min(tc.width-20, 400), 590))
		area := s.area()
		if err := tt.Click("提取文字"); err != nil {
			t.Fatal(err)
		}
		safe := overlayWorkRect(s.frames[0].display, float32(tc.width), 600)
		for _, label := range []string{"截图工具栏", "文字识别侧栏", "重新识别", "复制文字"} {
			r, ok := tt.Find(label)
			if !ok || r.W <= 0 || r.H <= 0 || r.X < safe.X || r.Y < safe.Y || r.X+r.W > safe.X+safe.W+1 || r.Y+r.H > safe.Y+safe.H+1 {
				t.Fatalf("%s %.1fx width %d: %s covered by taskbar: %+v safe=%+v", tc.edge, tc.scale, tc.width, label, r, safe)
			}
		}
		if s.area() != area {
			t.Fatal("work area changed screenshot pixels")
		}
		if tc.scale == 1.5 && tc.edge == "bottom" {
			testutil.WritePreview(t, tt.Image(), "capture-ocr-workarea.png")
		}
	}
}
