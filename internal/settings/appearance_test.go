package settings

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

func TestAppearanceAppliesImmediatelyAndCoalescesWrites(t *testing.T) {
	current := history.DefaultSettings()
	original := current
	store := &settingsStore{}
	var jobs []func()
	var previews []history.Settings
	a := New(Config{
		Store: store, Current: func() history.Settings { return current },
		Task:              func(fn func()) { jobs = append(jobs, fn) },
		PreviewAppearance: func(next history.Settings) { previews = append(previews, next) },
		AppearanceSaved:   func(next history.Settings) { current.Theme, current.Language = next.Theme, next.Language },
		RegisterShortcuts: func(history.Settings) error { t.Fatal("appearance registered shortcuts"); return nil },
		Changed:           func(history.Settings) { t.Fatal("appearance applied unrelated settings") },
	})
	// Invalid, unsaved form fields must neither block appearance nor be persisted.
	a.limitInput, a.settingsMonths = "invalid", "invalid"
	a.draft.DefaultAnnotationWidth = 16
	a.draft.HideOnBlur = false
	tt := ui.NewTester(a.view, float32(windowWidth), float32(windowHeight))
	for _, label := range []string{"主题：深色", "语言：English", "Theme: Light"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if len(previews) != 3 || previews[2].Theme != "light" || previews[2].Language != "en" || len(store.saved) != 0 || len(jobs) != 1 || !a.Busy() {
		t.Fatalf("selection did not apply before disk I/O: previews=%v writes=%v jobs=%d busy=%v", previews, store.saved, len(jobs), a.Busy())
	}
	a.save()
	if len(jobs) != 1 {
		t.Fatal("manual save overlapped appearance save")
	}
	jobs[0]()
	if len(jobs) != 2 || len(store.saved) != 1 || a.draft.Theme != "light" || a.draft.Language != "en" || len(previews) != 3 {
		t.Fatal("old save replaced the latest choice or failed to schedule it")
	}
	jobs[1]()
	want := original
	want.Theme, want.Language = "light", "en"
	if current != want || a.Busy() || len(store.saved) != 2 || store.saved[1] != want {
		t.Fatalf("latest appearance not saved independently: %+v, %v", current, store.saved)
	}
	if a.limitInput != "invalid" || a.settingsMonths != "invalid" || a.draft.DefaultAnnotationWidth != 16 || a.draft.HideOnBlur {
		t.Fatal("autosave changed another draft field")
	}
	tt.Frame()
	if !tt.HasText("Appearance saved") {
		t.Fatal("appearance save status missing")
	}
	testutil.WritePreview(t, tt.Image(), "settings-english-light.png")
}

func TestAppearanceFailureRestoresSavedChoice(t *testing.T) {
	current := history.DefaultSettings()
	store := &settingsStore{err: errors.New("disk unavailable")}
	var previews []history.Settings
	a := New(Config{Store: store, Current: func() history.Settings { return current }, PreviewAppearance: func(next history.Settings) { previews = append(previews, next) }, AppearanceSaved: func(history.Settings) { t.Fatal("failed appearance applied") }})
	tt := ui.NewTester(a.view, float32(windowWidth), float32(windowHeight))
	if err := tt.Click("主题：深色"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual([]string{previews[0].Theme, previews[1].Theme}, []string{"dark", "system"}) || a.draft.Theme != current.Theme || a.Busy() || !strings.Contains(a.status, "disk unavailable") {
		t.Fatal("failed autosave did not restore the last persisted appearance")
	}
}

func TestFailedOldAppearanceDoesNotRevertNewerSelection(t *testing.T) {
	current := history.DefaultSettings()
	store := &settingsStore{err: errors.New("temporary failure")}
	var jobs []func()
	previews := 0
	a := New(Config{Store: store, Current: func() history.Settings { return current }, Task: func(fn func()) { jobs = append(jobs, fn) }, PreviewAppearance: func(history.Settings) { previews++ }, AppearanceSaved: func(next history.Settings) { current.Theme, current.Language = next.Theme, next.Language }})
	tt := ui.NewTester(a.view, float32(windowWidth), float32(windowHeight))
	if err := tt.Click("主题：深色"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("语言：English"); err != nil {
		t.Fatal(err)
	}
	jobs[0]()
	if previews != 2 || a.draft.Theme != "dark" || a.draft.Language != "en" || len(jobs) != 2 {
		t.Fatal("failed old save canceled a newer choice")
	}
	store.err = nil
	jobs[1]()
	if current.Theme != "dark" || current.Language != "en" || a.Busy() {
		t.Fatal("latest choice did not recover after old failure")
	}
}
