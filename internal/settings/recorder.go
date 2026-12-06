package settings

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/shortcut"
)

func (a *Controller) shortcutRow(c *ui.Context, id, title string, value *string) {
	t := c.Theme()
	ui.Column(c).Gap(7).FillWidth().Children(func() {
		ui.Text(c, a.tr(c, title)).FontSize(12).FontWeight(550)
		ui.Row(c).Gap(8).Children(func() {
			field := ui.ButtonBase(c.Key(id)).Label(a.tr(c, title+"快捷键")).Focusable().Cursor(ui.CursorPointer).Grow(1).Basis(0).MinWidth(0).Height(36).PaddingX(10).Radius(8).Background(t.Background).Border(1, t.Border).Disabled(a.saving || a.updateInstalling)
			if a.recording == id {
				field.Border(1, t.Accent).Background(t.Accent.Alpha(.08))
			}
			field.HandleInput(func(event ui.InputEvent) bool { return a.recordInput(id, event) })
			clicked := field.Clicked()
			ignoreClick := a.ignoreRecordClick == id
			if ignoreClick {
				a.ignoreRecordClick = ""
			}
			if clicked && !ignoreClick && a.recording != id {
				a.stopRecording(false)
				a.recording = id
				a.recordUntil = c.Now().Add(15 * time.Second)
				a.recordValue = ""
				a.status = "请按下键盘组合键或鼠标按键"
				a.config.RecordingChanged(true)
				field.Focus()
			}
			label := *value
			if a.recording == id {
				label = a.tr(c, "请按下快捷键…")
			}
			field.Children(func() { ui.Text(c, label).SingleLine().FontSize(12).TextColor(t.Text) })
			if ui.Button(c, a.tr(c, "恢复默认")).Label(a.tr(c, "恢复默认："+title)).FontSize(11).Height(36).PaddingX(9).Disabled(a.saving || a.updateInstalling).Clicked() {
				a.stopRecording(false)
				defaults := history.DefaultSettings()
				if id == "history" {
					*value = defaults.HistoryShortcut
				} else {
					*value = defaults.CaptureShortcut
				}
				a.status = ""
			}
		})
	})
}
func (a *Controller) stopRecording(commit bool) {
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
			key = event.PhysicalKey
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
			key = event.PhysicalKey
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
