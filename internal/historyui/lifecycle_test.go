package historyui

import (
	"testing"

	"grabvault/internal/history"
)

func TestReleaseCancelsPendingPageAndPreview(t *testing.T) {
	c, _ := pagingTestApp(250)
	var jobs []func()
	c.config.Task = func(fn func()) { jobs = append(jobs, fn) }
	c.Reload()
	c.loadPreview(history.Entry{ID: 1})
	c.Release()
	for _, job := range jobs {
		job()
	}
	if c.loading || len(c.items) != 0 || c.previewID != 0 || c.previewText != "" || c.previewImage != nil {
		t.Fatal("released view accepted stale reads or retained preview resources")
	}
	c.config.Task = func(fn func()) { fn() }
	c.PrepareLatest()
	c.Reload()
	if len(c.items) == 0 || c.loading || c.items[c.selected].ID != 250 {
		t.Fatal("released history couldn't reload")
	}
}
