package history

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/sqlite"
	"golang.org/x/image/draw"

	"grabvault/internal/shortcut"
)

// Store serializes file and database changes together. SQLite alone cannot
// atomically transact a PNG: write the complete file first, then commit its row;
// an interrupted write/commit is collected by reconcile on the next startup.
type Store struct {
	mu      sync.Mutex
	imageMu sync.Mutex // Bound full-resolution decoding across concurrent adds.
	db      *sqlite.DB
	dir     string
	limit   int64
}

func Open(ctx context.Context, dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0700); err != nil {
		return nil, err
	}
	db, err := sqlite.Open(ctx, filepath.Join(dir, "history.db"), sqlite.OpenOptions{})
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, dir: dir, limit: DefaultLimit}
	versionRows, err := db.Query(ctx, "PRAGMA user_version")
	if err != nil {
		db.Close()
		return nil, err
	}
	version := versionRows.Values[0][0].(int64)
	if version > 3 {
		db.Close()
		return nil, errors.New("数据库版本高于当前程序支持的版本，请使用新版 GrabVault")
	}
	for _, sql := range []string{
		"PRAGMA auto_vacuum = FULL",
		"PRAGMA journal_mode = DELETE",
		"PRAGMA synchronous = FULL",
		`CREATE TABLE IF NOT EXISTS entries (id INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL, hash TEXT NOT NULL UNIQUE, name TEXT NOT NULL, text TEXT NOT NULL DEFAULT '', file TEXT NOT NULL DEFAULT '', thumbnail TEXT NOT NULL DEFAULT '', bytes INTEGER NOT NULL, created INTEGER NOT NULL, used INTEGER NOT NULL, pinned INTEGER NOT NULL DEFAULT 0)`,
		"CREATE INDEX IF NOT EXISTS entries_order ON entries(pinned DESC, used DESC, id DESC)",
		"CREATE TABLE IF NOT EXISTS settings (id INTEGER PRIMARY KEY CHECK(id=1), value TEXT NOT NULL)",
	} {
		if _, err = db.Execute(ctx, sql); err != nil {
			db.Close()
			return nil, err
		}
	}
	if version < 2 {
		_, err = db.Transaction(ctx, []sqlite.Statement{
			{SQL: "ALTER TABLE entries ADD COLUMN favorite INTEGER NOT NULL DEFAULT 0"},
			{SQL: "ALTER TABLE entries ADD COLUMN note TEXT NOT NULL DEFAULT ''"},
			{SQL: "PRAGMA user_version = 2"},
		})
		if err != nil {
			db.Close()
			return nil, fmt.Errorf("升级本地历史：%w", err)
		}
	}
	if version < 3 {
		if err = migrateCategories(ctx, db); err != nil {
			db.Close()
			return nil, fmt.Errorf("升级记录分类：%w", err)
		}
	}
	settings, err := s.Settings(ctx)
	if err == nil {
		s.limit = settings.Limit
		err = s.reconcile(ctx)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { s.mu.Lock(); defer s.mu.Unlock(); return s.db.Close() }

func (s *Store) Settings(ctx context.Context) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(ctx, "SELECT value FROM settings WHERE id=1")
	if err != nil {
		return Settings{}, err
	}
	settings := DefaultSettings()
	if len(rows.Values) > 0 {
		if err := json.Unmarshal([]byte(rows.Values[0][0].(string)), &settings); err != nil {
			return settings, fmt.Errorf("读取设置：%w", err)
		}
	}
	if settings.Limit <= 0 {
		settings.Limit = DefaultLimit
	}
	if settings.KeepMonths < 1 || settings.KeepMonths > 120 {
		settings.KeepMonths = 3
	}
	if settings.DefaultAnnotationWidth < 3 || settings.DefaultAnnotationWidth > 16 {
		settings.DefaultAnnotationWidth = DefaultSettings().DefaultAnnotationWidth
	}
	return settings, nil
}

func (s *Store) SaveSettings(ctx context.Context, settings Settings) error {
	if settings.Theme != "" && settings.Theme != "system" && settings.Theme != "light" && settings.Theme != "dark" {
		return errors.New("不支持的主题")
	}
	if settings.Language != "" && settings.Language != "system" && settings.Language != "zh-Hans" && settings.Language != "en" {
		return errors.New("不支持的语言")
	}
	historyKey, err := shortcut.Parse(settings.HistoryShortcut)
	if err != nil {
		return err
	}
	captureKey, err := shortcut.Parse(settings.CaptureShortcut)
	if err != nil {
		return err
	}
	if historyKey == captureKey {
		return errors.New("请设置两个不同的快捷键")
	}

	if settings.DefaultAnnotationWidth < 3 || settings.DefaultAnnotationWidth > 16 {
		return errors.New("截图默认粗细需介于 3 与 16 之间")
	}
	if _, err := CleanupBefore(time.Now(), settings.KeepMonths); err != nil {
		return err
	}
	if settings.Limit < 1_000_000 || settings.Limit > 50_000_000_000 {
		return errors.New("容量需介于 1 MB 与 50000 MB 之间")
	}
	if strings.TrimSpace(settings.HistoryShortcut) == "" || strings.TrimSpace(settings.CaptureShortcut) == "" || strings.EqualFold(settings.HistoryShortcut, settings.CaptureShortcut) {
		return errors.New("请设置两个不同的快捷键")
	}
	b, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.Execute(ctx, "INSERT INTO settings(id,value) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET value=excluded.value", string(b))
	if err == nil {
		s.limit = settings.Limit
	}
	return err
}

func (s *Store) Usage(ctx context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usageContext(ctx)
}

func (s *Store) usage() (int64, error) {
	return s.usageContext(context.Background())
}

func (s *Store) usageContext(ctx context.Context) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	var n int64
	err := filepath.WalkDir(s.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// A superseded history query must release the store lock promptly,
		// instead of making the next reopen wait for its entire disk scan.
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("数据目录中存在符号链接：%s", d.Name())
		}
		if !d.IsDir() {
			info, e := d.Info()
			if e != nil {
				return e
			}
			n += info.Size()
		}
		return nil
	})
	return n, err
}

func columns() string {
	return "id,kind,hash,name,text,file,thumbnail,bytes,created,used,pinned,favorite,note,category"
}
func decode(row []any) Entry {
	return Entry{ID: row[0].(int64), Kind: Kind(row[1].(string)), Hash: row[2].(string), Name: row[3].(string), Text: row[4].(string), File: row[5].(string), Thumbnail: row[6].(string), Bytes: row[7].(int64), Created: time.UnixMilli(row[8].(int64)), Used: time.UnixMilli(row[9].(int64)), Pinned: row[10].(int64) != 0, Favorite: row[11].(int64) != 0, Note: row[12].(string), Category: Category(row[13].(string))}
}

func (s *Store) List(ctx context.Context, q Query) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list(ctx, q)
}

// Position returns the row index in the normal pinned/used/id order. A zero
// id locates the most recently used entry, without changing pinned ordering.
// -1 means the requested entry does not exist in the query's scope.
func (s *Store) Position(ctx context.Context, q Query, id int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	where, args := queryWhere(q)
	targetSQL := "SELECT id,pinned,used FROM entries" + where
	targetArgs := append([]any(nil), args...)
	if id > 0 {
		targetSQL += " AND id=?"
		targetArgs = append(targetArgs, id)
	} else {
		targetSQL += " ORDER BY used DESC,id DESC LIMIT 1"
	}
	rows, err := s.db.Query(ctx, targetSQL, targetArgs...)
	if err != nil {
		return -1, err
	}
	if len(rows.Values) == 0 {
		return -1, nil
	}
	r := rows.Values[0]
	targetID, pinned, used := r[0].(int64), r[1].(int64), r[2].(int64)
	args = append(args, pinned, pinned, used, used, targetID)
	rows, err = s.db.Query(ctx, "SELECT count(*) FROM entries"+where+" AND (pinned>? OR (pinned=? AND (used>? OR (used=? AND id>?))))", args...)
	if err != nil {
		return -1, err
	}
	return int(rows.Values[0][0].(int64)), nil
}

func (s *Store) list(ctx context.Context, q Query) ([]Entry, error) {
	// The list only needs a snippet; full payloads are read on demand.
	listColumns := strings.Replace(columns(), ",text,", ",substr(text,1,256),", 1)
	where, args := queryWhere(q)
	sql := "SELECT " + listColumns + " FROM entries" + where
	limit := q.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	sql += " ORDER BY pinned DESC,used DESC,id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, max(q.Offset, 0))
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, decode(row))
	}
	return out, nil
}

func queryWhere(q Query) (string, []any) {
	sql := " WHERE 1=1"
	var args []any
	if q.Category != "" {
		sql += " AND category=?"
		args = append(args, string(q.Category))
	}
	if q.Kind != "" {
		sql += " AND kind=?"
		args = append(args, string(q.Kind))
	}
	if q.Pinned {
		sql += " AND pinned=1"
	}
	if q.Favorite {
		sql += " AND favorite=1"
	}
	if q.Noted {
		sql += " AND note<>''"
	}
	if q.Search != "" {
		// instr is literal substring search: percent and underscores aren't wildcards.
		sql += " AND (instr(lower(name),lower(?))>0 OR instr(lower(text),lower(?))>0 OR instr(lower(note),lower(?))>0 OR instr(strftime('%Y-%m-%d %H:%M',used/1000,'unixepoch','localtime'),?)>0)"
		args = append(args, q.Search, q.Search, q.Search, q.Search)
	}
	return sql, args
}

// Counts uses the same search/protection scope, before the type tab is applied.
func (s *Store) Counts(ctx context.Context, q Query) (CategoryCounts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q.Category = ""
	where, args := queryWhere(q)
	rows, err := s.db.Query(ctx, "SELECT category,count(*) FROM entries"+where+" GROUP BY category", args...)
	if err != nil {
		return nil, err
	}
	out := CategoryCounts{}
	for _, row := range rows.Values {
		out[Category(row[0].(string))] = row[1].(int64)
	}
	return out, nil
}

func (s *Store) Read(ctx context.Context, id int64) (Content, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(ctx, "SELECT "+columns()+" FROM entries WHERE id=?", id)
	if err != nil {
		return Content{}, err
	}
	if len(rows.Values) == 0 {
		return Content{}, fs.ErrNotExist
	}
	e := decode(rows.Values[0])
	c := Content{Kind: e.Kind, Name: e.Name, Data: []byte(e.Text)}
	if e.Kind == Image {
		c.Data, err = os.ReadFile(filepath.Join(s.dir, e.File))
	}
	return c, err
}

// ReadPreview bounds text in SQLite, before it crosses into the Go heap. New
// images have a display-sized preview, so opening history need not decode the
// full screenshot. Legacy small thumbnails fall back to the original to keep
// the same preview quality without rewriting users' existing history.
func (s *Store) ReadPreview(ctx context.Context, id int64) (Content, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(ctx, "SELECT kind,name,CASE WHEN kind='files' THEN substr(text,1,1048577) ELSE substr(text,1,20001) END,file,thumbnail FROM entries WHERE id=?", id)
	if err != nil {
		return Content{}, err
	}
	if len(rows.Values) == 0 {
		return Content{}, fs.ErrNotExist
	}
	r := rows.Values[0]
	c := Content{Kind: Kind(r[0].(string)), Name: r[1].(string), Data: []byte(r[2].(string))}
	if c.Kind == Image {
		data, readErr := os.ReadFile(filepath.Join(s.dir, r[4].(string)))
		if readErr == nil {
			cfg, decodeErr := png.DecodeConfig(bytes.NewReader(data))
			if decodeErr == nil && max(cfg.Width, cfg.Height) == 1200 {
				c.Data = data
				return c, nil
			}
		}
		c.Data, err = os.ReadFile(filepath.Join(s.dir, r[3].(string)))
	}
	return c, err
}

func prepare(c Content) (Content, []byte, error) {
	if len(c.Data) == 0 {
		return c, nil, ErrEmpty
	}
	if c.Kind == Files {
		paths, err := c.FilePaths()
		if err != nil {
			return c, nil, err
		}
		files, err := NewFiles(paths)
		if c.Name != "" {
			files.Name = c.Name
		}
		return files, nil, err
	}
	if c.Kind == Text {
		if !utf8.Valid(c.Data) || strings.TrimSpace(string(c.Data)) == "" {
			return c, nil, ErrEmpty
		}
		if c.Name == "" {
			c.Name = preview(string(c.Data), 72)
		}
		return c, nil, nil
	}
	if c.Kind != Image {
		return c, nil, ErrEmpty
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(c.Data))
	if err != nil {
		return c, nil, fmt.Errorf("无效的 PNG：%w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 64_000_000 {
		return c, nil, errors.New("图片超过 6400 万像素，未记录")
	}
	im, err := png.Decode(bytes.NewReader(c.Data))
	if err != nil {
		return c, nil, err
	}
	// Normalize pixels so equivalent native clipboard PNGs share a hash.
	var full bytes.Buffer
	if err = png.Encode(&full, im); err != nil {
		return c, nil, err
	}
	c.Data = full.Bytes()
	if c.Name == "" {
		c.Name = fmt.Sprintf("图片 %d × %d", cfg.Width, cfg.Height)
	}
	w, h := cfg.Width, cfg.Height
	if max(w, h) > 1200 {
		scale := 1200.0 / float64(max(w, h))
		w = max(1, int(float64(w)*scale))
		h = max(1, int(float64(h)*scale))
	}
	thumb := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), im, im.Bounds(), draw.Src, nil)
	var b bytes.Buffer
	err = png.Encode(&b, thumb)
	return c, b.Bytes(), err
}

func preview(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}

func (s *Store) Add(ctx context.Context, c Content) (Entry, error) {
	if c.Kind == Image {
		// Export and the clipboard notification can arrive together. The
		// second add checks the committed hash before allocating image pixels.
		s.imageMu.Lock()
		defer s.imageMu.Unlock()
	}
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	explicitName := c.Name != ""
	// Before decoding an image, reject payloads that cannot possibly fit.
	s.mu.Lock()
	limit := s.limit
	// Native screenshot exports and repeated copies often already have the
	// normalized hash. Avoid decoding/encoding those full images again.
	duplicateEntry, found, duplicateErr := s.duplicate(ctx, c, explicitName)
	s.mu.Unlock()
	if duplicateErr != nil || found {
		return duplicateEntry, duplicateErr
	}
	if int64(len(c.Data)) > limit {
		return Entry{}, ErrCapacity
	}
	c, thumb, err := prepare(c)
	if err != nil {
		return Entry{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	hash := c.Hash()
	if entry, found, err := s.duplicate(ctx, c, explicitName); err != nil || found {
		return entry, err
	}
	now := time.Now().UnixMilli()
	entry := Entry{Kind: c.Kind, Hash: hash, Name: c.Name, Bytes: int64(len(c.Data) + len(thumb)), Created: time.UnixMilli(now), Used: time.UnixMilli(now), Category: Pictures}
	usage, err := s.usage()
	if err != nil {
		return Entry{}, err
	}
	// Capacity never authorizes deleting existing history. Stop admitting new
	// records until the user confirms cleanup or increases the limit.
	required := entry.Bytes + 32_768
	if usage+required > s.limit {
		return Entry{}, ErrCapacity
	}
	if c.Kind == Text || c.Kind == Files {
		entry.Text = string(c.Data)
		entry.Category = classify(c.Kind, entry.Text)
	} else {
		entry.File = filepath.Join("images", hash+".png")
		entry.Thumbnail = filepath.Join("images", hash+".thumb.png")
		if err = atomicWrite(filepath.Join(s.dir, entry.File), c.Data); err != nil {
			return Entry{}, err
		}
		if err = atomicWrite(filepath.Join(s.dir, entry.Thumbnail), thumb); err != nil {
			s.removeFiles(entry)
			return Entry{}, err
		}
	}
	result, err := s.db.Execute(ctx, "INSERT INTO entries(kind,hash,name,text,file,thumbnail,bytes,created,used,category) VALUES(?,?,?,?,?,?,?,?,?,?)", string(entry.Kind), hash, entry.Name, entry.Text, entry.File, entry.Thumbnail, entry.Bytes, now, now, string(entry.Category))
	if err != nil {
		s.removeFiles(entry)
		return Entry{}, err
	}
	entry.ID = result.LastInsertID
	// If page allocation exceeded the reservation, discard only this new record.
	usage, err = s.usage()
	if err == nil && usage > s.limit {
		cleanupErr := s.deleteEntries(ctx, []Entry{entry})
		return Entry{}, errors.Join(ErrCapacity, cleanupErr)
	}
	return entry, err
}

// duplicate is called with the store lock held.
func (s *Store) duplicate(ctx context.Context, c Content, explicitName bool) (Entry, bool, error) {
	rows, err := s.db.Query(ctx, "SELECT "+columns()+" FROM entries WHERE hash=?", c.Hash())
	if err != nil {
		return Entry{}, false, err
	}
	if len(rows.Values) == 0 {
		return Entry{}, false, nil
	}
	e := decode(rows.Values[0])
	if explicitName {
		e.Name = c.Name
	}
	e.Used = time.Now()
	_, err = s.db.Execute(ctx, "UPDATE entries SET used=?,name=? WHERE id=?", e.Used.UnixMilli(), e.Name, e.ID)
	return e, true, err
}

func atomicWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) Touch(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Execute(ctx, "UPDATE entries SET used=? WHERE id=?", time.Now().UnixMilli(), id)
	return err
}
func (s *Store) Pin(ctx context.Context, id int64, pinned bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Execute(ctx, "UPDATE entries SET pinned=? WHERE id=?", pinned, id)
	return err
}
func (s *Store) Favorite(ctx context.Context, id int64, favorite bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Execute(ctx, "UPDATE entries SET favorite=? WHERE id=?", favorite, id)
	return err
}
func (s *Store) SetNote(ctx context.Context, id int64, note string) error {
	note = strings.TrimSpace(note)
	if !utf8.ValidString(note) || len([]rune(note)) > 4000 {
		return errors.New("备注最多 4000 个字")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	result, err := s.db.Execute(ctx, "UPDATE entries SET note=? WHERE id=?", note, id)
	if err == nil && result.Changes == 0 {
		return fs.ErrNotExist
	}
	return err
}
func (s *Store) Delete(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(ctx, "SELECT "+columns()+" FROM entries WHERE id=?", id)
	if err != nil {
		return err
	}
	if len(rows.Values) == 0 {
		return nil
	}
	return s.deleteEntries(ctx, []Entry{decode(rows.Values[0])})
}

const cleanupGuard = "pinned=0 AND favorite=0 AND note='' AND used<?"

func (s *Store) PreviewCleanup(ctx context.Context, before time.Time) (CleanupPreview, error) {
	plan := CleanupPreview{Before: before}
	if before.IsZero() {
		return plan, errors.New("请选择保留月份")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(ctx, "SELECT id,used,bytes FROM entries WHERE "+cleanupGuard+" ORDER BY used,id", before.UnixMilli())
	if err != nil {
		return plan, err
	}
	for _, row := range rows.Values {
		plan.Candidates = append(plan.Candidates, CleanupCandidate{ID: row[0].(int64), Used: row[1].(int64)})
		plan.Bytes += row[2].(int64)
	}
	return plan, nil
}

// Cleanup acts only on the previewed records, and checks their protection and
// last-use timestamp again. Re-copying, noting, favoriting or pinning a record
// while the confirmation is open protects it from that pending cleanup.
func (s *Store) Cleanup(ctx context.Context, plan CleanupPreview) (CleanupResult, error) {
	var out CleanupResult
	if plan.Before.IsZero() {
		return out, errors.New("清理条件无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	usageBefore, err := s.usage()
	if err != nil {
		return out, err
	}
	var entries []Entry
	var stmts []sqlite.Statement
	for _, candidate := range plan.Candidates {
		rows, err := s.db.Query(ctx, "SELECT id,file,thumbnail,bytes FROM entries WHERE id=? AND used=? AND "+cleanupGuard, candidate.ID, candidate.Used, plan.Before.UnixMilli())
		if err != nil {
			return out, err
		}
		if len(rows.Values) == 0 {
			continue
		}
		r := rows.Values[0]
		entries = append(entries, Entry{ID: r[0].(int64), File: r[1].(string), Thumbnail: r[2].(string), Bytes: r[3].(int64)})
		stmts = append(stmts, sqlite.Statement{SQL: "DELETE FROM entries WHERE id=? AND used=? AND " + cleanupGuard, Args: []any{candidate.ID, candidate.Used, plan.Before.UnixMilli()}})
	}
	results, err := s.db.Transaction(ctx, stmts)
	if err != nil {
		return out, err
	}
	var fileErr error
	for i, result := range results {
		if result.Changes > 0 {
			out.Count++
			fileErr = errors.Join(fileErr, s.removeFiles(entries[i]))
		}
	}
	usageAfter, usageErr := s.usage()
	if usageErr == nil {
		out.Bytes = max(int64(0), usageBefore-usageAfter)
	}
	fileErr = errors.Join(fileErr, usageErr)
	return out, fileErr
}
func (s *Store) deleteEntries(ctx context.Context, entries []Entry) error {
	stmts := make([]sqlite.Statement, 0, len(entries))
	for _, e := range entries {
		stmts = append(stmts, sqlite.Statement{SQL: "DELETE FROM entries WHERE id=?", Args: []any{e.ID}})
	}
	if _, err := s.db.Transaction(ctx, stmts); err != nil {
		return err
	}
	var err error
	for _, e := range entries {
		err = errors.Join(err, s.removeFiles(e))
	}
	return err
}
func (s *Store) removeFiles(e Entry) error {
	var err error
	for _, p := range []string{e.File, e.Thumbnail} {
		if p != "" {
			e := os.Remove(filepath.Join(s.dir, p))
			if !errors.Is(e, fs.ErrNotExist) {
				err = errors.Join(err, e)
			}
		}
	}
	return err
}
func (s *Store) reconcile(ctx context.Context) error {
	rows, err := s.db.Query(ctx, "SELECT "+columns()+" FROM entries WHERE kind='image'")
	if err != nil {
		return err
	}
	refs := map[string]bool{}
	for _, row := range rows.Values {
		e := decode(row)
		// Only names made by this store are valid managed paths.
		if e.File != filepath.Join("images", e.Hash+".png") || e.Thumbnail != filepath.Join("images", e.Hash+".thumb.png") {
			return errors.New("图片记录路径无效")
		}
		if _, err = os.Stat(filepath.Join(s.dir, e.File)); errors.Is(err, fs.ErrNotExist) {
			// Preserve user-added metadata even if an external program removed
			// the image; it must not erase a note, favorite or pin on startup.
			if e.Pinned || e.Favorite || e.Note != "" {
				refs[filepath.Base(e.Thumbnail)] = true
				continue
			}
			if err = s.deleteEntries(ctx, []Entry{e}); err != nil {
				return err
			}
			continue
		} else if err != nil {
			return err
		}
		refs[filepath.Base(e.File)] = true
		refs[filepath.Base(e.Thumbnail)] = true
	}
	files, err := os.ReadDir(filepath.Join(s.dir, "images"))
	if err != nil {
		return err
	}
	for _, f := range files {
		if !f.IsDir() && !refs[f.Name()] {
			if err = os.Remove(filepath.Join(s.dir, "images", f.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// ThumbnailPath is used only for reading a preview of an existing entry.
func (s *Store) ThumbnailPath(e Entry) string { return filepath.Join(s.dir, e.Thumbnail) }
