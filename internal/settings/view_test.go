package settings

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/testutil"
)

func TestCaptureVisibilitySettingAndSettingsLayout(t *testing.T) {
	a := New(Config{Directory: `C:\Users\Example\AppData\Local\GrabVault`})
	a.limitInput, a.settingsMonths = "500", "3"
	for _, size := range [][2]int{{580, 700}, {520, 570}} {
		tt := ui.NewTester(a.view, size[0], size[1])
		for _, label := range []string{"保存设置", "关闭"} {
			r, ok := tt.Find(label)
			if !ok || r.Y+r.H > float32(size[1]) {
				t.Fatalf("settings control %q clipped at %v: %+v", label, size, r)
			}
		}
		if size[1] == 700 {
			if err := tt.Click("截图设置"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("截图时隐藏主界面"); err != nil {
				t.Fatal(err)
			}
			if a.draft.HideMainOnCapture {
				t.Fatal("capture checkbox didn't disable hiding")
			}
			if err := tt.Click("截图时隐藏主界面"); err != nil {
				t.Fatal(err)
			}
			if !a.draft.HideMainOnCapture {
				t.Fatal("capture checkbox didn't enable hiding")
			}
			testutil.WritePreview(t, tt.Image(), "settings-capture.png")
		}
	}
}

func TestCopyCloseSettingCanBeToggled(t *testing.T) {
	a := New(Config{})
	a.section = "capture"
	a.limitInput, a.settingsMonths = "500", "3"
	tt := ui.NewTester(a.view, 580, 860)
	if err := tt.Click("复制截图后关闭编辑器"); err != nil {
		t.Fatal(err)
	}
	if a.draft.CloseEditorAfterCopy {
		t.Fatal("checkbox didn't disable closing after copy")
	}
	if err := tt.Click("复制截图后关闭编辑器"); err != nil {
		t.Fatal(err)
	}
	if !a.draft.CloseEditorAfterCopy {
		t.Fatal("checkbox didn't re-enable closing after copy")
	}
	testutil.WritePreview(t, tt.Image(), "settings-capture-copy.png")
}

func TestAutoHideSettingCanBeToggled(t *testing.T) {
	a := New(Config{})
	a.limitInput, a.settingsMonths = "500", "3"
	tt := ui.NewTester(a.view, 520, 570)
	if !a.draft.HideOnBlur {
		t.Fatal("auto-hide should be enabled by default")
	}
	for _, want := range []bool{false, true} {
		if err := tt.Click("失焦自动隐藏"); err != nil {
			t.Fatal(err)
		}
		if a.draft.HideOnBlur != want {
			t.Fatal("auto-hide checkbox did not update the draft")
		}
	}
	testutil.WritePreview(t, tt.Image(), "settings-autohide.png")
}

func TestDefaultAnnotationWidthSetting(t *testing.T) {
	a := New(Config{})
	a.section = "capture"
	a.limitInput, a.settingsMonths = "500", "3"
	tt := ui.NewTester(a.view, 580, 860)
	for _, want := range []int{16, 3} {
		if err := tt.Click("截图默认粗细选项"); err != nil {
			t.Fatal(err)
		}
		key := ui.KeyEnd
		if want == 3 {
			key = ui.KeyHome
		}
		tt.Key(0, key)
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if a.draft.DefaultAnnotationWidth != want {
			t.Fatalf("default width selection didn't update the draft: %d, want %d", a.draft.DefaultAnnotationWidth, want)
		}
	}
	testutil.WritePreview(t, tt.Image(), "settings-default-width.png")
}
