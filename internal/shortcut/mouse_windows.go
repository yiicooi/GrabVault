//go:build windows

package shortcut

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const MouseSupported = true

var mouseUser = windows.NewLazySystemDLL("user32.dll")
var setMouseHook = mouseUser.NewProc("SetWindowsHookExW")
var unhookMouse = mouseUser.NewProc("UnhookWindowsHookEx")
var nextMouseHook = mouseUser.NewProc("CallNextHookEx")
var mouseKeyState = mouseUser.NewProc("GetAsyncKeyState")

type mouseEvent struct {
	X, Y              int32
	Data, Flags, Time uint32
	Extra             uintptr
}

// Configure and Close run on MyGo's UI thread, which also receives the hook.
// Only explicitly bound button combinations are intercepted. No cursor motion
// or input history is retained, and actions are posted after releasing a button.
type Mouse struct {
	Post           func(func())
	generation     uint64
	hook, callback uintptr
	bindings       []MouseBinding
	pressed        map[string]func()
}

func (m *Mouse) Configure(bindings []MouseBinding) error {
	if len(bindings) == 0 {
		m.Close()
		return nil
	}
	if m.hook == 0 {
		if m.callback == 0 {
			m.callback = syscall.NewCallback(m.handle)
		}
		hook, _, err := setMouseHook.Call(14, m.callback, 0, 0) // WH_MOUSE_LL
		if hook == 0 {
			return fmt.Errorf("无法注册鼠标快捷键：%w", err)
		}
		m.hook = hook
	}
	m.generation++
	m.bindings = append([]MouseBinding(nil), bindings...)
	m.pressed = make(map[string]func())
	return nil
}
func (m *Mouse) Close() {
	if m.hook != 0 {
		unhookMouse.Call(m.hook)
		m.hook = 0
	}
	m.generation++
	m.bindings = nil
	m.pressed = nil
}
func mouseModifiers() Modifiers {
	var mods Modifiers
	for _, key := range []struct {
		vk  uintptr
		mod Modifiers
	}{{0x11, Ctrl}, {0x12, Alt}, {0x10, Shift}, {0x5b, Super}, {0x5c, Super}} {
		held, _, _ := mouseKeyState.Call(key.vk)
		if held&0x8000 != 0 {
			mods |= key.mod
		}
	}
	return mods
}

// NewCallback accepts pointer arguments, so keep LPARAM as a pointer across
// the callback boundary instead of reconstructing one from a stored uintptr.
func (m *Mouse) handle(code, message uintptr, event *mouseEvent) uintptr {
	if int32(code) >= 0 && event != nil {
		if event.Flags&1 == 0 { // Ignore injected input.
			name, down := mouseMessage(message, event.Data)
			if name != "" {
				if down {
					binding := Binding{Mods: mouseModifiers(), Key: name}
					for _, candidate := range m.bindings {
						if candidate.Binding == binding {
							m.pressed[name] = candidate.Run
							return 1
						}
					}
				} else if run, ok := m.pressed[name]; ok {
					delete(m.pressed, name)
					if run != nil && m.Post != nil {
						generation := m.generation
						m.Post(func() {
							if m.hook != 0 && m.generation == generation {
								run()
							}
						})
					}
					return 1
				}
			}
		}
	}
	result, _, _ := nextMouseHook.Call(0, code, message, uintptr(unsafe.Pointer(event)))
	return result
}
func mouseMessage(message uintptr, data uint32) (string, bool) {
	switch message {
	case 0x201, 0x202:
		return "MouseLeft", message == 0x201
	case 0x204, 0x205:
		return "MouseRight", message == 0x204
	case 0x207, 0x208:
		return "MouseMiddle", message == 0x207
	case 0x20b, 0x20c:
		if data>>16 == 1 {
			return "MouseBack", message == 0x20b
		}
		if data>>16 == 2 {
			return "MouseForward", message == 0x20b
		}
	}
	return "", false
}
