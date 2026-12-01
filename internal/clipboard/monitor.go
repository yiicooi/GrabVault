package clipboard

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"

	"grabvault/internal/history"
)

type Recorder interface {
	Add(context.Context, history.Content) (history.Entry, error)
}

// Monitor persists new clipboard events; it never opens or updates a window.
// Changed runs on the worker and lets the owner dispatch results to its UI.
type Monitor struct {
	ctx     context.Context
	source  ClipboardSource
	store   Recorder
	changed func(history.Entry, error)
	events  chan struct{}
	paused  atomic.Bool
	mu      sync.Mutex
	off     func()
}

func NewMonitor(ctx context.Context, source ClipboardSource, store Recorder, changed func(history.Entry, error)) *Monitor {
	return &Monitor{ctx: ctx, source: source, store: store, changed: changed, events: make(chan struct{}, 1)}
}

// Watch starts event delivery. Run should then be owned by the app's task group.
func (m *Monitor) Watch() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.off == nil {
		m.off = m.source.Watch(m.Notify)
	}
}
func (m *Monitor) Close() {
	m.mu.Lock()
	off := m.off
	m.off = nil
	m.mu.Unlock()
	if off != nil {
		off()
	}
}
func (m *Monitor) Paused() bool          { return m.paused.Load() }
func (m *Monitor) SetPaused(paused bool) { m.paused.Store(paused) }
func (m *Monitor) Notify() {
	if m.Paused() {
		return
	}
	select {
	case m.events <- struct{}{}:
	default:
	}
}
func (m *Monitor) Run() {
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-m.events:
			if m.Paused() {
				continue
			}
			content, err := m.source.Read(m.ctx)
			if err != nil {
				if errors.Is(err, mygo.ErrClipboardChanged) || errors.Is(err, ErrChanged) {
					m.Notify()
				}
				continue
			}
			if m.Paused() || m.ctx.Err() != nil {
				continue
			}
			entry, err := m.store.Add(m.ctx, content)
			if m.changed != nil {
				m.changed(entry, err)
			}
		}
	}
}
