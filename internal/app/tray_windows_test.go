//go:build windows && integration

package app

import (
	"fmt"
	"hash/fnv"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

// Test probes only: production registration and TaskbarCreated recovery are
// owned exclusively by MyGo, without private window/ID/message assumptions.
var trayTestUser = windows.NewLazySystemDLL("user32.dll")
var trayTestNotify = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")

type trayTestData struct {
	Size               uint32
	Wnd                uintptr
	ID, Flags, Message uint32
	Icon               uintptr
	Tip                [128]uint16
	State, StateMask   uint32
	Info               [256]uint16
	Version            uint32
	InfoTitle          [64]uint16
	InfoFlags          uint32
	GUID               windows.GUID
	BalloonIcon        uintptr
}

func trayTestOwner() uintptr {
	class, _ := windows.UTF16PtrFromString("MyGoApp")
	var after uintptr
	for {
		h, _, _ := trayTestUser.NewProc("FindWindowExW").Call(0, after, uintptr(unsafe.Pointer(class)), 0)
		if h == 0 {
			return 0
		}
		after = h
		var pid uint32
		trayTestUser.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&pid)))
		if pid == windows.GetCurrentProcessId() {
			return h
		}
	}
}

func trayTestNumber() uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(trayID))
	return h.Sum32() | 1<<31
}

func trayTestRegistered() bool {
	d := trayTestData{Wnd: trayTestOwner(), ID: trayTestNumber(), Flags: 4}
	d.Size = uint32(unsafe.Sizeof(d))
	copy(d.Tip[:], windows.StringToUTF16(trayToolTip))
	ok, _, _ := trayTestNotify.Call(1, uintptr(unsafe.Pointer(&d)))
	return ok != 0
}

func recreateTestTaskbar() error {
	owner := trayTestOwner()
	if owner == 0 {
		return fmt.Errorf("test tray owner not found")
	}
	d := trayTestData{Wnd: owner, ID: trayTestNumber()}
	d.Size = uint32(unsafe.Sizeof(d))
	if ok, _, _ := trayTestNotify.Call(2, uintptr(unsafe.Pointer(&d))); ok == 0 {
		return fmt.Errorf("could not remove the test icon")
	}
	if trayTestRegistered() {
		return fmt.Errorf("removed icon still registered")
	}
	name, _ := windows.UTF16PtrFromString("TaskbarCreated")
	message, _, err := trayTestUser.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(name)))
	if message == 0 {
		return fmt.Errorf("register TaskbarCreated: %v", err)
	}
	// Address this process only; no Explorer restart or global broadcast.
	trayTestUser.NewProc("SendMessageW").Call(owner, message, 0, 0)
	if !trayTestRegistered() {
		return fmt.Errorf("TaskbarCreated did not restore the test icon")
	}
	return nil
}

func TestWindowsTrayActivationRestoresHiddenAndMinimizedHistory(t *testing.T) {
	a := testApp
	var owner uintptr
	mygo.RunOnMain(func() { owner = trayTestOwner() })
	if owner == 0 {
		t.Fatal("test tray owner not found")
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
		for _, event := range []uintptr{0x0202, 0x0203, 0x0202} {
			if ok, _, err := trayTestUser.NewProc("PostMessageW").Call(owner, 0x8003, uintptr(trayTestNumber()), event); ok == 0 {
				t.Fatal(err)
			}
		}
		waitWindows(t, func() bool { return a.win.IsVisible() && !a.win.IsMinimized() })
	}
}

func TestWindowsTaskbarCreatedRestoresTrayWithoutPolling(t *testing.T) {
	var err error
	mygo.RunOnMain(func() { err = recreateTestTaskbar() })
	if err != nil {
		t.Fatal(err)
	}
}

func TestWindowsTaskbarCreatedDoesNotStealSettingsFocus(t *testing.T) {
	a := testApp
	mygo.RunOnMain(func() { a.show(); a.preferences.Open() })
	defer mygo.RunOnMain(func() {
		a.show()
		if a.preferences.Visible() {
			a.preferences.Window().Close()
		}
	})
	waitWindows(t, func() bool { return a.preferences.Window().IsFocused() })
	for range 3 {
		var err error
		mygo.RunOnMain(func() { err = recreateTestTaskbar() })
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
		mygo.RunOnMain(func() {
			if !a.preferences.Window().IsFocused() {
				t.Error("TaskbarCreated stole settings focus")
			}
		})
	}
}

func TestWindowsTrayExistsBeforeStorageIsAvailable(t *testing.T) {
	a := testApp
	mygo.RunOnMain(func() {
		store := a.store
		defer func() { a.store = store; a.buildTray() }()
		a.store = nil
		a.releaseDesktopTray()
		a.buildTray()
		if a.tray == nil {
			t.Error("storage failure prevented tray creation")
			return
		}
		for _, item := range a.buildTrayMenu().Items() {
			switch item.Label {
			case "", "打开剪贴板历史", "退出 GrabVault":
			default:
				if !item.Disabled {
					t.Errorf("storage action %q enabled before initialization", item.Label)
				}
			}
		}
		// Flush the deferred first add, then query registration directly.
		a.tray.Bounds()
		if !trayTestRegistered() {
			t.Error("early tray was not registered")
		}
	})
}
