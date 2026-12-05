// Package shortcut describes keyboard and mouse activation bindings.
package shortcut

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
)

type Modifiers uint8

const (
	Ctrl Modifiers = 1 << iota
	Alt
	Shift
	Super
)

type Binding struct {
	Mods Modifiers
	Key  string
}

func (b Binding) Mouse() bool { return strings.HasPrefix(b.Key, "Mouse") }
func (b Binding) String() string {
	var parts []string
	for _, m := range []struct {
		bit  Modifiers
		name string
	}{{Ctrl, "Ctrl"}, {Alt, "Alt"}, {Shift, "Shift"}, {Super, "Super"}} {
		if b.Mods&m.bit != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, b.Key), "+")
}

var keys = map[string]string{
	"enter": "Enter", "return": "Enter", "tab": "Tab", "space": "Space", "backspace": "Backspace", "delete": "Delete", "del": "Delete", "insert": "Insert", "ins": "Insert", "escape": "Escape", "esc": "Escape", "up": "Up", "down": "Down", "left": "Left", "right": "Right", "home": "Home", "end": "End", "pageup": "PageUp", "pagedown": "PageDown", "plus": "Plus", "printscreen": "PrintScreen",
	"mouseleft": "MouseLeft", "mouseright": "MouseRight", "mousemiddle": "MouseMiddle", "mouseback": "MouseBack", "mouseforward": "MouseForward",
}

func Parse(text string) (Binding, error) {
	var b Binding
	parts := strings.Split(strings.TrimSpace(text), "+")
	for i, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if i < len(parts)-1 {
			switch p {
			case "ctrl", "control":
				b.Mods |= Ctrl
			case "alt", "option":
				b.Mods |= Alt
			case "shift":
				b.Mods |= Shift
			case "super", "win", "meta", "command", "cmd":
				b.Mods |= Super
			case "cmdorctrl", "commandorcontrol":
				if runtime.GOOS == "darwin" {
					b.Mods |= Super
				} else {
					b.Mods |= Ctrl
				}
			default:
				return b, fmt.Errorf("不支持的快捷键：%s", text)
			}
		} else {
			b.Key = keys[p]
			if len(p) == 1 && strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789-=[]\\;',./`", rune(p[0])) {
				b.Key = strings.ToUpper(p)
			}
			if strings.HasPrefix(p, "f") {
				n, err := strconv.Atoi(p[1:])
				if err == nil && n >= 1 && n <= 24 {
					b.Key = fmt.Sprintf("F%d", n)
				}
			}
		}
	}
	if b.Key == "" {
		return b, fmt.Errorf("请按下完整的快捷键")
	}
	if b.Mods == 0 && (b.Key == "MouseLeft" || b.Key == "MouseRight") {
		return b, fmt.Errorf("鼠标左键或右键需搭配 Ctrl、Alt、Shift 或 Super")
	}
	if b.Mods == 0 && !b.Mouse() && !strings.HasPrefix(b.Key, "F") && b.Key != "PrintScreen" {
		return b, fmt.Errorf("键盘快捷键需搭配修饰键，或使用功能键")
	}
	return b, nil
}

type MouseBinding struct {
	Binding Binding
	Run     func()
}
