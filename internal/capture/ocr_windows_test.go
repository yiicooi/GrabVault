//go:build windows && integration

package capture

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo"

	"grabvault/internal/annotate"
	"grabvault/internal/history"
	"grabvault/internal/ocr"
)

func TestWindowsOCRSidebarPreservesSelectionAndCopiesText(t *testing.T) {
	a := testApp
	var previous ocr.Recognizer
	var e *Editor
	var s *ocrSession
	var area image.Rectangle
	var windowCount int
	var originalClose bool
	mygo.RunOnMain(func() {
		previous = a.config.OCR
		originalClose = a.settings.CloseEditorAfterCopy
		a.config.OCR = ocr.Func(func(context.Context, image.Image) (string, error) { return "识别结果\nEnglish 123", nil })
		a.capture(false, nil)
	})
	defer mygo.RunOnMain(func() { a.Cancel(); a.config.OCR = previous; a.settings.CloseEditorAfterCopy = originalClose })
	waitWindows(t, func() bool { return a.selection != nil && a.selection.windows[0].IsVisible() })
	mygo.RunOnMain(func() {
		a.selection.beginDrag(0, image.Pt(30, 40), 8, 1)
		a.selection.endDrag(image.Pt(530, 340), false)
		e = a.editor
		area = e.exportArea()
		windowCount = len(mygo.Windows())
		e.extractText()
		s = e.ocr
	})
	waitWindows(t, func() bool { return s != nil && !s.running && e.win.IsVisible() })
	mygo.RunOnMain(func() {
		if len(mygo.Windows()) != windowCount {
			t.Error("OCR opened an extra native window")
		}
		if e.busy {
			t.Error("OCR kept the image toolbar disabled")
		}
		a.settings.CloseEditorAfterCopy = false
		e.AddMark(annotate.Mark{Tool: annotate.Rectangle, From: area.Min.Add(image.Pt(10, 10)), To: area.Min.Add(image.Pt(80, 60)), Color: color.NRGBA{R: 255, A: 255}, Width: 3})
	})
	waitWindows(t, func() bool { return !e.rendering })
	mygo.RunOnMain(func() { e.Export(false) })
	waitWindows(t, func() bool { return !e.busy })
	imageContent, err := a.source.Read(a.ctx)
	if err != nil || imageContent.Kind != history.Image {
		t.Fatal("image copy failed with OCR sidebar open", err)
	}
	imageConfig, err := png.DecodeConfig(bytes.NewReader(imageContent.Data))
	if err != nil || imageConfig.Width != area.Dx() || imageConfig.Height != area.Dy() {
		t.Fatal("image copy included sidebar or toolbar", imageConfig, err)
	}
	mygo.RunOnMain(func() {
		if e.ocr != s || !e.win.IsVisible() || e.exportArea() != area || len(e.doc.Marks) != 1 {
			t.Error("image editing/copy lost OCR sidebar or capture state")
		}
		a.settings.CloseEditorAfterCopy = originalClose
	})
	mygo.RunOnMain(func() { s.back() })
	waitWindows(t, func() bool { return e.win.IsVisible() && e.ocr == nil && s.closed })
	mygo.RunOnMain(func() {
		if e.busy || e.exportArea() != area || e.closed {
			t.Error("return lost the selected editor")
		}
		e.extractText()
		s = e.ocr
	})
	waitWindows(t, func() bool { return e.win.IsVisible() && !s.running })
	mygo.RunOnMain(func() { s.text = "编辑后的中文\n  x := 123"; s.copyText() })
	waitWindows(t, func() bool { return !s.copying || s.closed })
	content, err := a.source.Read(a.ctx)
	if err != nil || content.Kind != history.Text || string(content.Data) != "编辑后的中文\n  x := 123" {
		t.Fatalf("OCR did not copy the edited text: %v %q", err, content.Data)
	}
	mygo.RunOnMain(func() {
		if a.settings.CloseEditorAfterCopy && (!e.closed || !s.closed || a.Active()) {
			t.Error("successful copy left OCR/editor windows active")
		}
	})
}

func TestWindowsOCRCancelClosesSidebar(t *testing.T) {
	a := testApp
	var previous ocr.Recognizer
	var s *ocrSession
	started := make(chan context.Context, 1)
	finished := make(chan struct{})
	mygo.RunOnMain(func() {
		previous = a.config.OCR
		a.config.OCR = ocr.Func(func(ctx context.Context, _ image.Image) (string, error) {
			started <- ctx
			<-ctx.Done()
			close(finished)
			return "迟到的结果", nil
		})
		a.capture(true, nil)
	})
	defer mygo.RunOnMain(func() { a.Cancel(); a.config.OCR = previous })
	waitWindows(t, func() bool { return a.editor != nil && a.editor.win.IsVisible() })
	mygo.RunOnMain(func() { a.editor.extractText(); s = a.editor.ocr })
	ctx := <-started
	waitWindows(t, func() bool { return s.active() && a.editor.win.IsVisible() })
	mygo.RunOnMain(func() { s.back() })
	<-finished
	waitWindows(t, func() bool { return a.editor != nil && a.editor.win.IsVisible() })
	mygo.RunOnMain(func() {
		if ctx.Err() == nil || !s.closed || s.text != "" || a.editor.busy || a.editor.ocr != nil {
			t.Error("cancel retained OCR work or result state")
		}
	})
}
