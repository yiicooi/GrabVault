package app

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"grabvault/internal/branding"
	"grabvault/internal/capture"
	"grabvault/internal/clipboard"
	"grabvault/internal/history"
	"grabvault/internal/historyui"
	"grabvault/internal/platform"
	"grabvault/internal/settings"
	"grabvault/internal/shortcut"
)

type App struct {
	ctx               context.Context
	cancel            context.CancelFunc
	wg                sync.WaitGroup
	runTask           func(func())
	store             history.HistoryStore
	source            clipboard.ClipboardSource
	screens           platform.ScreenCapturer
	win, dispatch     *mygo.Window
	tray              *mygo.Tray
	settings          history.Settings
	dir               string
	monitor           *clipboard.Monitor
	historyView       *historyui.Controller
	capturer          *capture.Controller
	preferences       *settings.Controller
	lastWarning       time.Time
	quitting          bool
	idleEpoch         uint64
	mouseShortcuts    shortcut.Mouse
	shortcutRecording bool
}

func DataDirectory() (string, error) {
	if runtime.GOOS == "windows" {
		if root := os.Getenv("LOCALAPPDATA"); root != "" {
			return filepath.Join(root, "GrabVault"), nil
		}
		return "", errors.New("LOCALAPPDATA 未设置")
	}
	root, err := os.UserConfigDir()
	return filepath.Join(root, "GrabVault"), err
}

func Run() error {
	mygo.App.SetName("GrabVault")
	mygo.App.SetLanguages("zh-Hans", "en")
	mygo.App.SetVersion(branding.Version)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	closeDiagnostics := startDiagnostics()
	defer closeDiagnostics()
	exe, _ := os.Executable()
	resources, resourcesErr := mygo.App.Path(mygo.PathResources)
	log.Printf("startup: version=%s pid=%d exe=%q resources=%q resources_error=%v", mygo.App.Version(), os.Getpid(), exe, resources, resourcesErr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx, cancel: cancel, source: clipboard.Native{}, screens: platform.Desktop{}, settings: history.DefaultSettings()}
	a.initFeatures()
	mygo.App.OnLocaleChanged(a.refreshLanguage)
	a.registerActivationHandlers()
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		cancel()
		a.releaseDesktopTray()
		a.mouseShortcuts.Close()
		if a.monitor != nil {
			a.monitor.Close()
		}
	})
	mygo.App.WhenReady(func() {
		a.createHistoryWindow()
		a.historyView.SetStatus("正在打开本地历史…")
		a.show()
		// The tray must exist even if opening history fails. Actions that
		// require storage stay disabled until setupDesktop refreshes the menu.
		a.buildTray()
		a.task(func() {
			dir, err := DataDirectory()
			var store *history.Store
			var settings history.Settings
			if err == nil {
				store, err = history.Open(ctx, dir)
			}
			if err == nil {
				settings, err = store.Settings(ctx)
			}
			a.dispatch.Update(func() {
				if a.ctx.Err() != nil {
					if store != nil {
						_ = store.Close()
					}
					return
				}
				if err != nil {
					if store != nil {
						_ = store.Close()
					}
					log.Printf("startup: opening local history failed: %v", err)
					a.historyView.SetStatus("无法打开本地历史：" + err.Error())
					return
				}
				a.dir, a.store, a.settings = dir, store, settings
				a.configureAppearance(settings)
				a.initFeatures()
				a.historyView.SetStatus("本地记录已开启")
				a.setupDesktop()
				log.Printf("startup: desktop initialized, tray_created=%t", a.tray != nil)
				a.historyView.Reload()
			})
		})
	})
	err := mygo.App.Run()
	log.Printf("shutdown: event loop ended: %v", err)
	cancel()
	a.wg.Wait()
	if a.store != nil {
		err = errors.Join(err, a.store.Close())
	}
	return err
}

func (a *App) registerActivationHandlers() {
	// Clicking the macOS Dock icon reopens the running app; it does not
	// start a second process, and hidden/released windows need explicit show.
	// A visible settings window must not prevent reopening history either.
	mygo.App.OnActivate(func(bool) {
		log.Print("desktop: application reopen requested")
		a.show()
	})
	mygo.App.OnSecondInstance(func([]string, string) {
		log.Print("startup: second launch forwarded to the running instance")
		a.show()
	})
}
