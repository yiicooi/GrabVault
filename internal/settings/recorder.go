package settings

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/shortcut"
)

func (a *Controller) shortcutRow(id, title string, value *string) {
	c := ui.Current()
	ui.Column().Style(s.Gap(7), s.Width(s.Fill)).Children(func() {
		ui.Text(a.tr(title)).Style(s.FontSize(12), s.FontWeight(550))
		ui.Row().Style(s.Gap(8)).Children(func() {
			field := ui.ButtonBase().Key(id).Label(a.tr(title+"快捷键")).Focusable().Style(s.Cursor(s.CursorPointer), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(36), s.Padding(0, 10, 0, 10), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Disabled(func() bool {
				a.state.Track()
				return a.saving || a.updateInstalling
			})
			field.Style(s.Dynamic(func() s.Attr {
				a.state.Track()
				if a.recording == id {
					return s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.08)))
				}
				return s.Of(s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background))
			}))

			field.OnKey(func(ev ui.KeyEvent) bool {
				defer a.state.Refresh()
				return a.recordInput(id, ui.InputEvent{Kind: ui.InputKeyDown, Key: ev.Key, Physical: ev.Physical, Mods: ev.Mods, Repeat: ev.Repeat})
			}).OnKeyUp(func(ev ui.KeyEvent) bool {
				defer a.state.Refresh()
				return a.recordInput(id, ui.InputEvent{Kind: ui.InputKeyUp, Key: ev.Key, Physical: ev.Physical, Mods: ev.Mods})
			}).OnPointer(func(ev ui.PointerEvent) {
				defer a.state.Refresh()
				kind := ui.InputPointerDown
				if ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel {
					kind = ui.InputPointerUp
				}
				if ev.Kind != ui.PointerMove {
					a.recordInput(id, ui.InputEvent{Kind: kind, Button: ev.Button, Mods: ev.Mods, Canceled: ev.Kind == ui.PointerCancel})
				}
			}).OnClick(func() {
				defer a.state.Refresh()
				if a.ignoreRecordClick == id {
					a.ignoreRecordClick = ""
					return
				}
				if a.recording == id {
					return
				}
				a.stopRecording(false)
				a.recording = id
				a.recordUntil = c.Now().Add(15 * time.Second)
				a.recordValue = ""
				a.status = "请按下键盘组合键或鼠标按键"
				a.config.RecordingChanged(true)
				field.Focus()
				deadline := a.recordUntil
				c.After(15*time.Second, func() {
					defer a.state.Refresh()
					if a.recording == id && a.recordUntil == deadline {
						a.stopRecording(false)
						a.state.Refresh()
					}
				})
				a.state.Refresh()
			})

			field.Children(func() {
				ui.Text(func() string {
					a.state.Track()
					if a.recording == id {
						return a.tr("请按下快捷键…")
					}
					return *value
				}).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(s.Palette.Text))
			})
			ui.Button(a.tr("恢复默认")).Label(a.tr("恢复默认："+title)).Style(s.FontSize(11), s.Height(36), s.Padding(0, 9, 0, 9)).Disabled(func() bool {
				a.state.Track()
				return a.saving || a.updateInstalling
			}).OnClick(func() {
				defer a.state.Refresh()
				a.stopRecording(false)
				defaults := history.DefaultSettings()
				if id == "history" {
					*value = defaults.HistoryShortcut
				} else {
					*value = defaults.CaptureShortcut
				}
				a.status = ""
			})
		})
	})
}
func (a *Controller) stopRecording(commit bool) {
	defer a.state.Refresh()
	if a.recording == "" {
		return
	}
	if commit && a.recordValue != "" {
		if a.recording == "history" {
			a.draft.HistoryShortcut = a.recordValue
		} else {
			a.draft.CaptureShortcut = a.recordValue
		}
	}
	a.recording = ""
	a.recordValue = ""
	a.status = ""
	a.config.RecordingChanged(false)
}
func modifiers(m ui.Modifiers) shortcut.Modifiers {
	var result shortcut.Modifiers
	for _, entry := range []struct {
		ui     ui.Modifiers
		target shortcut.Modifiers
	}{{ui.Ctrl, shortcut.Ctrl}, {ui.Alt, shortcut.Alt}, {ui.Shift, shortcut.Shift}, {ui.Super, shortcut.Super}} {
		if m&entry.ui != 0 {
			result |= entry.target
		}
	}
	return result
}
func keyName(key ui.Key) string {
	for i := 0; i < 26; i++ {
		if key == ui.KeyA+ui.Key(i) {
			return string(rune('A' + i))
		}
	}
	for i := 0; i < 10; i++ {
		if key == ui.Key0+ui.Key(i) {
			return fmt.Sprint(i)
		}
	}
	for i := 0; i < 12; i++ {
		if key == ui.KeyF1+ui.Key(i) {
			return fmt.Sprintf("F%d", i+1)
		}
	}
	return map[ui.Key]string{ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeySpace: "Space", ui.KeyBackspace: "Backspace", ui.KeyDelete: "Delete", ui.KeyInsert: "Insert", ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown", ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyLeft: "Left", ui.KeyRight: "Right", ui.KeyBack: "MouseBack", ui.KeyForward: "MouseForward", ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/", ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeyBackquote: "`"}[key]
}
func (a *Controller) recordInput(id string, event ui.InputEvent) bool {
	defer a.state.Refresh()
	if a.recording != id {
		return false
	}
	switch event.Kind {
	case ui.InputKeyDown:
		if event.Key == ui.KeyEscape {
			a.stopRecording(false)
			return true
		}
		if event.Repeat {
			return true
		}
		key := event.Key
		if key == ui.KeyUnknown {
			key = event.Physical
		}
		name := keyName(key)
		if name == "" {
			return true
		}
		a.recordCandidate(shortcut.Binding{Mods: modifiers(event.Mods), Key: name})
		return true
	case ui.InputKeyUp:
		key := event.Key
		if key == ui.KeyUnknown {
			key = event.Physical
		}
		if a.recordValue != "" && keyName(key) != "" {
			a.stopRecording(true)
		}
		return true
	case ui.InputPointerDown:
		name := map[int]string{0: "MouseLeft", 1: "MouseRight", 2: "MouseMiddle"}[event.Button]
		if name != "" {
			a.recordCandidate(shortcut.Binding{Mods: modifiers(event.Mods), Key: name})
		}
		return true
	case ui.InputPointerUp:
		if event.Canceled {
			a.stopRecording(false)
			return true
		}
		if a.recordValue != "" {
			// The UI also emits a click for this primary-button release.
			// Do not let completing a mouse binding start recording again.
			if event.Button == 0 {
				a.ignoreRecordClick = id
			}
			a.stopRecording(true)
		}
		return true
	}
	return false
}
func (a *Controller) recordCandidate(binding shortcut.Binding) {
	defer a.state.Refresh()
	a.recordValue = ""
	parsed, err := shortcut.Parse(binding.String())
	if err == nil && parsed.Mouse() && !shortcut.MouseSupported {
		a.status = "鼠标全局快捷键当前仅支持 Windows"
		return
	}
	if err != nil {
		a.status = err.Error()
		return
	}
	other := a.draft.CaptureShortcut
	if a.recording == "capture" {
		other = a.draft.HistoryShortcut
	}
	if previous, e := shortcut.Parse(other); e == nil && previous == parsed {
		a.status = "请设置两个不同的快捷键"
		return
	}
	a.recordValue = parsed.String()
	a.status = strings.ReplaceAll(parsed.String(), "+", " + ")
}
