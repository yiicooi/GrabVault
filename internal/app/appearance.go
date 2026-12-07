package app

import (
	"github.com/egoist/mygo"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
)

func (a *App) configureAppearance(s history.Settings) {
	language := s.Language
	if language == "" {
		language = "zh-Hans"
	}
	if language == "system" {
		language = ""
	}
	if mygo.App.IsReady() {
		mygo.Theme.SetSource(mygo.ThemeSource(s.Theme))
		mygo.App.SetLocale(language)
		language = mygo.App.Locale()
	}
	a.refreshLanguage(language)
}

func (a *App) refreshLanguage(language string) {
	l10n.SetLanguage(language)
	if a.historyView != nil {
		a.historyView.Refresh()
	}
	if mygo.App.IsReady() {
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.Invalidate()
		}
		if a.preferences != nil {
			a.preferences.RefreshTitle()
			if win := a.preferences.Window(); win != nil && !win.IsDestroyed() {
				win.Invalidate()
			}
		}
		if a.tray != nil {
			a.buildTray()
		}
	}
}
