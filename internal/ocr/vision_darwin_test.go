//go:build darwin && integration

package ocr

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if handled, err := RunHelper(os.Args[1:]); handled {
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestMacVisionOCR(t *testing.T) {
	for _, tc := range []struct {
		file     string
		contains []string
	}{
		{"light.png", []string{"截图文字识别", "GrabVault 2026", "English 123"}},
		{"dark.png", []string{"深色背景", "OCR Test", "Ctrl+C"}},
		{"small.png", []string{"小字号文字", "Small text", "1234567890"}},
		{"4k.png", []string{"GrabVault", "English 123", "Test 456", "OCR 789"}},
		{"blank.png", nil},
	} {
		t.Run(tc.file, func(t *testing.T) {
			f, err := os.Open(filepath.Join("testdata", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			im, err := png.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			text, err := New("").Recognize(context.Background(), im)
			if err != nil {
				t.Fatal(err)
			}
			for _, expected := range tc.contains {
				if !strings.Contains(text, expected) {
					t.Errorf("missing %q in %q", expected, text)
				}
			}
			if tc.contains == nil && text != "" {
				t.Errorf("blank image returned %q", text)
			}
		})
	}
}

func TestMacVisionValidationAndCancellation(t *testing.T) {
	engine := New("")
	if _, err := engine.Recognize(context.Background(), nil); err == nil {
		t.Fatal("nil image accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.Recognize(ctx, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != context.Canceled {
		t.Fatal(err)
	}
}
