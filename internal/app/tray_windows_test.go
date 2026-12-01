//go:build windows && integration

package app

import (
	"testing"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

func TestWindowsTrayActivationRestoresHiddenAndMinimizedHistory(t *testing.T) {
	a := testApp
	user := windows.NewLazySystemDLL("user32.dll")
	class, _ := windows.UTF16PtrFromString("MyGoApp")
	var owner uintptr
	mygo.RunOnMain(func() {
		var after uintptr
		for {
			h, _, _ := user.NewProc("FindWindowExW").Call(0, after, uintptr(unsafe.Pointer(class)), 0)
			if h == 0 {
				break
			}
			after = h
			var pid uint32
			user.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&pid)))
			if pid == windows.GetCurrentProcessId() {
				owner = h
				break
			}
		}
	})
	if owner == 0 {
		t.Fatal("couldn't find the test process's tray owner")
	}
	for _, state := range []string{"hidden", "minimized", "released"} {
		mygo.RunOnMain(func() {
			a.show()
			if state == "minimized" {
				a.win.Minimize()
			} else {
				a.win.Hide()
			}
		})
		if state == "released" {
			waitWindows(t, func() bool { return a.win.IsDestroyed() })
		}
		// MyGo v0.10.0's first tray has ID 1. Reproduce the actual Windows
		// callback messages rather than calling App.show directly.
		for _, event := range []uintptr{0x0202, 0x0203, 0x0202} {
			if ok, _, err := user.NewProc("PostMessageW").Call(owner, 0x8003, 1, event); ok == 0 {
				t.Fatal(err)
			}
		}
		waitWindows(t, func() bool { return a.win.IsVisible() && !a.win.IsMinimized() })
	}
}
