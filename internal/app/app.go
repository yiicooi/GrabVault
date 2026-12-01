package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"grabvault/internal/capture"
	"grabvault/internal/clipboard"
	"grabvault/internal/history"
	"grabvault/internal/historyui"
	"grabvault/internal/platform"
	"grabvault/internal/settings"
)

type App struct {
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup
	runTask       func(func())
	store         history.HistoryStore
	source        clipboard.ClipboardSource
	screens       platform.ScreenCapturer
	win, dispatch *mygo.Window
	tray          *mygo.Tray
	settings      history.Settings
	dir           string
	monitor       *clipboard.Monitor
	historyView   *historyui.Controller
	capturer      *capture.Controller
	preferences   *settings.Controller
	lastWarning   time.Time
	quitting      bool
	idleEpoch     uint64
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
	mygo.App.SetVersion("0.3.12")
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx, cancel: cancel, source: clipboard.Native{}, screens: platform.Desktop{}, settings: history.DefaultSettings()}
	a.initFeatures()
	mygo.App.OnSecondInstance(func([]string, string) {
		if a.win != nil {
			a.show()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		cancel()
		if a.monitor != nil {
			a.monitor.Close()
		}
	})
	mygo.App.WhenReady(func() {
		a.createHistoryWindow()
		a.historyView.SetStatus("正在打开本地历史…")
		a.show()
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
					a.historyView.SetStatus("无法打开本地历史：" + err.Error())
					return
				}
				a.dir, a.store, a.settings = dir, store, settings
				a.initFeatures()
				a.historyView.SetStatus("本地记录已开启")
				a.setupDesktop()
				a.historyView.Reload()
			})
		})
	})
	err := mygo.App.Run()
	cancel()
	a.wg.Wait()
	if a.store != nil {
		err = errors.Join(err, a.store.Close())
	}
	return err
}
