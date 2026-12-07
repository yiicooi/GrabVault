// Package historyui owns history browsing, previews and record actions.
package historyui

import (
	"context"
	"errors"
	"grabvault/internal/uikit"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
)

type ClipboardWriter interface {
	Write(context.Context, history.Content) error
}

type Config struct {
	Context         context.Context
	Store           history.HistoryStore
	Clipboard       ClipboardWriter
	Task            func(func())
	Update          func(func())
	Settings        func() history.Settings
	SettingsChanged func(history.Settings)
	Paused          func() bool
	CaptureActive   func() bool
	Capture         func(bool)
	ShowSettings    func()
	TogglePause     func()
	OpenPath        func(string) error
	Show            func()
	CleanupMonths   func() string
	RetryClipboard  func()
	Notice          func(string, bool)
}

type Controller struct {
	state                     uikit.State
	config                    Config
	win                       *mygo.Window
	items                     []history.Entry
	query, filter, collection string
	list                      *ui.ListElement[history.Entry, int64]
	selected                  int
	latestCopiedID            int64
	revealCopied              bool
	previewID                 int64
	previewText               string
	previewImage              *ui.Bitmap
	previewCode               *codePreview
	previewFiles              []string
	previewError              bool
	previewLoading            bool
	previewTruncated          bool
	codeWrap                  bool
	previewCancel             context.CancelFunc
	previewGate               chan struct{}
	previewVersion            uint64
	search                    ui.Element
	usage                     int64
	queryVersion              uint64
	queryCancel               context.CancelFunc
	statsVersion              uint64
	statsCancel               context.CancelFunc
	pageStart                 int
	counts                    history.CategoryCounts
	pageError                 string
	pageRetry                 int
	hasMore, loading          bool
	status                    string
	capacityBlocked           bool
	monthsInput               string
	noteOpen                  bool
	noteEntry                 history.Entry
	noteDraft                 string
	noteSaving                bool
	cleanupOpen, cleanupBusy  bool
	cleanupVersion            uint64
	cleanupPlan               *history.CleanupPreview
	cleanupMessage            string
	confirmOpen               bool
	confirmation              *confirmation
}

func New(config Config) *Controller {
	if config.Context == nil {
		config.Context = context.Background()
	}
	if config.Settings == nil {
		config.Settings = history.DefaultSettings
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
	if config.Paused == nil {
		config.Paused = func() bool { return false }
	}
	if config.CaptureActive == nil {
		config.CaptureActive = func() bool { return false }
	}
	if config.Capture == nil {
		config.Capture = func(bool) {}
	}
	if config.ShowSettings == nil {
		config.ShowSettings = func() {}
	}
	if config.TogglePause == nil {
		config.TogglePause = func() {}
	}
	if config.Show == nil {
		config.Show = func() {}
	}
	if config.OpenPath == nil {
		config.OpenPath = mygo.Shell.OpenPath
	}
	if config.SettingsChanged == nil {
		config.SettingsChanged = func(history.Settings) {}
	}
	return &Controller{config: config, selected: -1, filter: "全部", codeWrap: true}
}
func (c *Controller) settings() history.Settings { return c.config.Settings() }
func (c *Controller) task(fn func())             { c.config.Task(fn) }
func (c *Controller) update(fn func())           { c.config.Update(func() { defer c.state.Refresh(); fn() }) }
func (c *Controller) report(err error) {
	defer c.state.Refresh()
	if err == nil {
		return
	}
	if errors.Is(err, history.ErrCapacity) {
		c.capacityBlocked = true
	}
	c.notice(err.Error(), true)
}
func (c *Controller) notice(message string, warn bool) {
	defer c.state.Refresh()
	c.status = message
	if c.config.Notice != nil {
		c.config.Notice(message, warn)
	}
}
func (c *Controller) View()                      { c.view() }
func (c *Controller) SetWindow(win *mygo.Window) { defer c.state.Refresh(); c.win = win }

// SetStore attaches storage opened after the history window mounted. The
// existing bindings and input state stay alive; the caller requests a reload.
func (c *Controller) SetStore(store history.HistoryStore) {
	c.config.Store = store
	c.state.Refresh()
}

func (c *Controller) FocusSearch()             { c.search.Focus() }
func (c *Controller) PrepareLatest()           { c.prepareLatestHistory() }
func (c *Controller) Copied(id int64)          { c.copiedEntry(id) }
func (c *Controller) Refresh()                 { c.state.Refresh() }
func (c *Controller) Reload()                  { c.reload(true) }
func (c *Controller) OpenCleanup()             { c.openCleanup() }
func (c *Controller) SetStatus(message string) { defer c.state.Refresh(); c.status = message }
func (c *Controller) SetCapacityBlocked(blocked bool) {
	defer c.state.Refresh()
	c.capacityBlocked = blocked
}
func (c *Controller) Usage() int64 { return c.usage }
func (c *Controller) SelectedEntry() (history.Entry, bool) {
	if c.selected < 0 || c.selected >= len(c.items) {
		return history.Entry{}, false
	}
	return c.items[c.selected], true
}

// Release invalidates outstanding reads before dropping renderer-owned state.
func (c *Controller) Release() {
	c.state.Reset()

	if c.queryCancel != nil {
		c.queryCancel()
	}
	if c.previewCancel != nil {
		c.previewCancel()
	}
	if c.statsCancel != nil {
		c.statsCancel()
	}
	c.queryVersion++
	c.statsVersion++
	c.previewVersion++
	c.loading = false
	c.previewID, c.previewText, c.previewImage = 0, "", nil
	c.previewCode, c.previewFiles, c.previewError = nil, nil, false
	c.previewLoading, c.previewTruncated = false, false
	c.search = ui.Element{}
	c.list = nil
}

func (c *Controller) Copy(entry history.Entry) { c.copyEntry(entry) }
func (c *Controller) Loading() bool            { return c.loading }
func (c *Controller) Query() history.Query     { return c.historyQuery() }

// Filter navigates history using the same search and protection scope as the UI.
func (c *Controller) Filter(q history.Query) {
	defer c.state.Refresh()
	c.query = q.Search
	c.filter = map[history.Category]string{history.Words: "文字", history.Links: "链接", history.Pictures: "图片", history.Code: "代码", history.FilePaths: "文件"}[q.Category]
	if c.filter == "" {
		c.filter = "全部"
	}
	c.collection = ""
	switch {
	case q.Favorite:
		c.collection = "收藏"
	case q.Noted:
		c.collection = "备注"
	case q.Pinned:
		c.collection = "置顶"
	}
	c.reload(true)
}
