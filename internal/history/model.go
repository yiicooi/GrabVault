package history

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

type Kind string

const (
	Text         Kind  = "text"
	Image        Kind  = "image"
	Files        Kind  = "files"
	DefaultLimit int64 = 500_000_000
)

var (
	ErrCapacity = errors.New("历史空间不足，请按月份清理或调大容量；截图仍可复制与另存")
	ErrEmpty    = errors.New("内容为空或不支持")
)

type Content struct {
	Kind Kind
	Data []byte
	Name string
}

func (c Content) Hash() string {
	h := sha256.New()
	h.Write([]byte(c.Kind))
	h.Write([]byte{0})
	h.Write(c.Data)
	return hex.EncodeToString(h.Sum(nil))
}

type Entry struct {
	ID                                int64
	Kind                              Kind
	Hash, Name, Text, File, Thumbnail string
	Bytes                             int64
	Created, Used                     time.Time
	Pinned                            bool
	Favorite                          bool
	Note                              string
	Category                          Category
}

type Query struct {
	Search        string
	Kind          Kind
	Pinned        bool
	Favorite      bool
	Noted         bool
	Offset, Limit int
	Category      Category
}

type Settings struct {
	Theme                  string `json:"theme"`
	Language               string `json:"language"`
	HistoryShortcut        string `json:"historyShortcut"`
	CaptureShortcut        string `json:"captureShortcut"`
	Limit                  int64  `json:"limit"`
	KeepMonths             int    `json:"keepMonths"`
	HideMainOnCapture      bool   `json:"hideMainOnCapture"`
	HideOnBlur             bool   `json:"hideOnBlur"`
	CloseEditorAfterCopy   bool   `json:"closeEditorAfterCopy"`
	DefaultAnnotationWidth int    `json:"defaultAnnotationWidth"`
}

func DefaultSettings() Settings {
	return Settings{Theme: "system", Language: "zh-Hans", HistoryShortcut: "Ctrl+Shift+V", CaptureShortcut: "Ctrl+Shift+A", Limit: DefaultLimit, KeepMonths: 3, HideMainOnCapture: true, HideOnBlur: true, CloseEditorAfterCopy: true, DefaultAnnotationWidth: 8}
}

type CleanupCandidate struct{ ID, Used int64 }
type CleanupPreview struct {
	Before     time.Time
	Candidates []CleanupCandidate
	Bytes      int64
}
type CleanupResult struct {
	Count int
	Bytes int64
}

// CleanupBefore retains N calendar months, clamping month-end dates rather than
// letting AddDate normalize February 31 into March.
func CleanupBefore(now time.Time, months int) (time.Time, error) {
	if months < 1 || months > 120 {
		return time.Time{}, errors.New("保留月份请输入 1 到 120")
	}
	first := time.Date(now.Year(), now.Month()-time.Month(months), 1, now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), now.Location())
	lastDay := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
	return time.Date(first.Year(), first.Month(), min(now.Day(), lastDay), now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), now.Location()), nil
}

// HistoryStore owns all persistence. System adapters and views don't issue SQL.
type HistoryStore interface {
	Add(context.Context, Content) (Entry, error)
	List(context.Context, Query) ([]Entry, error)
	Position(context.Context, Query, int64) (int, error)
	Counts(context.Context, Query) (CategoryCounts, error)
	Read(context.Context, int64) (Content, error)
	ReadPreview(context.Context, int64) (Content, error)
	Touch(context.Context, int64) error
	Pin(context.Context, int64, bool) error
	Favorite(context.Context, int64, bool) error
	SetNote(context.Context, int64, string) error
	Delete(context.Context, int64) error
	PreviewCleanup(context.Context, time.Time) (CleanupPreview, error)
	Cleanup(context.Context, CleanupPreview) (CleanupResult, error)
	Usage(context.Context) (int64, error)
	Settings(context.Context) (Settings, error)
	SaveSettings(context.Context, Settings) error
	Close() error
}
