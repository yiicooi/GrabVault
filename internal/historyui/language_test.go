package historyui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/testutil"
)

func TestEnglishHistoryPreservesClipboardAndNotes(t *testing.T) {
	previous := l10n.Language()
	l10n.SetLanguage("en")
	t.Cleanup(func() { l10n.SetLanguage(previous) })
	a := New(Config{})
	// These strings match catalog entries, so accidental translation of user data is detectable.
	a.selected, a.previewID, a.previewText, a.status = 0, 1, "保存设置", "本地记录已开启"
	a.items = []history.Entry{{ID: 1, Kind: history.Text, Category: history.Words, Name: "设置", Note: "复制", Used: time.Now()}}
	a.counts = history.CategoryCounts{history.Words: 1}
	for _, size := range [][2]int{{1000, 680}, {800, 500}} {
		tt := ui.NewTester(a.view, float32(size[0]), float32(size[1]))
		for _, label := range []string{"Settings", "Region capture", "Full-screen capture", "Copy content", "Delete record", "Filter Favorites", "History list panel", "Content preview panel"} {
			r, ok := tt.Find(label)
			if !ok || r.X+r.W > float32(size[0])+1 || r.Y+r.H > float32(size[1])+1 {
				t.Fatalf("English control %q missing or clipped: %+v", label, r)
			}
		}
		if !tt.HasText("设置") || !tt.HasText("复制") || a.previewText != "保存设置" {
			t.Fatal("clipboard or note content was translated")
		}
		if !tt.HasText("Local recording enabled") {
			t.Fatal("status did not translate")
		}
		if size[0] == 1000 {
			testutil.WritePreview(t, tt.Image(), "history-english.png")
		}
	}
}
