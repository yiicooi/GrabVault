package clipboard

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

type monitorStore struct {
	history.HistoryStore
	err error
}

func (s *monitorStore) Add(_ context.Context, c history.Content) (history.Entry, error) {
	return history.Entry{ID: 17, Text: string(c.Data)}, s.err
}

type changingSource struct {
	*testutil.MemoryClipboard
	remaining atomic.Int32
}

func (s *changingSource) Read(ctx context.Context) (history.Content, error) {
	if s.remaining.Add(-1) >= 0 {
		return history.Content{}, ErrChanged
	}
	return s.MemoryClipboard.Read(ctx)
}
func TestMonitorRetriesChangedClipboardAndReportsPersistence(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "records", true: "capacity error"}[fail], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			source := &changingSource{MemoryClipboard: &testutil.MemoryClipboard{}}
			source.remaining.Store(1)
			store := &monitorStore{}
			if fail {
				store.err = history.ErrCapacity
			}
			type result struct {
				entry history.Entry
				err   error
			}
			results := make(chan result, 1)
			m := NewMonitor(ctx, source, store, func(e history.Entry, err error) { results <- result{e, err} })
			m.Watch()
			done := make(chan struct{})
			go func() { defer close(done); m.Run() }()
			defer func() {
				m.Close()
				cancel()
				select {
				case <-done:
				case <-time.After(3 * time.Second):
					t.Error("monitor didn't stop")
				}
			}()
			if err := source.Write(ctx, history.Content{Kind: history.Text, Data: []byte("重试后的内容")}); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-results:
				if got.entry.ID != 17 || got.entry.Text != "重试后的内容" || !errors.Is(got.err, store.err) {
					t.Fatalf("incorrect persisted result: %+v", got)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("clipboard change wasn't retried")
			}
		})
	}
}
func TestMonitorPauseAndUnsubscribe(t *testing.T) {
	ctx := context.Background()
	source := &testutil.MemoryClipboard{}
	m := NewMonitor(ctx, source, &monitorStore{}, nil)
	m.Watch()
	m.Watch() // Idempotent subscription.
	m.SetPaused(true)
	_ = source.Write(ctx, history.Content{Kind: history.Text, Data: []byte("暂停期间")})
	if len(m.events) != 0 {
		t.Fatal("paused events were queued")
	}
	m.SetPaused(false)
	_ = source.Write(ctx, history.Content{Kind: history.Text, Data: []byte("恢复后")})
	if len(m.events) != 1 {
		t.Fatal("resuming didn't accept new events")
	}
	<-m.events
	m.Close()
	m.Close()
	_ = source.Write(ctx, history.Content{Kind: history.Text, Data: []byte("取消订阅后")})
	if len(m.events) != 0 {
		t.Fatal("closed monitor still receives events")
	}
}
