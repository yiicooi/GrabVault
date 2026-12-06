package update

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func makeArchive(t *testing.T, entries map[string]string) string {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for name, text := range entries {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		entry.Write([]byte(text))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "package.zip")
	if err := os.WriteFile(file, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return file
}
func TestPortablePayloadUpdatesResourcesAndPreservesUserFiles(t *testing.T) {
	archive := makeArchive(t, map[string]string{"GrabVault/GrabVault.exe": "new exe", "GrabVault/Sqlitecore.dll": "new DLL", "GrabVault/ocr/model.bin": "new model"})
	stage := filepath.Join(t.TempDir(), "payload")
	target := t.TempDir()
	if err := extractPortable(archive, stage); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"GrabVault.exe": "old exe", "Sqlitecore.dll": "old DLL", "my-notes.txt": "user data"} {
		if err := os.WriteFile(filepath.Join(target, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := applyPortable(stage, target, replaceFile); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"GrabVault.exe": "new exe", "Sqlitecore.dll": "new DLL", "ocr/model.bin": "new model", "my-notes.txt": "user data"} {
		data, err := os.ReadFile(filepath.Join(target, name))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v", name, data, err)
		}
	}
}
func TestPortableUpdateRollsBackPartialReplacement(t *testing.T) {
	stage := filepath.Join(t.TempDir(), "payload")
	target := t.TempDir()
	os.MkdirAll(stage, 0700)
	for _, name := range []string{"GrabVault.exe", "Sqlitecore.dll"} {
		os.WriteFile(filepath.Join(stage, name), []byte("new"), 0600)
		os.WriteFile(filepath.Join(target, name), []byte("old"), 0600)
	}
	failed := false
	err := applyPortable(stage, target, func(source, destination string) error {
		if filepath.Base(destination) == "Sqlitecore.dll" && !failed {
			failed = true
			os.Remove(destination)
			return errors.New("simulated replacement failure")
		}
		return replaceFile(source, destination)
	})
	if err == nil {
		t.Fatal("replacement failure ignored")
	}
	for _, name := range []string{"GrabVault.exe", "Sqlitecore.dll"} {
		data, e := os.ReadFile(filepath.Join(target, name))
		if e != nil || string(data) != "old" {
			t.Fatalf("rollback lost %s: %q %v", name, data, e)
		}
	}
}
func TestRejectZipTraversalAndIncompleteBundles(t *testing.T) {
	for _, name := range []string{"GrabVault/../escape.exe", "/absolute.exe", "GrabVault/a\\evil.exe", "GrabVault/C:evil.exe"} {
		archive := makeArchive(t, map[string]string{name: "bad"})
		if err := extractPortable(archive, filepath.Join(t.TempDir(), "payload")); err == nil {
			t.Errorf("unsafe ZIP path accepted: %s", name)
		}
	}
	archive := makeArchive(t, map[string]string{"GrabVault/GrabVault.exe": "exe"})
	if err := extractPortable(archive, filepath.Join(t.TempDir(), "payload")); err == nil {
		t.Fatal("incomplete bundle accepted")
	}
}
