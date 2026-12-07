package historyui

import (
	"context"

	s "github.com/egoist/mygo/style"

	"grabvault/internal/history"
)

const historyPageSize = 100

const historyWindowSize = 500

func (a *Controller) historyQuery() history.Query {
	q := history.Query{Search: a.query, Limit: historyPageSize + 1}
	switch a.collection {
	case "收藏":
		q.Favorite = true
	case "备注":
		q.Noted = true
	case "置顶":
		q.Pinned = true
	}
	switch a.filter {
	case "文字", "文本":
		q.Category = history.Words
	case "链接":
		q.Category = history.Links
	case "图片":
		q.Category = history.Pictures
	case "代码":
		q.Category = history.Code
	case "文件":
		q.Category = history.FilePaths
	}
	return q
}

// Copy events request an explicit selection, including while history is in
// the tray. Ordinary paging and metadata refreshes retain the user's selection.
func (a *Controller) prepareLatestHistory() {
	defer a.state.Refresh()
	a.query = ""
	a.resetHistoryFilters()
	a.revealCopied = true
}

func (a *Controller) copiedEntry(id int64) {
	defer a.state.Refresh()
	if id <= 0 {
		return
	}
	a.latestCopiedID = id
	a.prepareLatestHistory()
	// Invalidate even when hidden: a pre-hide query must not consume the
	// pending copy selection or replace a newer copied item.
	a.queryVersion++
	if a.queryCancel != nil {
		a.queryCancel()
	}
	a.loading = false
	a.reload(true)
}

func (a *Controller) reload(reset bool) {
	if reset {
		a.loadHistoryPage(0)
	} else {
		a.loadHistoryPage(1)
	}
}

// direction: reset (0), append next (1), or prepend previous (-1).
// Only one page is queried per request; only a bounded window stays in RAM.
func (a *Controller) loadHistoryPage(direction int) {
	defer a.state.Refresh()
	if a.config.Store == nil || (a.win != nil && (a.win.IsDestroyed() || !a.win.IsVisible())) {
		return
	}
	if direction != 0 && (a.loading || (direction > 0 && !a.hasMore) || (direction < 0 && a.pageStart == 0)) {
		return
	}
	a.queryVersion++
	if a.queryCancel != nil {
		a.queryCancel()
	}
	ctx, cancel := context.WithCancel(a.config.Context)
	a.queryCancel = cancel
	version := a.queryVersion
	q := a.historyQuery()
	reveal, targetID := direction == 0 && a.revealCopied, a.latestCopiedID
	if direction > 0 {
		q.Offset = a.pageStart + len(a.items)
	}
	if direction < 0 {
		q.Offset = max(0, a.pageStart-historyPageSize)
	}
	pageSize := historyPageSize
	if direction < 0 {
		pageSize = a.pageStart - q.Offset
		q.Limit = pageSize + 1
	}
	a.loading, a.pageError = true, ""
	a.pageRetry = direction
	a.task(func() {
		defer cancel()
		position := -1
		var err error
		if reveal {
			position, err = a.config.Store.Position(ctx, q, targetID)
			if err == nil && position < 0 && targetID != 0 {
				position, err = a.config.Store.Position(ctx, q, 0)
			}
			if position >= 0 {
				q.Offset = position / historyPageSize * historyPageSize
			}
		}
		var page []history.Entry
		if err == nil {
			page, err = a.config.Store.List(ctx, q)
		}
		var counts history.CategoryCounts
		var usage int64
		if err == nil && direction == 0 {
			counts, err = a.config.Store.Counts(ctx, q)
		}
		if err == nil && direction == 0 {
			usage, err = a.config.Store.Usage(ctx)
		}
		a.update(func() {
			if version != a.queryVersion {
				return
			}
			a.loading = false
			if err != nil {
				a.pageError = err.Error()
				a.report(err)
				return
			}
			var selectedID int64
			if a.selected >= 0 && a.selected < len(a.items) {
				selectedID = a.items[a.selected].ID
			}
			more := len(page) > pageSize
			if more {
				page = page[:pageSize]
			}
			switch {
			case direction == 0:
				a.items, a.pageStart, a.counts, a.usage, a.hasMore = page, q.Offset, counts, usage, more
			case direction > 0:
				joined := append(a.items, page...)
				a.hasMore = more
				if len(joined) > historyWindowSize {
					drop := len(joined) - historyWindowSize
					a.pageStart += drop
					joined = append([]history.Entry(nil), joined[drop:]...)
				}
				a.items = joined
			case direction < 0:
				joined := append(page, a.items...)
				if len(joined) > historyWindowSize {
					joined = append([]history.Entry(nil), joined[:historyWindowSize]...)
					a.hasMore = true
				}
				a.items, a.pageStart = joined, q.Offset
			}
			a.selected = -1
			if len(a.items) > 0 {
				a.selected = 0
			}
			if reveal {
				if index := position - a.pageStart; index >= 0 && index < len(a.items) {
					a.selected = index
				}
				a.revealCopied = false
			} else {
				for i, e := range a.items {
					if e.ID == selectedID {
						a.selected = i
						break
					}
				}
			}
			if direction == 0 {
				index := 0
				if reveal && a.selected >= 0 {
					index = a.selected
				}
				if a.list != nil {
					a.list.ScrollTo(index, s.Start)
				}
			}
			a.state.Refresh()
			if entry, ok := a.SelectedEntry(); ok && entry.ID != a.previewID {
				a.loadPreview(entry)
			}
			if direction == 0 && usage >= a.settings().Limit {
				a.capacityBlocked = true
			}
		})
	})
}
