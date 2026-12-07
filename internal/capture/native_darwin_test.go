//go:build darwin && integration

package capture

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"grabvault/internal/annotate"
	"grabvault/internal/history"
	"grabvault/internal/ocr"
	"grabvault/internal/platform"
	"grabvault/internal/testutil"
)

type macTextScreens struct{ platform.Desktop }

func (macTextScreens) Capture(ctx context.Context, d platform.Display) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open("../ocr/testdata/light.png")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fixture, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	im := image.NewRGBA(image.Rect(0, 0, d.Bounds.Dx(), d.Bounds.Dy()))
	draw.Draw(im, im.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(im, fixture.Bounds().Add(image.Pt(40, 60)), fixture, fixture.Bounds().Min, draw.Src)
	return im, nil
}

func TestMacOSSelectionAnnotationAndVisionSidebar(t *testing.T) {
	a := testApp
	mygo.RunOnMain(func() {
		a.screens = macTextScreens{}
		a.config.OCR = ocr.New("")
		a.settings.CloseEditorAfterCopy = false
		a.capture(false, nil)
	})
	defer mygo.RunOnMain(func() { a.Cancel() })
	testutil.WaitDesktop(t, func() bool { return a.selection != nil && a.selection.windows[0].IsVisible() })
	var e *Editor
	var session *ocrSession
	var windowCount int
	mygo.RunOnMain(func() {
		s := a.selection
		d := mygo.Screen.Displays()[0]
		if s.windows[0].Bounds() != d.Bounds {
			t.Errorf("overlay bounds = %+v, monitor = %+v", s.windows[0].Bounds(), d.Bounds)
		}
		if s.frames[0].image.Bounds().Dx() != s.frames[0].display.Bounds.Dx() {
			t.Error("capture lost physical pixel resolution")
		}
		s.beginDrag(0, image.Pt(20, 40), 8, 1)
		s.endDrag(image.Pt(1100, 500), false)
		e = a.editor
		windowCount = len(mygo.Windows())
		e.extractText()
		session = e.ocr
	})
	testutil.WaitDesktop(t, func() bool { return session != nil && !session.running })
	mygo.RunOnMain(func() {
		if !strings.Contains(session.text, "截图文字识别") || !strings.Contains(session.text, "English 123") {
			t.Errorf("Vision result: %q (%s)", session.text, session.message)
		}
		if len(mygo.Windows()) != windowCount || !e.win.IsVisible() {
			t.Error("OCR changed the screenshot windows")
		}
		e.AddMark(annotate.Mark{Tool: annotate.Rectangle, From: image.Pt(30, 50), To: image.Pt(200, 150), Color: color.NRGBA{R: 255, A: 255}, Width: 3})
	})
	testutil.WaitDesktop(t, func() bool { return !e.rendering })
	mygo.RunOnMain(func() { e.Export(false) })
	testutil.WaitDesktop(t, func() bool { return !e.Busy() })
	content, err := a.source.Read(a.ctx)
	if err != nil || content.Kind != history.Image {
		t.Fatal("image copy failed", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(content.Data))
	if err != nil || cfg.Width != 1080 || cfg.Height != 460 {
		t.Fatal("export includes UI or lost pixel dimensions", cfg, err)
	}
	mygo.RunOnMain(session.copyText)
	testutil.WaitDesktop(t, func() bool { return !session.copying })
	content, err = a.source.Read(a.ctx)
	if err != nil || content.Kind != history.Text || !strings.Contains(string(content.Data), "GrabVault 2026") {
		t.Fatal("recognized text was not copied", err)
	}
	mygo.RunOnMain(a.Cancel)
	testutil.WaitDesktop(t, func() bool { return !a.Active() && a.win.IsVisible() })
}

func TestMacOSRealScreenCapture(t *testing.T) {
	if os.Getenv("GRABVAULT_TEST_SCREEN_CAPTURE") != "1" {
		t.Skip("set GRABVAULT_TEST_SCREEN_CAPTURE=1 to capture the desktop in memory")
	}
	d, err := (platform.Desktop{}).CursorDisplay()
	if err != nil {
		t.Fatal(err)
	}
	im, err := (platform.Desktop{}).Capture(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if im.Bounds().Dx() != d.Bounds.Dx() || im.Bounds().Dy() != d.Bounds.Dy() {
		t.Fatal("capture size does not match display pixels")
	}
}
