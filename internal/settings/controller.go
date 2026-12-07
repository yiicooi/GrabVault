// Package settings owns the preferences window, draft and save workflow.
package settings

import (
	"context"
	"grabvault/internal/uikit"
	"time"

	"github.com/egoist/mygo"

	"grabvault/internal/branding"
	"grabvault/internal/history"
	"grabvault/internal/update"
)

type Store interface {
	SaveSettings(context.Context, history.Settings) error
}

type Config struct {
	Context           context.Context
	Store             Store
	Directory         string
	Current           func() history.Settings
	Task              func(func())
	Update            func(func())
	RegisterShortcuts func(history.Settings) error
	Changed           func(history.Settings)
	Notice            func(string, bool)
	CaptureActive     func() bool
	OpenCleanup       func()
	Closed            func()
	Blurred           func()
	RecordingChanged  func(bool)
	PreviewAppearance func(history.Settings)
	AppearanceSaved   func(history.Settings)
	Version           string
	UpdateMode        update.Mode
	Updates           update.Service
	InstallUpdate     func(context.Context, update.Package) error
	QuitForUpdate     func()
	Quitting          func() bool
	OpenRelease       func(string) error
}

type Controller struct {
	state                                               uikit.State
	config                                              Config
	win                                                 *mygo.Window
	draft                                               history.Settings
	limitInput, annotationWidthInput, settingsMonths    string
	startup, saving                                     bool
	appearanceSaving                                    bool
	appearanceRevision                                  uint64
	opening                                             bool
	status                                              string
	section                                             string
	recording                                           string
	recordValue                                         string
	ignoreRecordClick                                   string
	recordUntil                                         time.Time
	updateCancel                                        context.CancelFunc
	updateRevision                                      uint64
	updateChecking, updateDownloading, updateInstalling bool
	updateRelease                                       *update.Release
	updatePackage                                       update.Package
	updateProgress                                      update.Progress
	updateStatus                                        string
}

func New(config Config) *Controller {
	if config.Version == "" {
		config.Version = branding.Version
	}
	if config.OpenRelease == nil {
		config.OpenRelease = mygo.Shell.OpenExternal
	}
	if config.Quitting == nil {
		config.Quitting = func() bool { return false }
	}
	if config.QuitForUpdate == nil {
		config.QuitForUpdate = func() {}
	}
	if config.InstallUpdate == nil {
		config.InstallUpdate = update.Install
	}
	if config.Context == nil {
		config.Context = context.Background()
	}
	if config.Current == nil {
		config.Current = history.DefaultSettings
	}
	if config.Task == nil {
		config.Task = func(fn func()) {
			if config.Context.Err() == nil {
				fn()
			}
		}
	}
	if config.Update == nil {
		config.Update = func(fn func()) {
			if config.Context.Err() == nil {
				fn()
			}
		}
	}
	if config.RegisterShortcuts == nil {
		config.RegisterShortcuts = func(history.Settings) error { return nil }
	}
	if config.Changed == nil {
		config.Changed = func(history.Settings) {}
	}
	if config.CaptureActive == nil {
		config.CaptureActive = func() bool { return false }
	}
	if config.OpenCleanup == nil {
		config.OpenCleanup = func() {}
	}
	if config.Closed == nil {
		config.Closed = func() {}
	}
	if config.Blurred == nil {
		config.Blurred = func() {}
	}
	if config.RecordingChanged == nil {
		config.RecordingChanged = func(bool) {}
	}
	if config.PreviewAppearance == nil {
		config.PreviewAppearance = func(history.Settings) {}
	}
	if config.AppearanceSaved == nil {
		config.AppearanceSaved = func(history.Settings) {}
	}
	return &Controller{config: config, draft: config.Current()}
}
func (c *Controller) notice(message string, warn bool) {
	defer c.state.Refresh()
	c.status = message
	if c.config.Notice != nil {
		c.config.Notice(message, warn)
	}
}
func (c *Controller) report(err error) {
	if err != nil {
		c.notice(err.Error(), true)
	}
}
func (c *Controller) Window() *mygo.Window { return c.win }
func (c *Controller) Busy() bool           { return c.saving || c.appearanceSaving || c.updateInstalling }
func (c *Controller) Installing() bool     { return c.updateInstalling }
func (c *Controller) Visible() bool        { return c.win != nil && !c.win.IsDestroyed() && c.win.IsVisible() }

// Active also covers native focus changes during initial window creation.
func (c *Controller) Active() bool  { return c.opening || c.Visible() }
func (c *Controller) Opening() bool { return c.opening }

func (c *Controller) Release() {
	defer c.state.Reset()
	c.cancelUpdate()
	c.stopRecording(false)
	if c.win != nil && !c.win.IsDestroyed() {
		c.win.Destroy()
	}
}

// CleanupMonths transfers the visible draft's retention value to cleanup.
func (c *Controller) CleanupMonths() string {
	if c.Visible() {
		c.win.Hide()
		return c.settingsMonths
	}
	return retentionMonths(c.config.Current())
}
func (c *Controller) SetKeepMonths(months int) {
	defer c.state.Refresh()
	c.draft.KeepMonths = months
	c.settingsMonths = retentionMonths(c.draft)
}

func (c *Controller) invalidate() {
	if c.win != nil && !c.win.IsDestroyed() {
		c.win.Invalidate()
	}
}
