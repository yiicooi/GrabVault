package history

import (
	"context"
	"net/url"
	"strings"

	"grabvault/internal/codeinfo"

	"github.com/egoist/mygo/plugins/sqlite"
)

type Category string

const (
	Words     Category = "text"
	Links     Category = "link"
	Pictures  Category = "image"
	Code      Category = "code"
	FilePaths Category = "files"
)

type CategoryCounts map[Category]int64

func (c CategoryCounts) Total() int64 {
	var n int64
	for _, count := range c {
		n += count
	}
	return n
}

// Classification only affects navigation. Clipboard bytes stay unchanged.
// Deliberately conservative: ordinary prose containing a URL remains text.
func classify(kind Kind, text string) Category {
	if kind == Image {
		return Pictures
	}
	if kind == Files {
		return FilePaths
	}
	if len(text) > 65536 {
		text = text[:65536]
	}
	s := strings.TrimSpace(text)
	lines := strings.Split(s, "\n")
	links := s != ""
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || (!strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https")) || u.Hostname() == "" || strings.ContainsAny(line, " \t\r") {
			links = false
			break
		}
	}
	if links {
		return Links
	}
	if _, ok := codeinfo.Detect(s); ok {
		return Code
	}
	return Words
}

// Read text in bounded batches; only IDs and classifications are retained for
// the atomic migration. Existing clipboard content and metadata stay untouched.
func migrateCategories(ctx context.Context, db *sqlite.DB) error {
	statements := []sqlite.Statement{{SQL: "ALTER TABLE entries ADD COLUMN category TEXT NOT NULL DEFAULT 'text'"}}
	var after int64
	for {
		rows, err := db.Query(ctx, "SELECT id,kind,substr(text,1,65536) FROM entries WHERE id>? ORDER BY id LIMIT 100", after)
		if err != nil {
			return err
		}
		if len(rows.Values) == 0 {
			break
		}
		for _, row := range rows.Values {
			after = row[0].(int64)
			category := classify(Kind(row[1].(string)), row[2].(string))
			if category != Words {
				statements = append(statements, sqlite.Statement{SQL: "UPDATE entries SET category=? WHERE id=?", Args: []any{string(category), after}})
			}
		}
	}
	statements = append(statements, sqlite.Statement{SQL: "CREATE INDEX entries_category_order ON entries(category,pinned DESC,used DESC,id DESC)"}, sqlite.Statement{SQL: "PRAGMA user_version=3"})
	_, err := db.Transaction(ctx, statements)
	return err
}
