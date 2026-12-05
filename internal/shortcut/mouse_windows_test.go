//go:build windows

package shortcut

import (
	"syscall"
	"testing"
	"unsafe"
)

// Exercise the same native callback ABI as WH_MOUSE_LL without installing a
// global hook or depending on a physical mouse or an interactive desktop.
func TestMouseCallbackReceivesNativeEventPointer(t *testing.T) {
	var pending []func()
	runs := 0
	m := Mouse{
		hook:    1,
		Post:    func(fn func()) { pending = append(pending, fn) },
		pressed: map[string]func(){"MouseForward": func() { runs++ }},
	}
	callback := syscall.NewCallback(m.handle)
	event := mouseEvent{X: 120, Y: -30, Data: 2 << 16}
	result, _, _ := syscall.SyscallN(callback, 0, 0x20c, uintptr(unsafe.Pointer(&event))) // WM_XBUTTONUP
	if result != 1 || len(m.pressed) != 0 || len(pending) != 1 || runs != 0 {
		t.Fatalf("native release was not consumed and deferred: result=%d pressed=%d pending=%d runs=%d", result, len(m.pressed), len(pending), runs)
	}
	pending[0]()
	if runs != 1 {
		t.Fatalf("release callback ran %d times, want 1", runs)
	}
}
