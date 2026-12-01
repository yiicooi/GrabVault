//go:build windows && integration

package capture

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

func TestWindowsUnifiedCaptureKeepsOverlayAfterCopy(t *testing.T) {
	a := testApp
	originalClose, originalPaused := a.settings.CloseEditorAfterCopy, a.paused.Swap(true)
	mygo.RunOnMain(func() { a.settings.CloseEditorAfterCopy = false })
	defer mygo.RunOnMain(func() {
		if a.selection != nil {
			a.selection.cancel()
		}
		a.settings.CloseEditorAfterCopy = originalClose
		a.paused.Store(originalPaused)
	})
	for _, full := range []bool{false, true} {
		mygo.RunOnMain(func() { a.capture(full, nil) })
		waitWindows(t, func() bool { return a.selection != nil && a.selection.windows[0].IsVisible() })
		var e *Editor
		var overlay *mygo.Window
		var area image.Rectangle
		mygo.RunOnMain(func() {
			s := a.selection
			if !full {
				s.beginDrag(0, image.Pt(80, 100), 8, 1)
				s.endDrag(image.Pt(480, 340), false)
			}
			e = s.ensureEditor(0)
			overlay = s.windows[0]
			area = s.area()
			if e == nil || e.win != overlay || e.owner != s || a.editor != e {
				t.Error("capture and annotation don't share the same overlay")
			}
			e.tool = "text"
			e.beginText(area.Min.Add(image.Pt(20, 20)))
			e.text = "原位标注"
			e.export(false)
		})
		waitWindows(t, func() bool { return !e.busy && !e.rendering })
		content, err := a.source.Read(a.ctx)
		if err != nil {
			t.Fatal(err)
		}
		copied, err := png.Decode(bytes.NewReader(content.Data))
		if err != nil {
			t.Fatal(err)
		}
		mygo.RunOnMain(func() {
			if a.selection == nil || !a.capturing || e.closed || a.editor != e || e.win != overlay || !overlay.IsVisible() || a.selection.area() != area {
				t.Error("keep-open setting didn't retain the same selected overlay")
			}
			if e.textEdit != nil || len(e.doc.Marks) != 1 || e.doc.Marks[0].Text != "原位标注" {
				t.Error("copy lost the pending inline text")
			}
			actual := image.NewRGBA(copied.Bounds())
			draw.Draw(actual, actual.Bounds(), copied, copied.Bounds().Min, draw.Src)
			expected := renderRegion(e.doc.Base, e.doc.Marks, area)
			if !bytes.Equal(actual.Pix, expected.Pix) || actual.Bounds() != expected.Bounds() {
				t.Error("overlay PNG includes the wrong crop / UI padding")
			}
			e.close()
			if !e.closed || e.doc != nil || e.bitmap != nil || a.selection != nil || a.editor != nil || a.capturing {
				t.Error("closing overlay didn't release the document and capture state")
			}
		})
	}
}

func TestWindowsUnifiedSaveCancelRestoresOverlay(t *testing.T) {
	a := testApp
	defer mygo.RunOnMain(func() {
		if a.selection != nil {
			a.selection.cancel()
		}
	})
	mygo.RunOnMain(func() { a.capture(true, nil) })
	waitWindows(t, func() bool { return a.selection != nil && a.editor != nil && a.editor.win.IsVisible() })
	var e *Editor
	var area image.Rectangle
	mygo.RunOnMain(func() { e = a.editor; area = a.selection.area(); e.export(true) })
	user := windows.NewLazySystemDLL("user32.dll")
	class, _ := windows.UTF16PtrFromString("#32770")
	deadline := time.Now().Add(10 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		var after uintptr
		for {
			hwnd, _, _ := user.NewProc("FindWindowExW").Call(0, after, uintptr(unsafe.Pointer(class)), 0)
			if hwnd == 0 {
				break
			}
			after = hwnd
			var pid uint32
			user.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
			visible, _, _ := user.NewProc("IsWindowVisible").Call(hwnd)
			if pid == windows.GetCurrentProcessId() && visible != 0 {
				user.NewProc("PostMessageW").Call(hwnd, 0x0010, 0, 0) // cancel our save dialog
				found = true
				break
			}
		}
		if found {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !found {
		t.Fatal("native save dialog didn't open")
	}
	waitWindows(t, func() bool { return !e.busy && e.win.IsVisible() })
	mygo.RunOnMain(func() {
		if e.closed || a.selection == nil || a.editor != e || e.owner != a.selection || a.selection.area() != area || e.message != "已取消保存" {
			t.Error("canceling Save didn't restore the same screenshot and tools")
		}
	})
}
