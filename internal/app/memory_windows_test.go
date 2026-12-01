//go:build windows && integration

package app

import (
	"image"
	"image/color"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"grabvault/internal/annotate"
	"grabvault/internal/platform"
)

// Opt-in diagnostics: synthetic images only; no clipboard/screen reads or
// persistent data changes. Values are process-wide and include native heaps.
func TestWindowsMemoryProfile(t *testing.T) {
	if os.Getenv("GRABVAULT_MEMORY_PROFILE") == "" {
		t.Skip("set GRABVAULT_MEMORY_PROFILE=1")
	}
	a := testApp
	mygo.RunOnMain(func() { a.show() })
	time.Sleep(200 * time.Millisecond)
	memorySample(t, "startup-visible")
	mygo.RunOnMain(func() { a.win.Hide() })
	memorySample(t, "startup-hidden")
	waitWindows(t, func() bool { return a.win.IsDestroyed() })
	time.Sleep(200 * time.Millisecond)
	memorySample(t, "startup-tray-idle")
	for i := 0; i < 3; i++ {
		mygo.RunOnMain(func() {
			im := image.NewRGBA(image.Rect(0, 0, 3840, 2160))
			for p := 0; p < len(im.Pix); p += 4 {
				im.Pix[p], im.Pix[p+1], im.Pix[p+2], im.Pix[p+3] = 80, 140, 210, 255
			}
			a.capturer.OpenEditor(im, im.Bounds(), nil)
		})
		waitWindows(t, func() bool {
			return a.capturer.CurrentEditor() != nil && a.capturer.CurrentEditor().Window().IsVisible()
		})
		mygo.RunOnMain(func() { _ = platform.SettleCapture(a.ctx, nil) })
		runtime.GC()
		memorySample(t, "4k-editor-open")
		mygo.RunOnMain(func() {
			a.capturer.CurrentEditor().AddMark(annotate.Mark{Tool: annotate.Arrow, From: image.Pt(100, 100), To: image.Pt(2000, 1000), Width: 5, Color: color.NRGBA{R: 255, A: 255}})
		})
		waitWindows(t, func() bool { return a.capturer.CurrentEditor() != nil && !a.capturer.CurrentEditor().Busy() })
		memorySample(t, "4k-editor-rendered")
		mygo.RunOnMain(func() { a.capturer.CurrentEditor().Window().Close() })
		waitWindows(t, func() bool { return a.capturer.CurrentEditor() == nil })
		runtime.GC()
		memorySample(t, "editor-closed-gc")
	}
	debug.FreeOSMemory()
	memorySample(t, "closed-returned-to-os")
	time.Sleep(idleReleaseDelay + 200*time.Millisecond)
	memorySample(t, "closed-tray-idle")
	mygo.RunOnMain(func() { a.show() })
	waitWindows(t, func() bool { return a.win.IsVisible() && !a.win.IsDestroyed() })
	memorySample(t, "history-restored")
}

func memorySample(t *testing.T, label string) {
	t.Helper()
	var counters struct {
		Size, PageFaults                                                                                      uint32
		PeakWorkingSet, WorkingSet, PeakPaged, Paged, PeakNonPaged, NonPaged, Pagefile, PeakPagefile, Private uintptr
	}
	counters.Size = uint32(unsafe.Sizeof(counters))
	if ok, _, err := windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo").Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size)); ok == 0 {
		t.Fatal(err)
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	t.Logf("%s: working-set=%.1f MiB private-commit=%.1f MiB Go-live=%.1f MiB Go-reserved=%.1f MiB", label, float64(counters.WorkingSet)/(1<<20), float64(counters.Private)/(1<<20), float64(stats.HeapAlloc)/(1<<20), float64(stats.Sys)/(1<<20))
}
