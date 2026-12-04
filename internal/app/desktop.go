package app

import (
	"fmt"
	"log"

	"github.com/egoist/mygo"

	"grabvault/internal/branding"
	"grabvault/internal/clipboard"
	"grabvault/internal/history"
)

const trayID = "dev.grabvault.desktop.tray"
const trayToolTip = "GrabVault · 本地剪贴板与截图"

var probeTrayRegistration = nativeTrayRegistered
var repairTrayRegistration = func(a *App) error { return a.registerNativeTray() }

func (a *App) hasTray() bool { return a.tray != nil && a.trayReady }

func (a *App) setupDesktop() {
	mygo.App.SetMenu(nil)
	a.buildTray()
	a.watchTray()
	if err := a.registerShortcuts(a.settings); err != nil {
		a.notice("快捷键不可用，请在设置中修改："+err.Error(), true)
	}
	a.monitor = clipboard.NewMonitor(a.ctx, a.source, a.store, a.clipboardChanged)
	a.monitor.Watch()
	a.task(a.monitor.Run)
	mygo.Screen.OnDisplaysChanged(func() {
		a.capturer.DisplaysChanged()
		a.buildTray()
	})
	mygo.Power.OnLockScreen(func() {
		a.win.Hide()
		a.capturer.Lock()
	})
}

func (a *App) registerShortcuts(s history.Settings) error {
	mygo.GlobalShortcut.UnregisterAll()
	if err := mygo.GlobalShortcut.Register(s.HistoryShortcut, a.show); err != nil {
		return fmt.Errorf("历史 %s：%w", s.HistoryShortcut, err)
	}
	if err := mygo.GlobalShortcut.Register(s.CaptureShortcut, func() { a.capturer.Start(false, nil) }); err != nil {
		mygo.GlobalShortcut.UnregisterAll()
		return fmt.Errorf("截图 %s：%w", s.CaptureShortcut, err)
	}
	return nil
}

func (a *App) buildTray() {
	pause := "暂停记录"
	if a.paused() {
		pause = "恢复记录"
	}
	items := []*mygo.MenuItem{
		{Label: "打开剪贴板历史", Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
		{Label: "区域截图", Click: func(*mygo.MenuItem, *mygo.Window) { a.capturer.Start(false, nil) }},
		{Label: "全屏截图（鼠标所在屏幕）", Click: func(*mygo.MenuItem, *mygo.Window) { a.capturer.Start(true, nil) }},
	}
	if displays, err := a.screens.Displays(); err == nil {
		var sub []*mygo.MenuItem
		for i, d := range displays {
			screen := d
			sub = append(sub, &mygo.MenuItem{Label: fmt.Sprintf("显示器 %d · %d × %d", i+1, d.Bounds.Dx(), d.Bounds.Dy()), Click: func(*mygo.MenuItem, *mygo.Window) { a.capturer.Start(true, &screen) }})
		}
		items = append(items, &mygo.MenuItem{Label: "选择显示器截全屏", Submenu: sub})
	}
	items = append(items, mygo.Separator(), &mygo.MenuItem{Label: pause, Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePause() }}, &mygo.MenuItem{Label: "设置", Click: func(*mygo.MenuItem, *mygo.Window) { a.preferences.Open() }}, mygo.Separator(), &mygo.MenuItem{Label: "退出 GrabVault", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }})
	menu := mygo.NewMenu(items)
	if a.tray != nil {
		a.tray.SetMenu(menu)
		return
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: trayID, Icon: branding.Icon(32), ToolTip: trayToolTip, Menu: menu})
	if err != nil {
		log.Printf("desktop: creating tray failed: %v", err)
		a.notice("托盘不可用："+err.Error(), true)
	} else {
		a.tray = tray
		// Windows sends left-button releases even when the tray has a
		// right-click menu. Both a click and a double-click open history.
		tray.OnClick(a.show)
		// MyGo defers NIM_ADD. Bounds flushes that add before the native
		// registration check; an overflow icon need not have visible bounds.
		tray.Bounds()
		a.trayReady, err = probeTrayRegistration()
		if !a.trayReady {
			err = repairTrayRegistration(a)
			a.trayReady = err == nil
		}
		log.Printf("desktop: tray registration ready=%t error=%v", a.trayReady, err)
	}
}

func (a *App) togglePause() {
	a.monitor.SetPaused(!a.monitor.Paused())
	a.buildTray()
	if a.paused() {
		a.notice("已暂停记录；恢复后仅记录新的复制", false)
	} else {
		a.notice("本地记录已恢复", false)
	}
}

func (a *App) paused() bool { return a.monitor != nil && a.monitor.Paused() }

func (a *App) releaseDesktopTray() {
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	a.trayReady = false
	a.releaseNativeTrayIcon()
}
