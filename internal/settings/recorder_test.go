package settings

import (
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/shortcut"
	"grabvault/internal/testutil"
)

func TestShortcutRecorderKeyboardCancelAndTimeout(t *testing.T) {
	var transitions []bool
	a := New(Config{RecordingChanged: func(active bool) { transitions = append(transitions, active) }})
	a.section = "shortcuts"
	tt := ui.NewTester(a.view, float32(windowWidth), float32(windowHeight))
	begin := func() {
		t.Helper()
		if err := tt.Click("打开剪贴板历史快捷键"); err != nil {
			t.Fatal(err)
		}
		if a.recording != "history" {
			t.Fatal("click did not start recording")
		}
	}
	begin()
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	if a.draft.HistoryShortcut != "Ctrl+Alt+K" || a.recording != "" {
		t.Fatalf("keyboard recording: %+v, %q", a.draft, a.recording)
	}
	begin()
	tt.Key(0, ui.KeyEscape)
	if a.draft.HistoryShortcut != "Ctrl+Alt+K" || a.recording != "" {
		t.Fatal("cancel changed binding")
	}
	begin()
	tt.Advance(16 * time.Second)
	if a.recording != "" {
		t.Fatal("recording did not time out")
	}
	if !reflect.DeepEqual(transitions, []bool{true, false, true, false, true, false}) {
		t.Fatalf("shortcuts were not suspended/restored: %v", transitions)
	}
	if err := tt.Click("恢复默认：打开剪贴板历史"); err != nil {
		t.Fatal(err)
	}
	if a.draft.HistoryShortcut != history.DefaultSettings().HistoryShortcut {
		t.Fatal("reset failed")
	}
	testutil.WritePreview(t, tt.Image(), "settings-shortcuts.png")
}
func TestShortcutRecorderConflictAndMouse(t *testing.T) {
	a := New(Config{})
	a.recording = "history"
	a.recordCandidate(shortcut.Binding{Mods: shortcut.Ctrl | shortcut.Shift, Key: "A"})
	if a.recordValue != "" || a.status != "请设置两个不同的快捷键" {
		t.Fatal("conflicting shortcut accepted")
	}
	a.recordInput("history", ui.InputEvent{Kind: ui.InputPointerDown, Button: 0})
	if a.recordValue != "" {
		t.Fatal("bare left click accepted")
	}
	a.recordInput("history", ui.InputEvent{Kind: ui.InputPointerDown, Button: 2, Mods: ui.Alt})
	if shortcut.MouseSupported {
		if a.recordValue != "Alt+MouseMiddle" {
			t.Fatalf("mouse not recorded: %q", a.status)
		}
		a.recordInput("history", ui.InputEvent{Kind: ui.InputPointerUp, Button: 2})
		if a.draft.HistoryShortcut != "Alt+MouseMiddle" {
			t.Fatal("mouse binding not committed")
		}
	} else if a.recordValue != "" || a.status != "鼠标全局快捷键当前仅支持 Windows" {
		t.Fatal("unsupported mouse silently accepted")
	}
}
func TestAppearanceAndEnglishSettings(t *testing.T) {
	a := New(Config{})
	a.limitInput, a.settingsMonths = "500", "3"
	tt := ui.NewTester(a.view, float32(windowWidth), float32(windowHeight))
	if err := tt.Click("主题：深色"); err != nil {
		t.Fatal(err)
	}
	if a.draft.Theme != "dark" {
		t.Fatal("theme choice not recorded")
	}
	if err := tt.Click("语言：English"); err != nil {
		t.Fatal(err)
	}
	if a.draft.Language != "en" {
		t.Fatal("language choice not recorded")
	}
	for _, label := range []string{"Settings", "Theme", "Language", "Save settings", "Close"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing English control %q", label)
		}
	}
	testutil.WritePreview(t, tt.Image(), "settings-english-dark.png")
	for _, tab := range []string{"Shortcut settings", "History settings", "Capture settings"} {
		if err := tt.Click(tab); err != nil {
			t.Fatal(err)
		}
		for _, label := range []string{"Save settings", "Close"} {
			r, ok := tt.Find(label)
			if !ok || r.Y+r.H > windowHeight {
				t.Fatalf("footer clipped in %s: %+v", tab, r)
			}
		}
	}
	testutil.WritePreview(t, tt.Image(), "settings-english-capture.png")
}

func TestModifiedMouseBindingDoesNotRestartRecording(t *testing.T) {
	if !shortcut.MouseSupported {
		t.Skip("global mouse binding is Windows-only")
	}
	a := New(Config{})
	a.section = "shortcuts"
	tt := ui.NewTester(a.view, float32(windowWidth), float32(windowHeight))
	if err := tt.Click("打开剪贴板历史快捷键"); err != nil {
		t.Fatal(err)
	}
	r, ok := tt.Find("打开剪贴板历史快捷键")
	if !ok {
		t.Fatal("shortcut field missing")
	}
	tt.Press(r.Center(), ui.Ctrl)
	tt.Release(r.Center())
	if a.recording != "" || a.draft.HistoryShortcut != "Ctrl+MouseLeft" {
		t.Fatalf("mouse release restarted recording: %q, %q", a.recording, a.draft.HistoryShortcut)
	}
	if err := tt.Click("打开剪贴板历史快捷键"); err != nil {
		t.Fatal(err)
	}
	if a.recording != "history" {
		t.Fatal("next click did not start a new recording")
	}
}
