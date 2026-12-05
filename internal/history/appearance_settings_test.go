package history

import (
	"context"
	"testing"
)

func TestAppearanceMigrationAndPersistence(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	_, err := s.db.Execute(ctx, `INSERT INTO settings(id,value) VALUES(1,?)`, `{"historyShortcut":"Ctrl+Alt+V","captureShortcut":"Ctrl+Alt+A","hideOnBlur":false}`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != "system" || got.Language != "zh-Hans" || got.HideOnBlur || got.HistoryShortcut != "Ctrl+Alt+V" {
		t.Fatalf("migration lost preferences: %+v", got)
	}
	for _, theme := range []string{"light", "dark", "system"} {
		for _, language := range []string{"en", "zh-Hans", "system"} {
			got.Theme, got.Language = theme, language
			got.HistoryShortcut = "Ctrl+MouseBack"
			if err := s.SaveSettings(ctx, got); err != nil {
				t.Fatal(err)
			}
			restored, err := s.Settings(ctx)
			if err != nil || restored != got {
				t.Fatalf("appearance not persisted: %+v, %v", restored, err)
			}
		}
	}
}
func TestRejectInvalidAppearanceAndEquivalentShortcuts(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	original := DefaultSettings()
	if err := s.SaveSettings(ctx, original); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Settings){func(s *Settings) { s.Theme = "invalid" }, func(s *Settings) { s.Language = "invalid" }, func(s *Settings) { s.CaptureShortcut = "shift+Control+v" }, func(s *Settings) { s.HistoryShortcut = "MouseLeft" }} {
		next := original
		change(&next)
		if err := s.SaveSettings(ctx, next); err == nil {
			t.Fatalf("invalid settings accepted: %+v", next)
		}
		got, err := s.Settings(ctx)
		if err != nil || got != original {
			t.Fatal("invalid save changed persistent settings")
		}
	}
}
