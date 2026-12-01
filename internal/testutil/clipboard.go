package testutil

import (
	"context"
	"sync"

	"grabvault/internal/history"
)

// MemoryClipboard isolates tests from the user's operating system clipboard.
type MemoryClipboard struct {
	mu      sync.Mutex
	value   history.Content
	changed func()
}

func (s *MemoryClipboard) Watch(fn func()) func() {
	s.mu.Lock()
	s.changed = fn
	s.mu.Unlock()
	return func() { s.mu.Lock(); s.changed = nil; s.mu.Unlock() }
}
func (s *MemoryClipboard) Read(context.Context) (history.Content, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value, nil
}
func (s *MemoryClipboard) Write(_ context.Context, c history.Content) error {
	s.mu.Lock()
	s.value = c
	fn := s.changed
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
	return nil
}
func (s *MemoryClipboard) Silence() func() {
	s.mu.Lock()
	fn := s.changed
	s.changed = nil
	s.mu.Unlock()
	return func() { s.mu.Lock(); s.changed = fn; s.mu.Unlock() }
}
