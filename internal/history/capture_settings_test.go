package history

import (
	"context"
	"testing"
)

func TestCaptureVisibilityDefaultsAndPersistsFalse(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	if !DefaultSettings().HideMainOnCapture {
		t.Fatal("capture should hide the main window by default")
	}
	// Settings written by 0.2.0 have no visibility preference.
	_, err := s.db.Execute(ctx, `INSERT INTO settings(id,value) VALUES(1,?)`, `{"historyShortcut":"Ctrl+Shift+V","captureShortcut":"Ctrl+Shift+A","limit":500000000,"keepMonths":3}`)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings(ctx)
	if err != nil || !settings.HideMainOnCapture {
		t.Fatalf("old settings didn't inherit hiding: %+v %v", settings, err)
	}
	settings.HideMainOnCapture = false
	if err = s.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, s.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	settings, err = reopened.Settings(ctx)
	if err != nil || settings.HideMainOnCapture {
		t.Fatalf("explicit false wasn't retained: %+v %v", settings, err)
	}
}

func TestCloseEditorAfterCopyDefaultMigrationAndPersistence(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	if !DefaultSettings().CloseEditorAfterCopy {
		t.Fatal("copy should close the editor by default")
	}
	// Version 0.3.1 has no close-after-copy key. Its other preferences remain intact.
	_, err := s.db.Execute(ctx, `INSERT INTO settings(id,value) VALUES(1,?)`, `{"historyShortcut":"Ctrl+Shift+V","captureShortcut":"Ctrl+Shift+A","limit":500000000,"keepMonths":3,"hideMainOnCapture":false}`)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings(ctx)
	if err != nil || !settings.CloseEditorAfterCopy || settings.HideMainOnCapture {
		t.Fatalf("old settings didn't inherit the new default: %+v %v", settings, err)
	}
	settings.CloseEditorAfterCopy = false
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
	settings, err = reopened.Settings(ctx)
	if err != nil || settings.CloseEditorAfterCopy {
		t.Fatalf("explicit keep-open preference wasn't retained: %+v %v", settings, err)
	}
	settings.CloseEditorAfterCopy = true
	if err := reopened.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	settings, err = reopened.Settings(ctx)
	if err != nil || !settings.CloseEditorAfterCopy {
		t.Fatal("re-enabling close after copy wasn't persisted", err)
	}
}

func TestDefaultAnnotationWidthMigrationAndPersistence(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	_, err := s.db.Execute(ctx, `INSERT INTO settings(id,value) VALUES(1,?)`, `{"historyShortcut":"Ctrl+Shift+V","captureShortcut":"Ctrl+Shift+A","limit":500000000,"keepMonths":3,"closeEditorAfterCopy":false}`)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings(ctx)
	if err != nil || settings.DefaultAnnotationWidth != 8 || settings.CloseEditorAfterCopy {
		t.Fatalf("old settings didn't inherit width 8: %+v %v", settings, err)
	}
	settings.DefaultAnnotationWidth = 16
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
	settings, err = reopened.Settings(ctx)
	if err != nil || settings.DefaultAnnotationWidth != 16 {
		t.Fatalf("default width wasn't retained on reopening: %+v %v", settings, err)
	}
	for _, width := range []int{0, 2, 17} {
		settings.DefaultAnnotationWidth = width
		if err := reopened.SaveSettings(ctx, settings); err == nil {
			t.Fatalf("invalid width %d was accepted", width)
		}
	}
	settings, err = reopened.Settings(ctx)
	if err != nil || settings.DefaultAnnotationWidth != 16 {
		t.Fatal("invalid save changed the persisted default", err)
	}
	_, err = reopened.db.Execute(ctx, `UPDATE settings SET value=? WHERE id=1`, `{"defaultAnnotationWidth":99}`)
	if err != nil {
		t.Fatal(err)
	}
	settings, err = reopened.Settings(ctx)
	if err != nil || settings.DefaultAnnotationWidth != 8 {
		t.Fatal("invalid stored width didn't fall back to 8", err)
	}
}
