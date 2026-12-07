package uikit

import "github.com/egoist/mygo/ui"

// State publishes controller changes to retained views. Controllers keep their
// domain state independent of the UI; bindings subscribe only while mounted.
type State struct{ revision *ui.Signal[uint64] }

func (s *State) Mount() {
	if s.revision == nil {
		s.revision = ui.NewSignal(uint64(0))
	}
}
func (s *State) Track() { s.Mount(); s.revision.Get() }
func (s *State) Refresh() {
	if s.revision != nil {
		s.revision.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// Bind connects a mounted control's signal to controller-owned state. Watch's
// apply phase synchronizes writes without creating effects that write signals.
func Bind[T comparable](state *State, value *T) *ui.Signal[T] {
	state.Mount()
	signal := ui.NewSignal(*value)
	ui.Watch(func() T { state.Track(); return *value }, func(v, _ T) { signal.Set(v) })
	ui.Watch(signal.Get, func(v, _ T) {
		if *value != v {
			*value = v
			state.Refresh()
		}
	})
	return signal
}

// Pointer keeps the gesture state machine shared by mouse, pen and touch.
func Pointer(el ui.Element, fn func(ui.PointerEvent) bool) ui.Element {
	return el.OnPointer(func(ev ui.PointerEvent) { fn(ev) }).OnPointerMove(func(x, y float32) { fn(ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y}) })
}

func Dynamic[K comparable](state *State, key func() K, view func()) {
	ui.DynamicOn(func() K { state.Track(); return key() }, func(_ K) { view() })
}

// Reset detaches a released controller from its old mounted views.
func (s *State) Reset() { s.revision = nil }
