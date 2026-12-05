package settings

import (
	"context"
	"errors"
	"strings"
	"testing"

	"grabvault/internal/history"
)

type settingsStore struct {
	history.HistoryStore
	saved []history.Settings
	err   error
}

func (s *settingsStore) SaveSettings(_ context.Context, value history.Settings) error {
	s.saved = append(s.saved, value)
	return s.err
}

func TestSaveSettingsAppliesOnlyAfterPersistence(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "persistence failure"}[fail], func(t *testing.T) {
			current := history.DefaultSettings()
			old := current
			store := &settingsStore{}
			if fail {
				store.err = errors.New("settings write failed")
			}
			var shortcuts []history.Settings
			c := New(Config{Store: store, Current: func() history.Settings { return current }, RegisterShortcuts: func(s history.Settings) error { shortcuts = append(shortcuts, s); return nil }, Changed: func(s history.Settings) { current = s }})
			c.limitInput, c.settingsMonths = "250", "6"
			c.draft.HistoryShortcut = "  Ctrl+Alt+V  "
			c.draft.DefaultAnnotationWidth = 12
			c.draft.HideOnBlur = false
			c.draft.Theme, c.draft.Language = "dark", "en"
			c.save()
			if c.saving || len(store.saved) != 1 || store.saved[0].Limit != 250_000_000 || store.saved[0].KeepMonths != 6 || store.saved[0].HistoryShortcut != "Ctrl+Alt+V" || store.saved[0].DefaultAnnotationWidth != 12 || store.saved[0].HideOnBlur || store.saved[0].Theme != "dark" || store.saved[0].Language != "en" {
				t.Fatalf("save lost draft data: %+v", store.saved)
			}
			if fail {
				if current != old || len(shortcuts) != 2 || shortcuts[1] != old || !strings.Contains(c.status, "settings write failed") {
					t.Fatal("failed save changed settings or didn't restore shortcuts")
				}
			} else if current != store.saved[0] || len(shortcuts) != 1 {
				t.Fatal("successful save wasn't applied")
			}
		})
	}
}
func TestSaveSettingsValidationAndShortcutFailure(t *testing.T) {
	for _, tc := range []struct {
		name, limit, months string
		shortcutFailure     bool
	}{
		{name: "invalid capacity", limit: "0", months: "3"},
		{name: "invalid months", limit: "500", months: "121"},
		{name: "shortcut conflict", limit: "500", months: "3", shortcutFailure: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &settingsStore{}
			current := history.DefaultSettings()
			calls := 0
			c := New(Config{Store: store, Current: func() history.Settings { return current }, RegisterShortcuts: func(history.Settings) error {
				calls++
				if calls == 1 {
					return errors.New("shortcut conflict")
				}
				return nil
			}, Changed: func(history.Settings) { t.Fatal("invalid settings applied") }})
			c.limitInput, c.settingsMonths = tc.limit, tc.months
			c.save()
			if len(store.saved) != 0 || c.saving || c.status == "" {
				t.Fatal("validation failed to preserve saved settings")
			}
			if tc.shortcutFailure && calls != 2 || !tc.shortcutFailure && calls != 0 {
				t.Fatal("shortcuts weren't restored or validation ran too late")
			}
		})
	}
}
func TestSaveSettingsKeepsOnePendingRequest(t *testing.T) {
	store := &settingsStore{}
	var jobs []func()
	c := New(Config{Store: store, Task: func(fn func()) { jobs = append(jobs, fn) }})
	c.limitInput, c.settingsMonths = "500", "3"
	c.save()
	c.save()
	if len(jobs) != 1 || !c.saving {
		t.Fatal("duplicate pending save")
	}
	jobs[0]()
	if c.saving || len(store.saved) != 1 {
		t.Fatal("save didn't finish")
	}
}
