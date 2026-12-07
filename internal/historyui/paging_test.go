package historyui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

type pagingStore struct {
	history.HistoryStore
	rows                   []history.Entry
	queries                []history.Query
	usageCalls, countCalls int
	fail                   bool
}

func (s *pagingStore) matches(q history.Query) []history.Entry {
	var rows []history.Entry
	for _, e := range s.rows {
		if q.Category != "" && e.Category != q.Category || q.Favorite && !e.Favorite || q.Pinned && !e.Pinned || q.Noted && e.Note == "" || q.Search != "" && !strings.Contains(e.Name, q.Search) {
			continue
		}
		rows = append(rows, e)
	}
	return rows
}

func (s *pagingStore) List(ctx context.Context, q history.Query) ([]history.Entry, error) {
	s.queries = append(s.queries, q)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.fail {
		return nil, errors.New("test read failure")
	}
	rows := s.matches(q)
	start := min(q.Offset, len(rows))
	return append([]history.Entry(nil), rows[start:min(start+q.Limit, len(rows))]...), nil
}

func (s *pagingStore) Position(ctx context.Context, q history.Query, id int64) (int, error) {
	if err := ctx.Err(); err != nil {
		return -1, err
	}
	if s.fail {
		return -1, errors.New("test read failure")
	}
	rows := s.matches(q)
	if id == 0 && len(rows) > 0 {
		id = rows[0].ID
		for _, e := range rows {
			if e.ID > id {
				id = e.ID
			}
		}
	}
	for i, e := range rows {
		if e.ID == id {
			return i, nil
		}
	}
	return -1, nil
}

func (s *pagingStore) Counts(_ context.Context, q history.Query) (history.CategoryCounts, error) {
	s.countCalls++
	q.Category = ""
	counts := history.CategoryCounts{}
	for _, e := range s.matches(q) {
		counts[e.Category]++
	}
	return counts, nil
}

func (s *pagingStore) Usage(context.Context) (int64, error) { s.usageCalls++; return 0, nil }

func (s *pagingStore) ReadPreview(context.Context, int64) (history.Content, error) {
	return history.Content{Kind: history.Text, Data: []byte("分页预览")}, nil
}

func pagingTestApp(n int) (*Controller, *pagingStore) {
	s := &pagingStore{}
	for i := 1; i <= n; i++ {
		s.rows = append(s.rows, history.Entry{ID: int64(i), Name: fmt.Sprintf("记录 %d", i), Kind: history.Text, Category: history.Words})
	}
	a := New(Config{Context: context.Background(), Store: s})
	return a, s
}

func TestPagingWindowIsBoundedAndCanReturnWithoutGaps(t *testing.T) {
	a, s := pagingTestApp(655)
	a.reload(true)
	check := func() {
		t.Helper()
		if len(a.items) > historyWindowSize {
			t.Fatal("unbounded list cache")
		}
		for i, e := range a.items {
			if e.ID != int64(a.pageStart+i+1) {
				t.Fatalf("duplicate/gap at offset %d: %d", a.pageStart+i, e.ID)
			}
		}
	}
	if len(a.items) != 100 || !a.hasMore {
		t.Fatal("initial load isn't one bounded page")
	}
	for a.hasMore {
		a.loadHistoryPage(1)
		check()
	}
	if len(a.items) != 500 || a.pageStart != 155 {
		t.Fatal("wrong final partial page", len(a.items), a.pageStart)
	}
	queries := len(s.queries)
	a.loadHistoryPage(1)
	if len(s.queries) != queries {
		t.Fatal("requested beyond EOF")
	}
	for a.pageStart > 0 {
		a.loadHistoryPage(-1)
		check()
	}
	for a.hasMore {
		a.loadHistoryPage(1)
		check()
	}
	if s.usageCalls != 1 || s.countCalls != 1 {
		t.Fatal("paging unnecessarily scans usage/counts", s.usageCalls, s.countCalls)
	}
	for _, q := range s.queries {
		if q.Limit > 101 {
			t.Fatal("page request isn't bounded", q)
		}
	}
}

func TestPagingCancelsOldFilterAndPreventsDuplicateRequests(t *testing.T) {
	a, s := pagingTestApp(250)
	s.rows[0].Category = history.Links
	var jobs []func()
	a.config.Task = func(fn func()) { jobs = append(jobs, fn) }
	a.reload(true)
	a.loadHistoryPage(1)
	if len(jobs) != 1 {
		t.Fatal("duplicate pending page load")
	}
	a.filter = "链接"
	a.reload(true)
	jobs[0]()
	if !a.loading || len(a.items) != 0 {
		t.Fatal("stale result changed the current filter")
	}
	jobs[1]()
	if a.loading || a.pageError != "" || len(a.items) != 1 || a.items[0].Category != history.Links {
		t.Fatal("latest filter did not win", a.items)
	}
}

func TestPagingFailureCanBeRetried(t *testing.T) {
	a, s := pagingTestApp(150)
	s.fail = true
	a.reload(true)
	if a.loading || a.pageError == "" {
		t.Fatal("load failure lost its retry state")
	}
	s.fail = false
	a.loadHistoryPage(a.pageRetry)
	if a.loading || a.pageError != "" || len(a.items) != 100 {
		t.Fatal("retry did not restore loading", a.pageError)
	}
}

func TestHistoryTabClicksKeepSelectionAndCollectionScope(t *testing.T) {
	a, s := pagingTestApp(4)
	s.rows[1].Category, s.rows[1].Favorite = history.Links, true
	s.rows[2].Category = history.Links
	s.rows[3].Category = history.Code
	a.reload(true)
	tt := ui.NewTester(a.view, float32(1000), float32(680))
	if err := tt.Click("链接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.items) != 2 || a.selected != 0 || a.items[a.selected].ID != 2 {
		t.Fatal("new filter lost its selection", a.selected, a.items)
	}
	if err := tt.Click("筛选收藏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.items) != 1 || a.items[0].ID != 2 || a.counts.Total() != 1 {
		t.Fatal("collection didn't combine with type filtering")
	}
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	if a.collection != "收藏" || len(a.items) != 1 {
		t.Fatal("type tab reset the collection scope")
	}
	if err := tt.Click("筛选收藏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.items) != 4 || a.counts.Total() != 4 {
		t.Fatal("collection could not be cleared")
	}
}

func TestHistoryTabsScrollbarGutterAndScrollPagination(t *testing.T) {
	a, _ := pagingTestApp(250)
	a.reload(true)
	tt := ui.NewTester(a.view, float32(1000), float32(680))
	if !tt.HasText("全部 250") || !tt.HasText("文字 250") {
		t.Fatal("tab counts aren't from the whole result set")
	}
	search, _ := tt.Find("搜索历史")
	for _, label := range []string{"全部", "文字", "链接", "图片", "代码", "文件"} {
		r, ok := tt.Find(label)
		if !ok || r.X < search.X+search.W || r.Y < search.Y || r.Y+r.H > search.Y+search.H || r.X+r.W > 1000 {
			t.Fatalf("filter %s isn't beside search or is clipped: %+v", label, r)
		}
	}
	for _, label := range []string{"全部记录", "筛选收藏", "筛选备注", "筛选置顶"} {
		r, ok := tt.Find(label)
		if !ok || r.Y+r.H > search.Y || r.X+r.W > 1000 {
			t.Fatalf("collection %s isn't above search or is clipped: %+v", label, r)
		}
	}
	pane, _ := tt.Find("历史列表面板")
	card, ok := tt.Find("历史记录 1")
	if !ok || card.X+card.W > pane.X+pane.W-18 {
		t.Fatal("record card intrudes into the scrollbar gutter", card)
	}
	if _, ok = tt.Find("记录序号 1"); !ok {
		t.Fatal("ordinal is missing")
	}
	if len(a.items) != 100 {
		t.Fatal("first frame eagerly loaded more pages")
	}
	for i := 0; i < 20 && len(a.items) == 100; i++ {
		tt.Scroll(ui.Point{X: 100, Y: 300}, 0, 600)
		tt.Frame()
	}
	if len(a.items) != 200 {
		t.Fatal("scrolling near the end did not load exactly one page", len(a.items))
	}
	testutil.WritePreview(t, tt.Image(), "history-paged.png")
	for _, size := range [][2]int{{800, 500}, {1000, 680}} {
		a.counts = history.CategoryCounts{history.Words: 100000, history.Links: 100000, history.Pictures: 100000, history.Code: 100000, history.FilePaths: 100000}
		a.list = nil
		tt = ui.NewTester(a.view, float32(size[0]), float32(size[1]))
		for _, label := range []string{"搜索历史", "全部", "文字", "链接", "图片", "代码", "文件", "全部记录", "筛选收藏", "筛选备注", "筛选置顶", "复制内容"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+1 || r.Y+r.H > float32(size[1])+1 {
				t.Fatalf("%s clipped at %v: %+v", label, size, r)
			}
		}
		search, _ := tt.Find("搜索历史")
		firstType, _ := tt.Find("全部")
		if search.W < 180 || search.X+search.W > firstType.X {
			t.Fatalf("large counts squeeze search or overlap its filters at %v: %+v %+v", size, search, firstType)
		}
	}
}

func TestCopiedEntryClearsFiltersAndRevealsItsPage(t *testing.T) {
	a, _ := pagingTestApp(655)
	a.reload(true)
	a.selected = 25
	a.filter, a.collection, a.query = "图片", "收藏", "不匹配的搜索"
	a.copiedEntry(623)
	if a.filter != "全部" || a.collection != "" || a.query != "" || a.pageStart != 600 || a.items[a.selected].ID != 623 || a.revealCopied {
		t.Fatalf("copy wasn't revealed: page=%d selected=%d query=%+v", a.pageStart, a.selected, a.historyQuery())
	}
	tt := ui.NewTester(a.view, float32(1000), float32(680))
	tt.Frame()
	r, ok := tt.Find("历史记录 623")
	if !ok || r.Y < 0 || r.Y+r.H > 680 || a.previewID != 623 {
		t.Fatalf("new copy isn't visible/previewed: %+v, preview=%d", r, a.previewID)
	}
}

func TestNewestCopyWinsPendingPageLoads(t *testing.T) {
	a, _ := pagingTestApp(655)
	var jobs []func()
	a.config.Task = func(fn func()) { jobs = append(jobs, fn) }
	a.copiedEntry(201)
	a.copiedEntry(622)
	jobs[0]()
	if !a.revealCopied || len(a.items) != 0 {
		t.Fatal("stale result consumed the new copy request")
	}
	jobs[1]()
	if a.items[a.selected].ID != 622 || a.latestCopiedID != 622 || a.revealCopied {
		t.Fatal("latest copy didn't win")
	}
}

func TestCopySelectionRetriesAndMissingEntryFallsBack(t *testing.T) {
	a, s := pagingTestApp(250)
	s.fail = true
	a.copiedEntry(213)
	if a.pageError == "" || !a.revealCopied {
		t.Fatal("failed load lost the copy selection")
	}
	s.fail = false
	a.loadHistoryPage(a.pageRetry)
	if a.items[a.selected].ID != 213 || a.revealCopied {
		t.Fatal("retry didn't select the copied entry")
	}
	a.copiedEntry(9999)
	if a.items[a.selected].ID != 250 {
		t.Fatal("deleted copy didn't fall back to the latest available entry")
	}
	a.reload(true) // Ordinary resets start at the first page.
	a.selected = 3
	id := a.items[a.selected].ID
	a.reload(true)
	if a.items[a.selected].ID != id {
		t.Fatal("ordinary refresh stopped preserving manual selection")
	}
}
