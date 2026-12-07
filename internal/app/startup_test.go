package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

func TestStartupHistoryStaysConnectedWhenStorageBecomesReady(t *testing.T) {
	ctx := context.Background()
	store, err := history.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	pinned, err := store.Add(ctx, history.Content{Kind: history.Text, Data: []byte("置顶的旧记录")})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Pin(ctx, pinned.ID, true); err != nil {
		t.Fatal(err)
	}
	entry, err := store.Add(ctx, history.Content{Kind: history.Text, Data: []byte("数据库就绪后立即显示历史")})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{ctx: ctx, source: &testutil.MemoryClipboard{}, settings: history.DefaultSettings(), runTask: func(fn func()) { fn() }}
	a.initFeatures()
	a.historyView.SetStatus("正在打开本地历史…")
	a.historyView.PrepareLatest()
	mounted := a.historyView
	tt := ui.NewTester(func() { a.historyView.View() }, 1000, 680)
	if !tt.HasText("正在打开本地历史…") {
		t.Fatal("startup status missing")
	}
	a.store = store
	a.initFeatures()
	a.historyView.SetStatus("本地记录已开启")
	a.historyView.Reload()
	tt.Frame()
	if a.historyView != mounted {
		t.Error("storage initialization replaced the mounted history controller")
	}
	if tt.HasText("正在打开本地历史…") || !tt.HasText("本地记录已开启") || !tt.HasText(entry.Name) {
		t.Fatalf("mounted window did not leave startup state: %v", tt.Texts())
	}
	if selected, ok := a.historyView.SelectedEntry(); !ok || selected.ID != entry.ID {
		t.Fatal("startup lost the request to select the latest record")
	}
	// Hidden history releases its UI, then remounts the same controller.
	for cycle := 0; cycle < 3; cycle++ {
		a.historyView.Release()
		a.historyView.PrepareLatest()
		tt = ui.NewTester(func() { a.historyView.View() }, 1000, 680)
		a.historyView.Reload()
		tt.Frame()
		selected, ok := a.historyView.SelectedEntry()
		if !ok || selected.ID != entry.ID || a.historyView.Loading() || !tt.HasText(entry.Name) || tt.HasText("正在打开本地历史…") {
			t.Fatalf("reopen %d did not restore loaded history", cycle)
		}
	}
}
