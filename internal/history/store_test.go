package history

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestPersistenceSearchAndDuplicate(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	content := Content{Kind: Text, Data: []byte("你好，GrabVault！\n100%_ 完整保留 😀")}
	e, err := s.Add(ctx, content)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Pin(ctx, e.ID, true); err != nil {
		t.Fatal(err)
	}
	copyEntry, err := s.Add(ctx, content)
	if err != nil || copyEntry.ID != e.ID || !copyEntry.Pinned {
		t.Fatalf("duplicate: %+v, %v", copyEntry, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, query := range []string{"你好", "100%_", "grabvault"} {
		rows, err := s.List(ctx, Query{Search: query})
		if err != nil || len(rows) != 1 {
			t.Fatalf("search %q: %v %v", query, rows, err)
		}
	}
	got, err := s.Read(ctx, e.ID)
	if err != nil || !bytes.Equal(got.Data, content.Data) {
		t.Fatalf("round trip: %q %v", got.Data, err)
	}
	plan, err := s.PreviewCleanup(ctx, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Cleanup(ctx, plan); err != nil {
		t.Fatal(err)
	}
	rows, _ := s.List(ctx, Query{})
	if len(rows) != 1 || !rows[0].Pinned {
		t.Fatal("clear removed a pinned record")
	}
	settings := DefaultSettings()
	settings.Limit = 700_000_000
	settings.CaptureShortcut = "Ctrl+Alt+A"
	if err = s.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	gotSettings, err := s.Settings(ctx)
	if err != nil || gotSettings != settings {
		t.Fatalf("settings: %+v %v", gotSettings, err)
	}
}

func pngContent(t *testing.T) Content {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 80, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 80; x++ {
			im.SetRGBA(x, y, color.RGBA{R: uint8(x * 3), G: uint8(y * 4), B: uint8(x + y), A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return Content{Kind: Image, Data: b.Bytes()}
}

func TestImageLifecycleAndRecovery(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	content := pngContent(t)
	e, err := s.Add(ctx, content)
	if err != nil {
		t.Fatal(err)
	}
	e2, err := s.Add(ctx, content)
	if err != nil || e.ID != e2.ID {
		t.Fatalf("image duplicate: %v", err)
	}
	// An explicit screenshot title must survive a racing generic clipboard event.
	content.Name = "截图 测试"
	if _, err = s.Add(ctx, content); err != nil {
		t.Fatal(err)
	}
	content.Name = ""
	e2, err = s.Add(ctx, content)
	if err != nil || e2.Name != "截图 测试" {
		t.Fatalf("screenshot title was overwritten: %+v %v", e2, err)
	}
	for _, name := range []string{e.File, e.Thumbnail} {
		if _, err := os.Stat(filepath.Join(s.dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Read(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	im, err := png.Decode(bytes.NewReader(got.Data))
	if err != nil || im.Bounds() != image.Rect(0, 0, 80, 60) {
		t.Fatalf("image round trip: %v", err)
	}
	for _, name := range []string{".write-interrupted", "orphan.png"} {
		if err = os.WriteFile(filepath.Join(s.dir, "images", name), []byte("incomplete"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	files, err := os.ReadDir(filepath.Join(s.dir, "images"))
	if err != nil || len(files) != 2 {
		t.Fatalf("orphan recovery: %d %v", len(files), err)
	}
	if err = reopened.Delete(ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	files, _ = os.ReadDir(filepath.Join(s.dir, "images"))
	if len(files) != 0 {
		t.Fatal("deleted image still occupies disk")
	}
}

func TestQuotaRefusesInsertWithoutDeletingHistory(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	add := func(prefix string) Entry {
		t.Helper()
		e, err := s.Add(ctx, Content{Kind: Text, Data: []byte(prefix + strings.Repeat("x", 48_000))})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	pinned := add("pinned")
	if err := s.Pin(ctx, pinned.ID, true); err != nil {
		t.Fatal(err)
	}
	oldest := add("old")
	newer := add("newer")
	_ = newer
	_, err := s.db.Execute(ctx, "UPDATE entries SET used=1 WHERE id=?", oldest.ID)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := s.Usage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s.limit = usage + 16_000
	_, err = s.Add(ctx, Content{Kind: Text, Data: []byte("latest" + strings.Repeat("x", 48_000))})
	if !errors.Is(err, ErrCapacity) {
		t.Fatalf("want capacity refusal: %v", err)
	}
	for _, id := range []int64{pinned.ID, oldest.ID, newer.ID} {
		if _, err = s.Read(ctx, id); err != nil {
			t.Fatalf("retained %d: %v", id, err)
		}
	}
	usage, err = s.Usage(ctx)
	if err != nil || usage > s.limit {
		t.Fatalf("disk quota: %d > %d (%v)", usage, s.limit, err)
	}
}

func TestCapacityRefusalKeepsPinnedHistory(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	s.limit = 170_000
	e, err := s.Add(ctx, Content{Kind: Text, Data: []byte(strings.Repeat("p", 90_000))})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Pin(ctx, e.ID, true); err != nil {
		t.Fatal(err)
	}
	_, err = s.Add(ctx, Content{Kind: Text, Data: []byte(strings.Repeat("q", 70_000))})
	if !errors.Is(err, ErrCapacity) {
		t.Fatalf("want capacity refusal, got %v", err)
	}
	got, err := s.Read(ctx, e.ID)
	if err != nil || len(got.Data) != 90_000 {
		t.Fatalf("pinned payload lost: %v", err)
	}
	rows, _ := s.List(ctx, Query{})
	if len(rows) != 1 {
		t.Fatalf("refused insert left %d records", len(rows))
	}
	_, err = s.Add(ctx, Content{Kind: Text, Data: []byte(strings.Repeat("z", 160_000))})
	if !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
}

func TestFailedTransactionKeepsOldFilesAndRows(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	old, err := s.Add(ctx, pngContent(t))
	if err != nil {
		t.Fatal(err)
	}
	oldText, err := s.Add(ctx, Content{Kind: Text, Data: []byte(strings.Repeat("old", 17_000))})
	if err != nil {
		t.Fatal(err)
	}
	// SQLite rejects an insert; every existing row and image must survive.
	_, err = s.db.Execute(ctx, "CREATE TRIGGER reject_insert BEFORE INSERT ON entries BEGIN SELECT RAISE(ABORT,'simulated disk failure'); END")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Add(ctx, Content{Kind: Text, Data: []byte(strings.Repeat("a", 50_000))})
	if err == nil || errors.Is(err, ErrCapacity) {
		t.Fatalf("expected failed SQLite transaction, got %v", err)
	}
	if _, err = s.Read(ctx, old.ID); err != nil {
		t.Fatalf("old image lost on failed commit: %v", err)
	}
	if _, err = s.Read(ctx, oldText.ID); err != nil {
		t.Fatalf("old text lost on failed commit: %v", err)
	}
	rows, _ := s.List(ctx, Query{})
	if len(rows) != 2 {
		t.Fatalf("failed insert left %d records", len(rows))
	}
}

func TestInvalidAndLargePreview(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	for _, content := range []Content{{Kind: Text}, {Kind: Text, Data: []byte(" \n")}, {Kind: Image, Data: []byte("bad png")}, {Kind: "file", Data: []byte("file.txt")}} {
		if _, err := s.Add(ctx, content); err == nil {
			t.Fatalf("accepted %+v", content)
		}
	}
	data := []byte(strings.Repeat("中文😀", 500))
	e, err := s.Add(ctx, Content{Kind: Text, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx, Query{})
	if err != nil || len(list) != 1 || len([]rune(list[0].Text)) > 256 {
		t.Fatal("list loaded a full payload")
	}
	got, err := s.Read(ctx, e.ID)
	if err != nil || !bytes.Equal(got.Data, data) {
		t.Fatal("preview truncation altered persisted content")
	}
}

func TestUsageHonorsCanceledHistoryQuery(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Usage(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled usage scan returned %v, want context.Canceled", err)
	}
	if _, err := s.List(context.Background(), Query{}); err != nil {
		t.Fatalf("canceled usage scan kept the store unavailable: %v", err)
	}
}
