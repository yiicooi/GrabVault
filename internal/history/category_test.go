package history

import (
	"context"
	"github.com/egoist/mygo/plugins/sqlite"
	"path/filepath"
	"testing"
)

func TestCategoryNavigationDoesNotChangeClipboardBytes(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	for _, tc := range []struct {
		text     string
		category Category
	}{
		{"普通文字与中文 😀", Words},
		{"参考 https://example.com 的说明", Words},
		{"from today we start", Words},
		{"https://example.com/a?q=中文\nhttp://localhost:8080", Links},
		{"https://", Words},
		{"package main\nfunc main() {}", Code},
		{"from pathlib import Path", Code},
		{"const n = 2;", Code},
		{"SELECT * FROM clips;", Code},
		{"{\"中文\": [1, 2]}", Code},
		{"```python\nprint(1)\n```", Code},
	} {
		e, err := s.Add(ctx, Content{Kind: Text, Data: []byte(tc.text)})
		if err != nil || e.Category != tc.category {
			t.Fatalf("category of %q: %v %v", tc.text, e.Category, err)
		}
		c, err := s.Read(ctx, e.ID)
		if err != nil || string(c.Data) != tc.text {
			t.Fatal("classification changed clipboard content", err)
		}
	}
	links, err := s.List(ctx, Query{Category: Links})
	if err != nil || len(links) != 1 {
		t.Fatal("link tab includes prose/code", err)
	}
	if err = s.Favorite(ctx, links[0].ID, true); err != nil {
		t.Fatal(err)
	}
	counts, err := s.Counts(ctx, Query{Category: Code, Favorite: true, Search: "example"})
	if err != nil || counts.Total() != 1 || counts[Links] != 1 {
		t.Fatal("counts do not share search/collection scope", counts, err)
	}
	rows, err := s.List(ctx, Query{Category: Words})
	if err != nil || len(rows) != 4 {
		t.Fatal("text tab overlaps other types", len(rows), err)
	}
}

func TestCategoryMigrationPreservesVersionTwoMetadata(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "history.db"), sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`CREATE TABLE entries (id INTEGER PRIMARY KEY AUTOINCREMENT,kind TEXT NOT NULL,hash TEXT NOT NULL UNIQUE,name TEXT NOT NULL,text TEXT NOT NULL DEFAULT '',file TEXT NOT NULL DEFAULT '',thumbnail TEXT NOT NULL DEFAULT '',bytes INTEGER NOT NULL,created INTEGER NOT NULL,used INTEGER NOT NULL,pinned INTEGER NOT NULL DEFAULT 0,favorite INTEGER NOT NULL DEFAULT 0,note TEXT NOT NULL DEFAULT '')`,
		`INSERT INTO entries(kind,hash,name,text,bytes,created,used,pinned,favorite,note) VALUES('text','legacy','保留名称','https://example.com',19,10,20,1,1,'保留备注')`,
		`PRAGMA user_version=2`,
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
	defer s.Close()
	rows, err := s.List(ctx, Query{Category: Links})
	if err != nil || len(rows) != 1 {
		t.Fatal("old link was not classified", rows, err)
	}
	e := rows[0]
	if !e.Pinned || !e.Favorite || e.Note != "保留备注" || e.Name != "保留名称" || e.Used.UnixMilli() != 20 || e.Created.UnixMilli() != 10 {
		t.Fatal("migration changed metadata", e)
	}
	version, err := s.db.Query(ctx, "PRAGMA user_version")
	if err != nil || version.Values[0][0].(int64) != 3 {
		t.Fatal("migration version wasn't committed", err)
	}
}
