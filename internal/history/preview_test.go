package history

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewBoundsTextWithoutChangingCopy(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	data := []byte(strings.Repeat("中文😀", 30000))
	e, err := s.Add(ctx, Content{Kind: Text, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.ReadPreview(ctx, e.ID)
	if err != nil || len([]rune(string(p.Data))) != 20001 {
		t.Fatal("preview isn't bounded in Unicode characters", err)
	}
	full, err := s.Read(ctx, e.ID)
	if err != nil || !bytes.Equal(full.Data, data) {
		t.Fatal("preview altered the original", err)
	}
}

func TestImagePreviewUsesBoundedFileAndLegacyFallback(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1920, 1080))); err != nil {
		t.Fatal(err)
	}
	e, err := s.Add(ctx, Content{Kind: Image, Data: b.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	// An inaccessible original must not prevent reading its bounded preview.
	original := filepath.Join(s.dir, e.File)
	if err = os.Rename(original, original+".test"); err != nil {
		t.Fatal(err)
	}
	p, err := s.ReadPreview(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(p.Data))
	if err != nil || cfg.Width != 1200 || cfg.Height != 675 {
		t.Fatal("preview decoded the full-size image", cfg, err)
	}
	if err = os.Rename(original+".test", original); err != nil {
		t.Fatal(err)
	}
	b.Reset()
	if err = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 320, 180))); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(s.dir, e.Thumbnail), b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = s.ReadPreview(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = png.DecodeConfig(bytes.NewReader(p.Data))
	if err != nil || cfg.Width != 1920 {
		t.Fatal("legacy thumbnail degraded preview quality", cfg, err)
	}
}
