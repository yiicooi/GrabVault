package settings

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/testutil"
)

func TestCaptureVisibilitySettingAndSettingsLayout(t *testing.T) {
	a := New(Config{Directory: `C:\Users\Example\AppData\Local\GrabVault`})
	a.limitInput, a.settingsMonths = "500", "3"
	for _, size := range [][2]int{{windowWidth, windowHeight}, {windowMinWidth, windowMinHeight}} {
		tt := ui.NewTester(a.view, float32(size[0]), float32(size[1]))
		for _, label := range []string{"保存设置", "关闭"} {
			r, ok := tt.Find(label)
			if !ok || r.Y+r.H > float32(size[1]) {
				t.Fatalf("settings control %q clipped at %v: %+v", label, size, r)
			}
		}
		if size[1] == windowHeight {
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
	tt := ui.NewTester(a.view, float32(windowWidth), float32(windowHeight))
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
	tt := ui.NewTester(a.view, float32(520), float32(570))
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
	tt := ui.NewTester(a.view, float32(windowWidth), float32(windowHeight))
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

func TestCompactSettingsKeepNavigationAndActionsAccessible(t *testing.T) {
	for _, language := range []string{"zh-Hans", "en"} {
		for _, size := range [][2]int{{windowWidth, windowHeight}, {windowMinWidth, windowMinHeight}, {504, 440}} {
			for _, section := range []string{"", "shortcuts", "history", "capture", "about"} {
				a := New(Config{})
				a.draft.Language = language
				a.section = section
				a.limitInput, a.settingsMonths = "500", "3"
				tt := ui.NewTester(a.view, float32(size[0]), float32(size[1]))
				for _, text := range []string{"常规设置", "快捷键设置", "历史设置", "截图设置", "关于与更新", "关闭", "保存设置"} {
					label := a.tr(text)
					r, ok := tt.Find(label)
					if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+1 || r.Y+r.H > float32(size[1])+1 {
						t.Fatalf("%s section %s: %q clipped at %v: %+v", language, section, label, size, r)
					}
				}
				if section == "" {
					tt.Scroll(ui.Point{X: 150, Y: 250}, 0, 800)
					r, ok := tt.Find(a.tr("随系统启动"))
					footer, _ := tt.Find(a.tr("保存设置"))
					if !ok || r.Y < 115 || r.Y+r.H > footer.Y {
						t.Fatalf("last setting not reachable after scrolling at %v (%s): %+v", size, language, r)
					}
					if language == "en" && size[1] == 440 {
						testutil.WritePreview(t, tt.Image(), "settings-compact-english.png")
					}
				}
			}
		}
	}
}
