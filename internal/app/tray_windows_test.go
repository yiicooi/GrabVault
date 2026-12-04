//go:build windows && integration

package app

import (
	"errors"
	"fmt"
	"testing"
	"time"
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

func TestWindowsTrayFailureDoesNotStealSettingsOrOtherWindowFocus(t *testing.T) {
	a := testApp
	var previousProbe func() (bool, error)
	var previousRepair func(*App) error
	var other *mygo.Window
	mygo.RunOnMain(func() {
		a.show()
		previousProbe = probeTrayRegistration
		previousRepair = repairTrayRegistration
		probeTrayRegistration = func() (bool, error) { return false, errors.New("simulated persistent tray failure") }
		repairTrayRegistration = func(*App) error { return errors.New("simulated persistent tray registration failure") }
		other = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault · 托盘失败焦点测试", Width: 300, Height: 200, Hidden: true})
		a.preferences.Open()
	})
	defer mygo.RunOnMain(func() {
		probeTrayRegistration = previousProbe
		repairTrayRegistration = previousRepair
		a.trayReady, _ = nativeTrayRegistered()
		a.show()
		if a.preferences.Visible() {
			a.preferences.Window().Close()
		}
		other.Destroy()
	})
	waitWindows(t, func() bool { return a.preferences.Window().IsFocused() })
	// Exercise multiple recovery attempts while settings owns focus.
	for range 3 {
		mygo.RunOnMain(a.checkTray)
		time.Sleep(150 * time.Millisecond)
		mygo.RunOnMain(func() {
			if !a.preferences.Window().IsFocused() {
				t.Error("background tray retry stole focus from settings")
			}
		})
	}
	mygo.RunOnMain(func() {
		a.preferences.Window().Close()
		other.Show()
		other.Focus()
	})
	waitWindows(t, other.IsFocused)
	mygo.RunOnMain(func() {
		a.win.Hide()
		a.checkTray()
	})
	time.Sleep(150 * time.Millisecond)
	mygo.RunOnMain(func() {
		if !other.IsFocused() || !a.win.IsVisible() {
			t.Error("tray recovery failed to restore a taskbar entry without activation")
		}
	})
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
		return ready && a.hasTray() && a.tray == previous
	})
}
