package historyui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
)

type slowHistoryStatistics struct {
	history.HistoryStore
	entered chan struct{}
	resume  chan struct{}
}

func (s *slowHistoryStatistics) Counts(ctx context.Context, q history.Query) (history.CategoryCounts, error) {
	close(s.entered)
	select {
	case <-s.resume:
		return s.HistoryStore.Counts(ctx, q)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestFirstHistoryPageIsVisibleBeforeStatisticsFinish(t *testing.T) {
	testHistoryPageBeforeStatistics(t, 5, false)
}

func TestPagingDoesNotCancelPendingHistoryStatistics(t *testing.T) {
	testHistoryPageBeforeStatistics(t, 250, true)
}

func testHistoryPageBeforeStatistics(t *testing.T, total int, loadNext bool) {
	t.Helper()
	a, store := pagingTestApp(total)
	slow := &slowHistoryStatistics{HistoryStore: store, entered: make(chan struct{}), resume: make(chan struct{})}
	a.config.Store = slow
	var jobs []func()
	a.config.Task = func(fn func()) { jobs = append(jobs, fn) }
	updates := make(chan func(), 4)
	a.config.Update = func(fn func()) { updates <- fn }
	if !loadNext {
		a.PrepareLatest()
	}
	a.Reload()
	done := make(chan struct{})
	go func() { defer close(done); jobs[0]() }()
	var resume sync.Once
	defer func() {
		resume.Do(func() { close(slow.resume) })
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("history load did not stop")
		}
	}()
	select {
	case <-slow.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("statistics did not start")
	}
	select {
	case apply := <-updates:
		apply()
	case <-time.After(time.Second):
		t.Fatal("first page waits for slow statistics instead of being displayed")
	}
	loaded := min(total, historyPageSize)
	if a.loading || len(a.items) != loaded {
		t.Fatalf("page still loading: loading=%t items=%d", a.loading, len(a.items))
	}
	tt := ui.NewTester(a.view, 1000, 680)
	if !tt.HasText("记录 5") {
		t.Fatal("latest history row was not rendered")
	}
	if loadNext {
		nextJob := len(jobs)
		a.loadHistoryPage(1)
		if len(jobs) != nextJob+1 {
			t.Fatal("paging did not start while statistics were pending")
		}
		jobs[nextJob]()
		select {
		case apply := <-updates:
			apply()
		default:
			t.Fatal("next page result missing")
		}
		loaded += historyPageSize
	}
	resume.Do(func() { close(slow.resume) })
	select {
	case apply := <-updates:
		apply()
	case <-time.After(2 * time.Second):
		t.Fatal("statistics result missing")
	}
	tt.Frame()
	if a.counts.Total() != int64(total) || len(a.items) != loaded {
		t.Fatal("statistics replaced the loaded page")
	}
}
