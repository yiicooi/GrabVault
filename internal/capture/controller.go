// Package capture owns screenshot acquisition, selection, annotation and export.
// It reports results through callbacks and never imports the application shell.
package capture

import (
	"context"
	"image"

	"github.com/egoist/mygo"

	"grabvault/internal/annotate"
	"grabvault/internal/history"
	"grabvault/internal/ocr"
	"grabvault/internal/platform"
)

// HistoryRecorder is the capture module's only persistence operation.
type HistoryRecorder interface {
	Add(context.Context, history.Content) (history.Entry, error)
}
type ClipboardWriter interface {
	Write(context.Context, history.Content) error
}

// Config connects capture to persistence and the desktop event loop. Callbacks
// which change feature state run on the UI thread; Task owns worker lifetimes.
type Config struct {
	Context           context.Context
	Store             HistoryRecorder
	Clipboard         ClipboardWriter
	Screens           platform.ScreenCapturer
	OCR               ocr.Recognizer
	Settings          func() history.Settings
	Paused            func() bool
	Quitting          func() bool
	Windows           func() []*mygo.Window // Main history window first, then auxiliary windows.
	Task              func(func())
	Update            func(func())
	Report            func(error)
	Notice            func(string, bool)
	HistoryChanged    func(int64) // A positive ID identifies the copied history entry.
	CapacityAvailable func()
	Finished          func()
}

type Controller struct {
	config       Config
	capturing    bool
	captureEpoch uint64
	selection    *selection
	editor       *Editor
}

func New(config Config) *Controller {
	if config.Context == nil {
		config.Context = context.Background()
	}
	if config.Settings == nil {
		config.Settings = history.DefaultSettings
	}
	if config.Paused == nil {
		config.Paused = func() bool { return false }
	}
	if config.Quitting == nil {
		config.Quitting = func() bool { return false }
	}
	if config.Windows == nil {
		config.Windows = func() []*mygo.Window { return nil }
	}
	if config.Screens == nil {
		config.Screens = platform.Desktop{}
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
	if config.Report == nil {
		config.Report = func(error) {}
	}
	if config.Notice == nil {
		config.Notice = func(string, bool) {}
	}
	if config.HistoryChanged == nil {
		config.HistoryChanged = func(int64) {}
	}
	if config.CapacityAvailable == nil {
		config.CapacityAvailable = func() {}
	}
	if config.Finished == nil {
		config.Finished = func() {}
	}
	return &Controller{config: config}
}

// Active includes standalone editors which still need their original windows.
func (c *Controller) Active() bool    { return c.capturing || c.editor != nil }
func (c *Controller) Capturing() bool { return c.capturing }
func (c *Controller) Cancel() {
	if c.selection != nil {
		c.selection.cancel()
	} else if c.editor != nil {
		c.editor.close()
	}
}
func (c *Controller) DisplaysChanged() {
	c.captureEpoch++
	if c.selection != nil {
		c.selection.cancel()
	}
}
func (c *Controller) Lock() {
	if c.editor != nil && c.editor.ocr != nil {
		c.editor.ocr.back()
	}
	if c.editor != nil && c.editor.win != nil {
		c.editor.win.Hide()
	}
	if c.selection != nil {
		c.selection.cancel()
	}
}

// OpenEditor opens an image in a standalone annotation window.
func (c *Controller) OpenEditor(im image.Image, area image.Rectangle, restore []*mygo.Window) *Editor {
	c.openEditor(im, area, restore)
	return c.editor
}
func (c *Controller) CurrentEditor() *Editor { return c.editor }
func (e *Editor) Window() *mygo.Window       { return e.win }
func (e *Editor) Closed() bool               { return e.closed }
func (e *Editor) Busy() bool                 { return e.busy || e.rendering }
func (e *Editor) Export(save bool)           { e.export(save) }
func (e *Editor) Close()                     { e.close() }

// AddMark records a programmatic annotation and refreshes the preview.
func (e *Editor) AddMark(mark annotate.Mark) {
	if !e.closed && !e.busy {
		e.doc.Add(mark)
		e.render()
	}
}
