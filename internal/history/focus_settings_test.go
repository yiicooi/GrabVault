package history

import (
	"context"
	"testing"
)

func TestAutoHideDefaultMigrationAndPersistence(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	if !DefaultSettings().HideOnBlur {
		t.Fatal("auto-hide should be enabled by default")
	}
	// Existing installations inherit auto-hide without changing their other settings.
	_, err := s.db.Execute(ctx, `INSERT INTO settings(id,value) VALUES(1,?)`, `{"historyShortcut":"Ctrl+Alt+V","captureShortcut":"Ctrl+Alt+A","hideMainOnCapture":false,"closeEditorAfterCopy":false,"defaultAnnotationWidth":12}`)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings(ctx)
	if err != nil || !settings.HideOnBlur || settings.HideMainOnCapture || settings.CloseEditorAfterCopy || settings.DefaultAnnotationWidth != 12 || settings.HistoryShortcut != "Ctrl+Alt+V" {
		t.Fatal("migration changed unrelated preferences or lost the auto-hide default", settings, err)
	}
	settings.HideOnBlur = false
	if err := s.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	loaded, err := reopened.Settings(ctx)
	if err != nil || loaded != settings {
		t.Fatal("disabled auto-hide did not survive restart", loaded, err)
	}
	loaded.HideOnBlur = true
	if err := reopened.SaveSettings(ctx, loaded); err != nil {
		t.Fatal(err)
	}
	loaded, err = reopened.Settings(ctx)
	if err != nil || !loaded.HideOnBlur {
		t.Fatal("auto-hide could not be re-enabled", loaded, err)
	}
}
