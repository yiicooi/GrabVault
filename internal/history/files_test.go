package history

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestFileHistoryPersistsFiltersAndNeverOwnsOriginals(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	originals := t.TempDir()
	paths := []string{filepath.Join(originals, "资料 中文 #%.txt"), filepath.Join(originals, "文件夹")}
	if err := os.WriteFile(paths[0], []byte("keep original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths[1], 0700); err != nil {
		t.Fatal(err)
	}
	content, err := NewFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.Add(ctx, content)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != Files || e.Category != FilePaths || e.File != "" || e.Thumbnail != "" || !strings.Contains(e.Name, "2 项") {
		t.Fatalf("bad file metadata: %+v", e)
	}
	duplicate, err := s.Add(ctx, content)
	if err != nil || duplicate.ID != e.ID {
		t.Fatal("file copy was not deduplicated", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, q := range []Query{{Category: FilePaths}, {Search: "文件夹"}} {
		rows, err := s.List(ctx, q)
		if err != nil || len(rows) != 1 || rows[0].ID != e.ID {
			t.Fatal("file search/filter lost record", rows, err)
		}
	}
	counts, err := s.Counts(ctx, Query{})
	if err != nil || counts[FilePaths] != 1 || counts.Total() != 1 {
		t.Fatal("bad file counts", counts, err)
	}
	for _, read := range []func(context.Context, int64) (Content, error){s.Read, s.ReadPreview} {
		got, err := read(ctx, e.ID)
		if err != nil || !bytes.Equal(got.Data, content.Data) {
			t.Fatal("file payload changed", err)
		}
		gotPaths, err := got.FilePaths()
		if err != nil || !reflect.DeepEqual(paths, gotPaths) {
			t.Fatal("file paths did not round-trip", gotPaths, err)
		}
	}
	if err := s.Delete(ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	// Cleanup uses the same guarantee as single-record deletion.
	e, err = s.Add(ctx, content)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.PreviewCleanup(ctx, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cleanup(ctx, plan); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Fatal("history deleted an original", err)
		}
	}
}

func TestFilesRejectInvalidPayloadAndBoundPreview(t *testing.T) {
	path := filepath.Join(t.TempDir(), strings.Repeat("中文", 100))
	paths := make([]string, 150)
	for i := range paths {
		paths[i] = path
	}
	c, err := NewFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	s := openTestStore(t)
	e, err := s.Add(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.ReadPreview(context.Background(), e.ID)
	if err != nil || !bytes.Equal(p.Data, c.Data) {
		t.Fatal("file JSON was truncated as text", err)
	}
	for _, c := range []Content{
		{Kind: Files, Data: []byte(`[]`)},
		{Kind: Files, Data: []byte(`["relative.txt"]`)},
		{Kind: Files, Data: []byte(`not json`)},
		{Kind: Files, Data: []byte(`["/bad\u0000path"]`)},
	} {
		if _, err := s.Add(context.Background(), c); err == nil {
			t.Fatalf("accepted invalid files: %s", c.Data)
		}
	}
	if _, err := NewFiles(make([]string, MaxFilePaths+1)); err == nil {
		t.Fatal("accepted unbounded path count")
	}
}
