package app

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"grabvault/internal/branding"
	"grabvault/internal/capture"
	"grabvault/internal/history"
	"grabvault/internal/historyui"
	"grabvault/internal/ocr"
	"grabvault/internal/settings"
	"grabvault/internal/update"
)

// Feature state lives in its controller. The shell connects user actions and
// results without allowing feature packages to depend on each other.
func (a *App) initFeatures() {
	resources, _ := mygo.App.Path(mygo.PathResources)
	current := func() history.Settings { return a.settings }
	active := func() bool { return a.capturer != nil && a.capturer.Active() }
	executable, _ := os.Executable()
	updateMode := update.DetectMode(executable)
	// The window mounts before storage opens. Retained bindings must keep the
	// same controller when startup attaches the database.
	if a.historyView != nil {
		a.historyView.SetStore(a.store)
	} else {
		a.historyView = historyui.New(historyui.Config{
			Context: a.ctx, Store: a.store, Clipboard: a.source,
			Task: a.task, Update: a.update, Settings: current,
			SettingsChanged: a.applySettings,
			Paused:          a.paused, CaptureActive: active,
			Capture:      func(full bool) { a.capturer.Start(full, nil) },
			ShowSettings: func() { a.preferences.Open() },
			TogglePause:  a.togglePause, Show: a.show,
			CleanupMonths: func() string { return a.preferences.CleanupMonths() },
			RetryClipboard: func() {
				if a.monitor != nil {
					a.monitor.Notify()
				}
			}, Notice: a.notice,
		})
	}
	a.historyView.SetWindow(a.win)
	a.preferences = settings.New(settings.Config{
		Version: branding.Version, UpdateMode: updateMode, Updates: update.NewClient(updateMode),
		Quitting: func() bool { return a.quitting }, QuitForUpdate: mygo.App.Quit,
		Context: a.ctx, Store: a.store, Directory: a.dir, Current: current,
		Task: a.task, Update: a.update, RegisterShortcuts: a.registerShortcuts,
		Changed: func(next history.Settings) {
			a.applySettings(next)
			a.historyView.Reload()
			a.hideHistoryOnBlur()
			a.scheduleIdleRelease()
		},
		Notice: a.notice, CaptureActive: active,
		OpenCleanup:       func() { a.historyView.OpenCleanup() },
		Blurred:           a.hideHistoryOnBlur,
		RecordingChanged:  a.setShortcutRecording,
		PreviewAppearance: a.configureAppearance,
		AppearanceSaved: func(next history.Settings) {
			// Only appearance was persisted. Preserve other settings and drafts,
			// and do not reapply an older choice during rapid switching.
			a.settings.Theme, a.settings.Language = next.Theme, next.Language
			a.scheduleIdleRelease()
		},
		Closed: func() {
			a.hideHistoryOnBlur()
			a.scheduleIdleRelease()
		},
	})
	a.capturer = capture.New(capture.Config{
		Context: a.ctx, Store: a.store, Clipboard: a.source, Screens: a.screens,
		OCR:      ocr.New(filepath.Join(resources, "ocr")),
		Settings: current, Paused: a.paused, Quitting: func() bool { return a.quitting || a.preferences.Installing() },
		Windows: func() []*mygo.Window { return []*mygo.Window{a.win, a.preferences.Window()} },
		Task:    a.task, Update: a.update, Report: a.report, Notice: a.notice,
		HistoryChanged: func(id int64) {
			if id > 0 {
				a.historyView.Copied(id)
			} else {
				a.historyView.Reload()
			}
		},
		CapacityAvailable: func() { a.historyView.SetCapacityBlocked(false) },
		Finished:          a.scheduleIdleRelease,
	})
}

func (a *App) applySettings(next history.Settings) {
	a.settings = next
	a.configureAppearance(next)
	a.preferences.SetKeepMonths(next.KeepMonths)
	if a.historyView.Usage() < next.Limit {
		a.historyView.SetCapacityBlocked(false)
	}
}
