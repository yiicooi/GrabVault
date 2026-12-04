package app

import (
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"grabvault/internal/branding"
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
	data := trayNotifyData{Wnd: owner, ID: nativeTrayNumber(), Flags: 0x04} // NIF_TIP
	data.Size = uint32(unsafe.Sizeof(data))
	copy(data.Tip[:], windows.StringToUTF16(trayToolTip))
	// Refresh the existing tooltip with NIM_MODIFY. Use an actual supported
	// update rather than relying on Explorer accepting an empty flag mask.
	ok, _, _ := shellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&data)))
	if ok == 0 {
		return false, fmt.Errorf("Shell_NotifyIconW(NIM_MODIFY) 返回 FALSE: hwnd=0x%x id=%d size=%d", owner, data.ID, data.Size)
	}
	return true, nil
}

// Use the legacy callback protocol expected by MyGo with MESSAGE/ICON/TIP
// flags. Preserve the owner and ID so its menu and click handlers keep working.
func (a *App) registerNativeTray() error {
	owner, err := nativeTrayOwner()
	if err != nil {
		return err
	}
	if a.trayIcon == 0 {
		png := branding.Icon(32)
		icon, _, callErr := trayUser.NewProc("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&png[0])), uintptr(len(png)), 1, 0x00030000, 32, 32, 0)
		if icon == 0 {
			return fmt.Errorf("创建托盘图标失败：%v", callErr)
		}
		a.trayIcon = icon
	}
	data := trayNotifyData{Wnd: owner, ID: nativeTrayNumber(), Flags: 0x01 | 0x02 | 0x04, CallbackMessage: 0x8003, Icon: a.trayIcon}
	data.Size = uint32(unsafe.Sizeof(data))
	copy(data.Tip[:], windows.StringToUTF16(trayToolTip))
	// Do not delete a potentially valid icon because a probe failed.
	if ok, _, _ := shellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&data))); ok != 0 {
		log.Printf("desktop: native tray update succeeded: hwnd=0x%x id=%d", owner, data.ID)
		return nil
	}
	if ok, _, _ := shellNotifyIcon.Call(0, uintptr(unsafe.Pointer(&data))); ok == 0 {
		return fmt.Errorf("Shell_NotifyIconW(NIM_ADD) 返回 FALSE: hwnd=0x%x id=%d size=%d", owner, data.ID, data.Size)
	}
	log.Printf("desktop: native tray registration succeeded: hwnd=0x%x id=%d", owner, data.ID)
	return nil
}

func (a *App) releaseNativeTrayIcon() {
	if a.trayIcon != 0 {
		trayUser.NewProc("DestroyIcon").Call(a.trayIcon)
		a.trayIcon = 0
	}
}

func (a *App) checkTray() {
	if a.quitting || a.tray == nil {
		return
	}
	ready, err := probeTrayRegistration()
	if ready {
		a.trayReady = true
		return
	}
	log.Printf("desktop: tray probe failed; retrying registration: %v", err)
	err = repairTrayRegistration(a)
	a.trayReady = err == nil
	if err != nil {
		log.Printf("desktop: native tray registration failed: %v", err)
	}
	if !a.hasTray() {
		a.keepHistoryAccessible()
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
