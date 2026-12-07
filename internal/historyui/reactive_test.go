package historyui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAsyncPreviewUpdatesWithoutRemountingSearch(t *testing.T) {
	a, e, _ := actionTestApp(t)
	var jobs []func()
	a.config.Task = func(fn func()) { jobs = append(jobs, fn) }
	a.previewID = 0
	a.previewText = ""
	tt := ui.NewTester(a.view, 1000, 680)
	if len(jobs) != 1 {
		t.Fatalf("initial preview jobs=%d, want 1", len(jobs))
	}
	if err := tt.Click("搜索历史"); err != nil {
		t.Fatal(err)
	}
	search := a.search
	jobs[0]()
	tt.Frame()
	if a.previewID != e.ID || a.previewText != "操作测试内容" || !tt.HasText("操作测试内容") || !tt.Focused("搜索历史") || a.search != search {
		t.Fatalf("asynchronous preview failed or remounted search: preview=%d %q focused=%t", a.previewID, a.previewText, tt.Focused("搜索历史"))
	}
	tt.Type("操作")
	if a.query != "操作" || !tt.Focused("搜索历史") {
		t.Fatalf("search stopped accepting continuous input: %q", a.query)
	}
	a.Release()
	if a.list != nil || a.search.Valid() {
		t.Fatal("released controller retained UI elements")
	}

}
