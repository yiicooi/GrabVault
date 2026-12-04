//go:build windows && integration

package app

import (
	"fmt"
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
		// Reproduce native callback messages rather than calling App.show directly.
		for _, event := range []uintptr{0x0202, 0x0203, 0x0202} {
			if ok, _, err := user.NewProc("PostMessageW").Call(owner, 0x8003, uintptr(nativeTrayNumber()), event); ok == 0 {
				t.Fatal(err)
			}
		}
		waitWindows(t, func() bool { return a.win.IsVisible() && !a.win.IsMinimized() })
	}
}

func TestWindowsTrayRecoversWhenShellLosesRegistration(t *testing.T) {
	a := testApp
	var previous *mygo.Tray
	var failure string
	mygo.RunOnMain(func() {
		a.show()
		ready, err := nativeTrayRegistered()
		if err != nil || !ready || !a.hasTray() {
			failure = fmt.Sprintf("initial tray is not registered: %v", err)
			return
		}
		owner, _ := nativeTrayOwner()
		data := trayNotifyData{Wnd: owner, ID: nativeTrayNumber()}
		data.Size = uint32(unsafe.Sizeof(data))
		if ok, _, _ := shellNotifyIcon.Call(2, uintptr(unsafe.Pointer(&data))); ok == 0 {
			failure = "could not remove the test icon"
			return
		}
		previous = a.tray
		if ready, _ := nativeTrayRegistered(); ready {
			failure = "probe accepted an icon no longer registered with Explorer"
		}
	})
	if failure != "" {
		t.Fatal(failure)
	}
	waitWindows(t, func() bool {
		ready, _ := nativeTrayRegistered()
		return ready && a.hasTray() && a.tray != previous
	})
}
