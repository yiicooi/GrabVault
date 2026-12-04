package app

import (
	"errors"
	"hash/fnv"
	"log"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// MyGo v0.10.0 owns the icon, menu and callbacks. Its backend ignores the
// NIM_ADD return value, so verify registration by HWND and its stable icon ID.
// Keep the owner class and ID mapping in sync when upgrading that dependency.
var trayUser = windows.NewLazySystemDLL("user32.dll")
var shellNotifyIcon = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")

type trayNotifyData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUID            windows.GUID
	BalloonIcon     uintptr
}

func nativeTrayNumber() uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(trayID))
	return h.Sum32() | 1<<31
}

func nativeTrayOwner() (uintptr, error) {
	class, _ := windows.UTF16PtrFromString("MyGoApp")
	var after uintptr
	for {
		h, _, _ := trayUser.NewProc("FindWindowExW").Call(0, after, uintptr(unsafe.Pointer(class)), 0)
		if h == 0 {
			return 0, errors.New("找不到本进程的托盘消息窗口")
		}
		after = h
		var pid uint32
		trayUser.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&pid)))
		if pid == windows.GetCurrentProcessId() {
			return h, nil
		}
	}
}

func nativeTrayRegistered() (bool, error) {
	owner, err := nativeTrayOwner()
	if err != nil {
		return false, err
	}
	data := trayNotifyData{Wnd: owner, ID: nativeTrayNumber()}
	data.Size = uint32(unsafe.Sizeof(data))
	// NIM_MODIFY with no NIF flags changes nothing. Its return value reports
	// whether Explorer knows the icon, including icons in the overflow area.
	ok, _, _ := shellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&data)))
	return ok != 0, nil
}

func (a *App) checkTray() {
	if a.quitting || a.tray == nil {
		return
	}
	ready, err := nativeTrayRegistered()
	if ready {
		a.trayReady = true
		return
	}
	log.Printf("desktop: tray missing from Explorer; recreating: %v", err)
	a.trayReady = false
	a.tray.Destroy()
	a.tray = nil
	a.buildTray()
	if !a.hasTray() {
		// Keep a taskbar entry while the notification area is unavailable.
		a.show()
	}
}

func (a *App) watchTray() {
	a.task(func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
				a.update(a.checkTray)
			}
		}
	})
}
