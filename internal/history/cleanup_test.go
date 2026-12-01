package history

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

func oldEntry(t *testing.T, s *Store, label string) Entry {
	t.Helper()
	ctx := context.Background()
	e, err := s.Add(ctx, Content{Kind: Text, Data: []byte(label)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Execute(ctx, "UPDATE entries SET used=? WHERE id=?", time.Now().AddDate(-1, 0, 0).UnixMilli(), e.ID); err != nil {
		t.Fatal(err)
	}
	return e
}
func TestCleanupProtectsFavoriteNotePinAndRecentContent(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	plain := oldEntry(t, s, "可清理的旧内容")
	fav := oldEntry(t, s, "旧收藏")
	note := oldEntry(t, s, "旧备注")
	pin := oldEntry(t, s, "旧置顶")
	recent, err := s.Add(ctx, Content{Kind: Text, Data: []byte("最近内容")})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{s.Favorite(ctx, fav.ID, true), s.SetNote(ctx, note.ID, "重要的客户资料"), s.Pin(ctx, pin.ID, true)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	cutoff, _ := CleanupBefore(time.Now(), 3)
	plan, err := s.PreviewCleanup(ctx, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Candidates) != 1 || plan.Candidates[0].ID != plain.ID {
		t.Fatalf("wrong cleanup candidates: %+v", plan)
	}
	if _, err = s.Read(ctx, plain.ID); err != nil {
		t.Fatal("preview deleted content")
	}
	result, err := s.Cleanup(ctx, plan)
	if err != nil || result.Count != 1 {
		t.Fatalf("cleanup: %+v %v", result, err)
	}
	if _, err = s.Read(ctx, plain.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("eligible old entry remains")
	}
	for _, e := range []Entry{fav, note, pin, recent} {
		if _, err = s.Read(ctx, e.ID); err != nil {
			t.Fatal("protected/recent entry deleted", e.ID, err)
		}
	}
	rows, err := s.List(ctx, Query{Search: "客户"})
	if err != nil || len(rows) != 1 || rows[0].ID != note.ID {
		t.Fatal("notes weren't searchable")
	}
	for _, q := range []Query{{Favorite: true}, {Noted: true}, {Pinned: true}} {
		rows, err = s.List(ctx, q)
		if err != nil || len(rows) != 1 {
			t.Fatalf("collection filter %+v: %v %v", q, rows, err)
		}
	}
}

func TestPendingCleanupRechecksProtectionAndDoesNotExpandSnapshot(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	var entries []Entry
	for _, name := range []string{"later favorite", "later note", "later pin", "later copy", "still old"} {
		entries = append(entries, oldEntry(t, s, name))
	}
	cutoff, _ := CleanupBefore(time.Now(), 3)
	plan, err := s.PreviewCleanup(ctx, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Favorite(ctx, entries[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if err = s.SetNote(ctx, entries[1].ID, "保留"); err != nil {
		t.Fatal(err)
	}
	if err = s.Pin(ctx, entries[2].ID, true); err != nil {
		t.Fatal(err)
	}
	if err = s.Touch(ctx, entries[3].ID); err != nil {
		t.Fatal(err)
	}
	newOld := oldEntry(t, s, "added after preview")
	result, err := s.Cleanup(ctx, plan)
	if err != nil || result.Count != 1 {
		t.Fatalf("stale preview cleanup: %+v %v", result, err)
	}
	for _, e := range append(entries[:4], newOld) {
		if _, err = s.Read(ctx, e.ID); err != nil {
			t.Fatal("record changed after confirmation was deleted", e.ID)
		}
	}
}

func TestCleanupFailureRollsBackRowsAndKeepsImageFiles(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	imageEntry, err := s.Add(ctx, pngContent(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Execute(ctx, "UPDATE entries SET used=1 WHERE id=?", imageEntry.ID); err != nil {
		t.Fatal(err)
	}
	textEntry := oldEntry(t, s, "preserve on failed cleanup")
	plan, err := s.PreviewCleanup(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Execute(ctx, "CREATE TRIGGER reject_delete BEFORE DELETE ON entries WHEN OLD.kind='text' BEGIN SELECT RAISE(ABORT,'simulated cleanup failure'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Cleanup(ctx, plan); err == nil {
		t.Fatal("cleanup unexpectedly succeeded")
	}
	for _, id := range []int64{imageEntry.ID, textEntry.ID} {
		if _, err = s.Read(ctx, id); err != nil {
			t.Fatal("rollback lost a record", err)
		}
	}
	if _, err = os.Stat(filepath.Join(s.dir, imageEntry.File)); err != nil {
		t.Fatal("rollback deleted image file")
	}
}

func TestFavoriteAndNoteSurviveDuplicatesAndRestart(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	c := Content{Kind: Text, Data: []byte("保留元数据")}
	e, err := s.Add(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Favorite(ctx, e.ID, true); err != nil {
		t.Fatal(err)
	}
	if err = s.SetNote(ctx, e.ID, "  备注 😀  "); err != nil {
		t.Fatal(err)
	}
	copy, err := s.Add(ctx, c)
	if err != nil || !copy.Favorite || copy.Note != "备注 😀" {
		t.Fatalf("copy lost metadata: %+v %v", copy, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	rows, err := reopened.List(ctx, Query{})
	if err != nil || len(rows) != 1 || rows[0].Note != "备注 😀" || !rows[0].Favorite {
		t.Fatal("metadata wasn't persisted")
	}
}

func TestMigrationPreservesVersionOneHistory(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "history.db"), sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`CREATE TABLE entries (id INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL, hash TEXT NOT NULL UNIQUE, name TEXT NOT NULL, text TEXT NOT NULL DEFAULT '', file TEXT NOT NULL DEFAULT '', thumbnail TEXT NOT NULL DEFAULT '', bytes INTEGER NOT NULL, created INTEGER NOT NULL, used INTEGER NOT NULL, pinned INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE settings (id INTEGER PRIMARY KEY CHECK(id=1), value TEXT NOT NULL)`,
		`INSERT INTO entries(kind,hash,name,text,bytes,created,used,pinned) VALUES('text','legacy','旧记录','保留旧内容',15,1,1,1)`,
		`INSERT INTO settings VALUES(1,'{"historyShortcut":"Ctrl+Shift+V","captureShortcut":"Ctrl+Shift+A","limit":500000000}')`,
		`PRAGMA user_version=1`,
	} {
		if _, err = db.Execute(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.List(ctx, Query{})
	if err != nil || len(rows) != 1 || !rows[0].Pinned || rows[0].Text != "保留旧内容" || rows[0].Favorite || rows[0].Note != "" {
		t.Fatalf("migration lost data: %+v %v", rows, err)
	}
	settings, err := s.Settings(ctx)
	if err != nil || settings.KeepMonths != 3 {
		t.Fatal("legacy settings didn't receive defaults")
	}
	if err = s.SetNote(ctx, rows[0].ID, "迁移后可备注"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(ctx, dir)
	if err != nil {
		t.Fatal("migration isn't idempotent", err)
	}
	defer s.Close()
}

func TestCleanupCalendarMonthBoundaries(t *testing.T) {
	for _, tc := range []struct {
		now    string
		months int
		want   string
	}{{"2026-03-31", 1, "2026-02-28"}, {"2024-03-31", 1, "2024-02-29"}, {"2026-11-30", 3, "2026-08-30"}} {
		now, _ := time.Parse("2006-01-02", tc.now)
		before, err := CleanupBefore(now, tc.months)
		if err != nil || before.Format("2006-01-02") != tc.want {
			t.Fatalf("cutoff for %+v: %v %v", tc, before, err)
		}
	}
	for _, months := range []int{0, -1, 121} {
		if _, err := CleanupBefore(time.Now(), months); err == nil {
			t.Fatal("invalid month count accepted")
		}
	}
}

func TestDuplicateUpdatesUsageEvenAfterQuotaWasReduced(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	c := Content{Kind: Text, Data: []byte(strings.Repeat("x", 70_000))}
	e, err := s.Add(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Execute(ctx, "UPDATE entries SET used=1 WHERE id=?", e.ID); err != nil {
		t.Fatal(err)
	}
	s.limit = 50_000
	duplicate, err := s.Add(ctx, c)
	if err != nil || duplicate.ID != e.ID || duplicate.Used.UnixMilli() <= 1 {
		t.Fatalf("existing record wasn't touched: %+v %v", duplicate, err)
	}
}

func TestMissingImageKeepsUserMetadata(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	e, err := s.Add(ctx, pngContent(t))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetNote(ctx, e.ID, "图片缺失也保留这条备注"); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(s.dir, e.File)); err != nil {
		t.Fatal(err)
	}
	s.Close()
	reopened, err := Open(ctx, s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	rows, err := reopened.List(ctx, Query{})
	if err != nil || len(rows) != 1 || rows[0].Note != "图片缺失也保留这条备注" {
		t.Fatal("startup recovery discarded user metadata", err)
	}
}
