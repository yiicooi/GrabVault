package historyui

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
)

func TestLatestCopyVisibleBehindManyPinnedEntries(t *testing.T) {
	a, first, _ := actionTestApp(t)
	if err := a.config.Store.Pin(a.config.Context, first.ID, true); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 120; i++ {
		e, err := a.config.Store.Add(a.config.Context, history.Content{Kind: history.Text, Data: []byte(fmt.Sprintf("置顶记录%d", i))})
		if err != nil {
			t.Fatal(err)
		}
		if err := a.config.Store.Pin(a.config.Context, e.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	e, err := a.config.Store.Add(a.config.Context, history.Content{Kind: history.Text, Data: []byte("最新复制，应当默认选中并显示")})
	if err != nil {
		t.Fatal(err)
	}
	a.filter, a.collection, a.query = "图片", "收藏", "旧搜索"
	a.copiedEntry(e.ID)
	if a.pageStart != 100 || a.items[a.selected].ID != e.ID {
		t.Fatal("newest copy was hidden behind pinned pages")
	}
	tt := ui.NewTester(a.view, float32(1000), float32(680))
	tt.Frame()
	label := "历史记录 " + strconv.Itoa(a.pageStart+a.selected+1)
	r, ok := tt.Find(label)
	if !ok || r.Y < 0 || r.Y+r.H > 680 || a.previewID != e.ID || a.previewText != "最新复制，应当默认选中并显示" {
		t.Fatalf("latest copy isn't visible with its preview: %+v preview=%d %q", r, a.previewID, a.previewText)
	}
	rows, err := a.config.Store.List(a.config.Context, history.Query{Limit: 100})
	if err != nil || !rows[0].Pinned {
		t.Fatal("revealing copied items changed pinned ordering", err)
	}
	// A fresh application has no in-memory copied id and locates latest use.
	a.latestCopiedID = 0
	a.prepareLatestHistory()
	a.reload(true)
	if a.items[a.selected].ID != e.ID {
		t.Fatal("opening without a pending copy didn't select the latest stored item")
	}
}
