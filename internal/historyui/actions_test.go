package historyui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

func actionTestApp(t *testing.T) (*Controller, history.Entry, string) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	s, err := history.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	e, err := s.Add(ctx, history.Content{Kind: history.Text, Data: []byte("操作测试内容")})
	if err != nil {
		t.Fatal(err)
	}
	a := New(Config{Context: ctx, Store: s})
	a.filter, a.collection, a.selected, a.previewID = "全部", "全部记录", 0, e.ID
	a.previewText, a.items = "操作测试内容", []history.Entry{e}
	return a, e, dir
}

func TestDeleteAlwaysRequiresConfirmation(t *testing.T) {
	for _, keyboard := range []bool{false, true} {
		a, e, _ := actionTestApp(t)
		tt := ui.NewTester(a.view, float32(1000), float32(680))
		request := func() {
			t.Helper()
			if keyboard {
				a.list.Focus()
				tt.Frame()
				tt.Key(0, ui.KeyDelete)
			} else if err := tt.Click("删除记录"); err != nil {
				t.Fatal(err)
			}
		}
		request()
		if !a.confirmOpen {
			t.Fatal("delete bypassed confirmation")
		}
		if _, err := a.config.Store.Read(a.config.Context, e.ID); err != nil {
			t.Fatal("opening the confirmation deleted the record")
		}
		tt.Key(0, ui.KeyEnter)
		if a.confirmOpen {
			t.Fatal("default Cancel didn't close confirmation")
		}
		if _, err := a.config.Store.Read(a.config.Context, e.ID); err != nil {
			t.Fatal("Enter deleted a record instead of canceling")
		}
		request()
		tt.Key(0, ui.KeyEscape)
		if _, err := a.config.Store.Read(a.config.Context, e.ID); err != nil {
			t.Fatal("Escape deleted a record")
		}
		request()
		if err := tt.Click("确认删除"); err != nil {
			t.Fatal(err)
		}
		if _, err := a.config.Store.Read(a.config.Context, e.ID); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("explicit deletion didn't remove record", err)
		}
	}
}

func TestFavoriteAndNoteActions(t *testing.T) {
	a, e, _ := actionTestApp(t)
	tt := ui.NewTester(a.view, float32(1000), float32(680))
	if err := tt.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	if !a.items[0].Favorite {
		t.Fatal("favorite action wasn't persisted")
	}
	if err := tt.Click("添加备注"); err != nil {
		t.Fatal(err)
	}
	tt.Type("项目资料，仅本地保存 😀")
	testutil.WritePreview(t, tt.Image(), "note-dialog.png")
	if err := tt.Click("保存备注"); err != nil {
		t.Fatal(err)
	}
	rows, err := a.config.Store.List(a.config.Context, history.Query{Search: "项目资料"})
	if err != nil || len(rows) != 1 || rows[0].ID != e.ID || rows[0].Note != "项目资料，仅本地保存 😀" {
		t.Fatalf("note wasn't saved/searchable: %+v %v", rows, err)
	}
	if _, ok := tt.Find("编辑备注"); !ok {
		t.Fatal("note action didn't show saved state")
	}
	if err := tt.Click("取消收藏"); err != nil {
		t.Fatal(err)
	}
	if a.items[0].Favorite {
		t.Fatal("unfavorite action failed")
	}
}

func TestBulkCleanupRequiresConfirmationAndPreservesProtection(t *testing.T) {
	a, e, dir := actionTestApp(t)
	protected, err := a.config.Store.Add(a.config.Context, history.Content{Kind: history.Text, Data: []byte("有备注的旧内容")})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.config.Store.SetNote(a.config.Context, protected.ID, "重要资料"); err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(a.config.Context, filepath.Join(dir, "history.db"), sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Execute(a.config.Context, "UPDATE entries SET used=?", time.Now().AddDate(-1, 0, 0).UnixMilli())
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	a.openCleanup()
	tt := ui.NewTester(a.view, float32(1000), float32(680))
	if a.cleanupPlan == nil || len(a.cleanupPlan.Candidates) != 1 {
		t.Fatalf("cleanup preview %+v", a.cleanupPlan)
	}
	testutil.WritePreview(t, tt.Image(), "cleanup-dialog.png")
	if err = tt.Click("一键清理"); err != nil {
		t.Fatal(err)
	}
	if !a.confirmOpen {
		t.Fatal("bulk cleanup skipped confirmation")
	}
	if _, err = a.config.Store.Read(a.config.Context, e.ID); err != nil {
		t.Fatal("cleanup ran before confirmation")
	}
	testutil.WritePreview(t, tt.Image(), "cleanup-confirmation.png")
	if err = tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.config.Store.Read(a.config.Context, e.ID); err != nil {
		t.Fatal("canceled cleanup deleted data")
	}
	if err = tt.Click("一键清理"); err != nil {
		t.Fatal(err)
	}
	if err = tt.Click("确认清理"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.config.Store.Read(a.config.Context, e.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("confirmed cleanup didn't remove eligible entry")
	}
	if _, err = a.config.Store.Read(a.config.Context, protected.ID); err != nil {
		t.Fatal("cleanup deleted annotated entry")
	}
	if !strings.Contains(a.cleanupMessage, "已清理 1 条") {
		t.Fatal("cleanup result wasn't shown", a.cleanupMessage)
	}
}

func TestCapacityNoticeOffersCleanup(t *testing.T) {
	a, _, _ := actionTestApp(t)
	a.capacityBlocked = true
	tt := ui.NewTester(a.view, float32(800), float32(500))
	if err := tt.Click("清理空间"); err != nil {
		t.Fatal(err)
	}
	if !a.cleanupOpen {
		t.Fatal("capacity notice didn't open cleanup")
	}
}
