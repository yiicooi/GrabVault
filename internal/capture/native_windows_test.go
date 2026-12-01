//go:build windows && integration

package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"grabvault/internal/annotate"
	"grabvault/internal/history"
)

func TestWindowsSelectionAndExport(t *testing.T) {
	a := testApp
	mygo.RunOnMain(func() { a.capture(false, nil) })
	waitWindows(t, func() bool {
		if a.selection == nil {
			return false
		}
		for _, w := range a.selection.windows {
			if !w.IsVisible() {
				return false
			}
		}
		return true
	})
	var selectionErr error
	mygo.RunOnMain(func() {
		s := a.selection
		for i, w := range s.windows {
			var rect struct{ Left, Top, Right, Bottom int32 }
			ok, _, err := windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowRect").Call(w.NativeHandle(), uintptr(unsafe.Pointer(&rect)))
			bounds := s.frames[i].display.Bounds
			if ok == 0 {
				selectionErr = err
				break
			}
			if int(rect.Left) != bounds.Min.X || int(rect.Top) != bounds.Min.Y || int(rect.Right) != bounds.Max.X || int(rect.Bottom) != bounds.Max.Y {
				selectionErr = fmt.Errorf("overlay %d doesn't align with its display", i)
				break
			}
		}
		s.cancel()
	})
	if selectionErr != nil {
		t.Fatal(selectionErr)
	}
	mygo.RunOnMain(func() { a.capture(false, nil) })
	waitWindows(t, func() bool {
		return a.selection != nil && len(a.selection.windows) > 0 && a.selection.windows[0].IsVisible()
	})
	var overlay *mygo.Window
	origin := color.RGBA{R: 231, G: 52, B: 91, A: 255}
	mygo.RunOnMain(func() {
		s := a.selection
		s.frames[0].image.SetRGBA(60, 60, origin)
		s.frames[0].bitmap.Update(s.frames[0].image)
		s.beginDrag(0, image.Pt(30, 40), 8, 1)
		s.endDrag(image.Pt(330, 240), false)
		if a.editor == nil || a.editor.owner != s || a.editor.win != s.windows[0] || s.closed || !s.selected || !a.capturing {
			t.Error("releasing the selection didn't keep the editor in the same overlay")
		}
		s.beginDrag(0, image.Pt(150, 140), 8, 1)
		s.endDrag(image.Pt(180, 160), false)
		s.beginDrag(0, image.Pt(360, 260), 8, 1)
		s.endDrag(image.Pt(410, 290), false)
		if s.area() != image.Rect(60, 60, 410, 290) {
			t.Errorf("adjusted area mismatch: %v", s.area())
		}
		overlay = s.windows[0]
		overlay.Focus()
	})
	// Annotation tools are already available before any confirmation.
	var e *Editor
	mygo.RunOnMain(func() {
		e = a.editor
		if e.win != overlay || e.exportArea() != image.Rect(60, 60, 410, 290) {
			t.Error("annotation editor replaced the screenshot overlay")
		}
		e.doc.Add(annotate.Mark{Tool: annotate.Rectangle, From: image.Pt(90, 90), To: image.Pt(200, 150), Width: 3, Color: color.NRGBA{G: 255, A: 255}})
		e.render()
	})
	waitWindows(t, func() bool { return !e.rendering })
	if _, err := overlay.CapturePage(); err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() {
		user := windows.NewLazySystemDLL("user32.dll")
		hwnd, _, _ := user.NewProc("GetFocus").Call()
		if hwnd == 0 {
			t.Error("selection surface has no keyboard focus")
			return
		}
		user.NewProc("SendMessageW").Call(hwnd, 0x0100, 0x0D, 1|0x1C<<16)
		user.NewProc("SendMessageW").Call(hwnd, 0x0101, 0x0D, 1|0x1C<<16|1<<30|1<<31)
	})
	waitWindows(t, func() bool { return a.selection == nil && a.editor == nil && e.closed && !a.capturing })
	got, err := a.source.Read(a.ctx)
	if err != nil || got.Kind != history.Image || len(got.Data) == 0 {
		t.Fatalf("PNG copy failed: %v", err)
	}
	copied, err := png.Decode(bytes.NewReader(got.Data))
	if err != nil {
		t.Fatal(err)
	}
	if copied.Bounds() != image.Rect(0, 0, 350, 230) || color.RGBAModel.Convert(copied.At(0, 0)) != origin || color.RGBAModel.Convert(copied.At(30, 30)) != (color.RGBA{G: 255, A: 255}) {
		t.Fatal("overlay export didn't preserve final crop / annotation coordinates")
	}
}

// Failures are injected without reading or replacing the system clipboard.
type exportTestClipboard struct {
	*memoryClipboard
	writeErr error
}

type exportTestStore struct {
	history.HistoryStore
	addErr error
}

func TestWindowsScreenshotCopyLifecycle(t *testing.T) {
	a := testApp
	originalSettings, originalSource, originalStore := a.settings, a.source, a.store
	originalPaused := a.paused.Load()
	originalWarning := a.lastWarning
	defer mygo.RunOnMain(func() {
		if a.editor != nil {
			a.editor.win.Close()
		}
		a.settings, a.source, a.store = originalSettings, originalSource, originalStore
		a.paused.Store(originalPaused)
		a.lastWarning = originalWarning
		a.show()
	})
	for i, tc := range []struct {
		name                   string
		closeAfterCopy, paused bool
		copyErr, historyErr    error
	}{
		{name: "default-close", closeAfterCopy: true},
		{name: "keep-open", closeAfterCopy: false},
		{name: "copy-fails", closeAfterCopy: true, copyErr: errors.New("clipboard unavailable")},
		{name: "history-fails", closeAfterCopy: true, historyErr: history.ErrCapacity},
		{name: "paused-copy-still-closes", closeAfterCopy: true, paused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := &exportTestClipboard{memoryClipboard: &memoryClipboard{}, writeErr: tc.copyErr}
			before, err := originalStore.List(a.ctx, history.Query{Kind: history.Image})
			if err != nil {
				t.Fatal(err)
			}
			var e *Editor
			mygo.RunOnMain(func() {
				a.lastWarning = time.Now() // Do not show OS toasts for injected errors.
				a.settings.CloseEditorAfterCopy = tc.closeAfterCopy
				a.source = source
				a.store = &exportTestStore{HistoryStore: originalStore, addErr: tc.historyErr}
				a.paused.Store(tc.paused)
				a.show()
				a.win.Hide()
				im := image.NewRGBA(image.Rect(0, 0, 180, 100))
				for p := 0; p < len(im.Pix); p += 4 {
					im.Pix[p], im.Pix[p+1], im.Pix[p+2], im.Pix[p+3] = uint8(40+i), 140, 200, 255
				}
				a.openEditor(im, im.Bounds(), []*mygo.Window{a.win})
				e = a.editor
			})
			defer mygo.RunOnMain(func() {
				if !e.closed {
					e.win.Close()
				}
			})
			waitWindows(t, e.win.IsVisible)
			mygo.RunOnMain(func() { e.export(false) })
			waitWindows(t, func() bool { return !e.busy })
			shouldClose := tc.closeAfterCopy && tc.copyErr == nil && tc.historyErr == nil
			mygo.RunOnMain(func() {
				if e.closed != shouldClose {
					t.Errorf("editor closed=%t, want %t", e.closed, shouldClose)
				}
				if tc.copyErr != nil && !strings.Contains(e.message, "复制失败") {
					t.Error("clipboard failure wasn't explained")
				}
				if tc.historyErr != nil && (!strings.Contains(e.message, "已复制") || !strings.Contains(e.message, "未写入历史")) {
					t.Error("history failure wasn't distinguished from clipboard success")
				}
				if tc.paused && !strings.Contains(a.status, "记录已暂停") {
					t.Error("paused history wasn't explained after closing")
				}
			})
			content, _ := source.Read(a.ctx)
			if (len(content.Data) > 0) != (tc.copyErr == nil) {
				t.Error("clipboard contents don't match the copy result")
			}
			after, err := originalStore.List(a.ctx, history.Query{Kind: history.Image})
			if err != nil {
				t.Fatal(err)
			}
			wantCount := len(before)
			if tc.copyErr == nil && tc.historyErr == nil && !tc.paused {
				wantCount++
			}
			if len(after) != wantCount {
				t.Errorf("history count=%d, want %d", len(after), wantCount)
			}
			for _, row := range after {
				if len(content.Data) > 0 && row.Hash == content.Hash() {
					defer originalStore.Delete(a.ctx, row.ID)
				}
			}
		})
	}
}

func TestWindowsEditorUsesConfiguredDefaultWidth(t *testing.T) {
	a := testApp
	oldWidth := a.settings.DefaultAnnotationWidth
	defer mygo.RunOnMain(func() {
		if a.editor != nil {
			a.editor.win.Close()
		}
		a.settings.DefaultAnnotationWidth = oldWidth
	})
	for _, width := range []int{history.DefaultSettings().DefaultAnnotationWidth, 3, 16} {
		var e *Editor
		mygo.RunOnMain(func() {
			a.settings.DefaultAnnotationWidth = width
			im := image.NewRGBA(image.Rect(0, 0, 320, 180))
			a.openEditor(im, im.Bounds(), nil)
			e = a.editor
		})
		waitWindows(t, e.win.IsVisible)
		mygo.RunOnMain(func() {
			if e.width != fmt.Sprint(width) || e.newMark(image.Pt(10, 10)).Width != width {
				t.Errorf("new editor didn't use configured width %d: %s", width, e.width)
			}
			e.width = "5" // Temporary editor changes must not replace the saved default.
			if a.settings.DefaultAnnotationWidth != width {
				t.Error("editing a screenshot changed the configured default")
			}
			e.win.Close()
		})
		waitWindows(t, func() bool { return a.editor == nil })
	}
}

func (s *exportTestClipboard) Write(ctx context.Context, c history.Content) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	return s.memoryClipboard.Write(ctx, c)
}

func (s *exportTestStore) Add(ctx context.Context, c history.Content) (history.Entry, error) {
	if s.addErr != nil {
		return history.Entry{}, s.addErr
	}
	return s.HistoryStore.Add(ctx, c)
}
