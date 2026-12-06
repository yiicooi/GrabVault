//go:build windows && integration

package app

import (
	"testing"

	"github.com/egoist/mygo"

	"grabvault/internal/l10n"
)

func TestWindowsAppearanceReachesNativeWindowsAndTray(t *testing.T) {
	a := testApp
	mygo.RunOnMain(func() { mygo.App.SetLanguages("zh-Hans", "en"); a.show(); a.preferences.Open() })
	t.Cleanup(func() {
		mygo.RunOnMain(func() { a.preferences.Release(); a.configureAppearance(a.settings); a.show() })
	})
	mygo.RunOnMain(func() {
		preferences, main := a.preferences.Window().Bounds(), a.win.Bounds()
		if preferences.Height >= main.Height {
			t.Errorf("settings remains taller than history: settings=%+v main=%+v", preferences, main)
		}
		for _, choice := range []struct {
			theme, language string
			dark            bool
		}{{"dark", "en", true}, {"light", "zh-Hans", false}, {"dark", "en", true}} {
			next := a.settings
			next.Theme, next.Language = choice.theme, choice.language
			a.configureAppearance(next)
			if mygo.Theme.IsDark() != choice.dark || l10n.Language() != choice.language {
				t.Fatalf("appearance did not reach the application: theme=%v language=%s", mygo.Theme.IsDark(), l10n.Language())
			}
			first := a.buildTrayMenu().Items()[0].Label
			if first != l10n.T("打开剪贴板历史") {
				t.Errorf("tray locale not updated: %q", first)
			}
		}
	})
}
