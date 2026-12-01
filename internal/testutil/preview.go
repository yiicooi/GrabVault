// Package testutil provides fixtures shared by the feature test suites.
package testutil

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func WritePreview(t *testing.T, im image.Image, name string) {
	t.Helper()
	dir := os.Getenv("GRABVAULT_PREVIEW_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
}
