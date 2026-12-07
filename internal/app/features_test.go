package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

func featureTestApp(t *testing.T) *App {
	t.Helper()
	ctx := context.Background()
	store, err := history.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	a := &App{ctx: ctx, store: store, source: &testutil.MemoryClipboard{}, settings: history.DefaultSettings(), runTask: func(fn func()) { fn() }}
	a.initFeatures()
	return a
}
func TestClipboardResultRevealsHistoryThroughFeatureBoundary(t *testing.T) {
	a := featureTestApp(t)
	entry, err := a.store.Add(a.ctx, history.Content{Kind: history.Text, Data: []byte("跨模块历史刷新")})
	if err != nil {
		t.Fatal(err)
	}
	a.historyView.Filter(history.Query{Search: "旧搜索", Category: history.Pictures, Favorite: true})
	a.clipboardChanged(entry, nil)
	q := a.historyView.Query()
	selected, ok := a.historyView.SelectedEntry()
	if q.Search != "" || q.Category != "" || q.Favorite || !ok || selected.ID != entry.ID {
		t.Fatal("clipboard result didn't clear filters and select the copied record")
	}
	tt := ui.NewTester(a.historyView.View, float32(1000), float32(680))
	if !tt.HasText("跨模块历史刷新") {
		t.Fatal("copied history wasn't visible")
	}
}
func TestCapacityStateAndPreferencesStayConnected(t *testing.T) {
	a := featureTestApp(t)
	a.clipboardChanged(history.Entry{}, history.ErrCapacity)
	tt := ui.NewTester(a.historyView.View, float32(1000), float32(680))
	if _, ok := tt.Find("清理空间"); !ok {
		t.Fatal("capacity failure wasn't passed to history")
	}
	next := a.settings
	next.Limit *= 2
	next.KeepMonths = 6
	a.applySettings(next)
	tt.Frame()
	if _, ok := tt.Find("清理空间"); ok {
		t.Fatal("raising capacity didn't clear the blocked state")
	}
	if a.preferences.CleanupMonths() != "6" || a.settings != next {
		t.Fatal("settings weren't shared with cleanup")
	}
}
