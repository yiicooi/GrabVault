//go:build windows && integration

package capture

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"

	"grabvault/internal/annotate"
	"grabvault/internal/platform"
)

type captureObservation struct {
	visible bool
	pixels  *image.RGBA
	err     error
}

type observedScreen struct {
	app      *nativeHost
	display  platform.Display
	observed chan captureObservation
}

func (s *observedScreen) Displays() ([]platform.Display, error) {
	return []platform.Display{s.display}, nil
}

func (s *observedScreen) CursorDisplay() (platform.Display, error) { return s.display, nil }

func (s *observedScreen) Capture(ctx context.Context, d platform.Display) (*image.RGBA, error) {
	var visible bool
	mygo.RunOnMain(func() {
		// A delayed second click/shortcut must not reopen history mid-capture.
		s.app.show()
		visible = s.app.win.IsVisible()
	})
	pixels, err := (platform.Desktop{}).Capture(ctx, d)
	s.observed <- captureObservation{visible: visible, pixels: pixels, err: err}
	return pixels, err
}

// Only an 80x80 patch of our synthetic background/main test windows is read.
// No pixels from the user's applications are saved, logged or uploaded.
func TestWindowsCaptureVisibilityAndNoFadeGhost(t *testing.T) {
	a := testApp
	user := windows.NewLazySystemDLL("user32.dll")
	green := color.RGBA{R: 17, G: 211, B: 61, A: 255}
	var backdrop *mygo.Window
	var originalTop bool
	var region image.Rectangle
	var setupErr error
	mygo.RunOnMain(func() {
		a.show()
		originalTop = a.win.IsAlwaysOnTop()
		var r struct{ Left, Top, Right, Bottom int32 }
		if ok, _, err := user.NewProc("GetWindowRect").Call(a.win.NativeHandle(), uintptr(unsafe.Pointer(&r))); ok == 0 {
			setupErr = err
			return
		}
		region = image.Rect(int(r.Left)+150, int(r.Top)+150, int(r.Left)+230, int(r.Top)+230)
		backdrop = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault · 截图底色测试", Width: 240, Height: 200, Frameless: true, AlwaysOnTop: true, Content: ui.View(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(green.R, green.G, green.B)))
		})})
	})
	if setupErr != nil {
		t.Fatal(setupErr)
	}
	waitWindows(t, func() bool { return backdrop.IsVisible() })
	originalScreens := a.screens
	originalHide := a.settings.HideMainOnCapture
	defer func() {
		mygo.RunOnMain(func() {
			if a.editor != nil {
				a.editor.win.Close()
			}
			a.screens = originalScreens
			a.settings.HideMainOnCapture = originalHide
			backdrop.Destroy()
			a.win.SetAlwaysOnTop(originalTop)
		})
	}()
	mygo.RunOnMain(func() {
		user.NewProc("SetWindowPos").Call(backdrop.NativeHandle(), ^uintptr(0), uintptr(region.Min.X-30), uintptr(region.Min.Y-30), 240, 200, 0x0040|0x0010)
		a.win.SetAlwaysOnTop(true)
	})
	for _, hide := range []bool{true, false} {
		probe := &observedScreen{app: a, display: platform.Display{Bounds: region}, observed: make(chan captureObservation, 1)}
		mygo.RunOnMain(func() {
			a.show()
			user.NewProc("SetWindowPos").Call(a.win.NativeHandle(), ^uintptr(0), 0, 0, 0, 0, 0x0001|0x0002|0x0040)
			setupErr = platform.SettleCapture(a.ctx, nil)
			a.settings.HideMainOnCapture = hide
			a.screens = probe
		})
		if setupErr != nil {
			t.Fatal(setupErr)
		}
		// A history window recreated from tray idle must finish its first
		// presented frame before we can test a subsequent hide transition.
		deadline := time.Now().Add(3 * time.Second)
		for {
			baseline, err := (platform.Desktop{}).Capture(a.ctx, probe.display)
			if err != nil {
				t.Fatal(err)
			}
			if !allPixels(baseline, green) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("test background isn't underneath the main test window")
			}
			time.Sleep(20 * time.Millisecond)
		}
		mygo.RunOnMain(func() { a.capture(true, nil) })
		var result captureObservation
		select {
		case result = <-probe.observed:
		case <-time.After(10 * time.Second):
			t.Fatal("capture preparation timed out")
		}
		if result.err != nil {
			t.Fatal(result.err)
		}
		if hide && result.visible {
			t.Fatal("main window was visible when capture began")
		}
		if hide && !allPixels(result.pixels, green) {
			t.Fatal("captured pixels contain a window/fade ghost instead of the solid test background")
		}
		if !hide && (!result.visible || allPixels(result.pixels, green)) {
			t.Fatal("disabling automatic hiding didn't include the main window")
		}
		waitWindows(t, func() bool { return a.editor != nil && a.editor.win.IsVisible() })
		mygo.RunOnMain(func() { a.editor.win.Close() })
		waitWindows(t, func() bool { return a.editor == nil && a.win.IsVisible() })
	}
}

func allPixels(im *image.RGBA, want color.RGBA) bool {
	if im == nil {
		return false
	}
	for y := 0; y < im.Bounds().Dy(); y++ {
		for x := 0; x < im.Bounds().Dx(); x++ {
			if im.RGBAAt(x, y) != want {
				return false
			}
		}
	}
	return true
}

// Pending in-image edits must be included even when Copy is clicked before
// Enter. This uses synthetic pixels and the suite's in-memory clipboard.
func TestWindowsInlineTextExportAndSmallEditor(t *testing.T) {
	a := testApp
	var closeAfterCopy bool
	mygo.RunOnMain(func() { closeAfterCopy = a.settings.CloseEditorAfterCopy; a.settings.CloseEditorAfterCopy = false })
	defer mygo.RunOnMain(func() { a.settings.CloseEditorAfterCopy = closeAfterCopy })
	// Keep this test from contributing records to the shared pipeline suite.
	wasPaused := a.paused.Swap(true)
	defer a.paused.Store(wasPaused)
	var e *Editor
	mygo.RunOnMain(func() {
		im := image.NewRGBA(image.Rect(0, 0, 320, 120))
		draw.Draw(im, im.Bounds(), image.NewUniform(color.RGBA{R: 240, G: 244, B: 250, A: 255}), image.Point{}, draw.Src)
		a.openEditor(im, im.Bounds(), nil)
		e = a.editor
	})
	defer mygo.RunOnMain(func() {
		if !e.closed {
			e.win.Close()
		}
	})
	waitWindows(t, e.win.IsVisible)
	mygo.RunOnMain(func() {
		w, h := e.win.ContentSize()
		if w > 600 || h > 400 {
			t.Errorf("small screenshot opened a large canvas: %dx%d", w, h)
		}
		e.tool = annotate.Text
		e.beginText(image.Pt(20, 20))
		e.text = "原位编辑\n中文标注"
		e.export(false)
	})
	waitWindows(t, func() bool { return !e.busy && !e.rendering })
	for _, label := range []string{"首次输入", "再次编辑"} {
		if label == "再次编辑" {
			mygo.RunOnMain(func() {
				e.beginText(image.Pt(24, 24))
				e.text = "修改后的标注"
				e.export(false)
			})
			waitWindows(t, func() bool { return !e.busy && !e.rendering })
		}
		content, err := a.source.Read(a.ctx)
		if err != nil {
			t.Fatal(err)
		}
		copied, err := png.Decode(bytes.NewReader(content.Data))
		if err != nil {
			t.Fatal(err)
		}
		var expected *image.RGBA
		mygo.RunOnMain(func() {
			if e.textEdit != nil || len(e.doc.Marks) != 1 {
				t.Errorf("%s: copy didn't commit exactly one annotation", label)
			}
			expected = e.doc.Render(nil)
		})
		actual := image.NewRGBA(copied.Bounds())
		draw.Draw(actual, actual.Bounds(), copied, copied.Bounds().Min, draw.Src)
		if actual.Bounds() != image.Rect(0, 0, 320, 120) || !bytes.Equal(actual.Pix, expected.Pix) {
			t.Fatalf("%s: PNG differs from the committed text / includes editor padding", label)
		}
	}
}

// Native pointer messages target our synthetic selection surface only. No
// system mouse events or clipboard writes are involved.
func TestWindowsSelectionCopyButtonAndDoubleClick(t *testing.T) {
	a := testApp
	wasPaused := a.paused.Swap(true)
	defer a.paused.Store(wasPaused)
	for _, how := range []string{"button", "double-click"} {
		t.Run(how, func(t *testing.T) {
			mygo.RunOnMain(func() { a.capture(false, nil) })
			waitWindows(t, func() bool { return a.selection != nil && a.selection.windows[0].IsVisible() })
			var overlay *mygo.Window
			mygo.RunOnMain(func() {
				s := a.selection
				s.beginDrag(0, image.Pt(80, 100), 8, 1)
				s.endDrag(image.Pt(360, 300), false)
				overlay = s.windows[0]
				overlay.Focus()
			})
			if _, err := overlay.CapturePage(); err != nil {
				t.Fatal(err)
			}
			mygo.RunOnMain(func() {
				user := windows.NewLazySystemDLL("user32.dll")
				hwnd, _, _ := user.NewProc("GetFocus").Call()
				if hwnd == 0 {
					t.Error("selection surface has no pointer focus")
					return
				}
				var client struct{ Left, Top, Right, Bottom int32 }
				if ok, _, err := user.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client))); ok == 0 {
					t.Error(err)
					return
				}
				w, h := overlay.ContentSize()
				s := a.selection
				fit := annotate.FitImage(float64(w), float64(h), s.frames[0].image.Bounds().Dx(), s.frames[0].image.Bounds().Dy())
				cut := selectionRect(fit, s.area())
				x, y := cut.X+cut.W/2, cut.Y+cut.H/2
				message := uintptr(0x0203) // WM_LBUTTONDBLCLK
				if how == "button" {
					actions := overlayToolbarRect(cut, float32(w), float32(h))
					x, y = actions.X+actions.W-30, actions.Y+23
					message = 0x0201 // WM_LBUTTONDOWN
				}
				xp := int(math.Round(float64(x) * float64(client.Right-client.Left) / float64(w)))
				yp := int(math.Round(float64(y) * float64(client.Bottom-client.Top) / float64(h)))
				point := uintptr(uint16(xp)) | uintptr(uint16(yp))<<16
				user.NewProc("SendMessageW").Call(hwnd, 0x0200, 0, point)
				if how == "double-click" {
					user.NewProc("SendMessageW").Call(hwnd, 0x0201, 1, point)
					user.NewProc("SendMessageW").Call(hwnd, 0x0202, 0, point)
				}
				user.NewProc("SendMessageW").Call(hwnd, message, 1, point)
				user.NewProc("SendMessageW").Call(hwnd, 0x0202, 0, point)
			})
			waitWindows(t, func() bool { return a.selection == nil && a.editor == nil && !a.capturing })
			content, err := a.source.Read(a.ctx)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(content.Data))
			if err != nil || cfg.Width != 280 || cfg.Height != 200 {
				t.Fatal("overlay completion didn't copy the selected region", cfg, err)
			}
		})
	}
}
