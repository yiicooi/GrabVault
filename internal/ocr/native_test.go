package ocr

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Opt-in: uses bundled native code and synthetic, checked-in test pictures.
// No desktop, system clipboard, screenshot capture or model download is used.
func TestNativeOCR(t *testing.T) {
	dir := os.Getenv("GRABVAULT_OCR_BUNDLE")
	if dir == "" {
		t.Skip("set GRABVAULT_OCR_BUNDLE to a prepared native OCR bundle")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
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
			data, err := os.ReadFile(filepath.Join("testdata", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), Timeout)
			defer cancel()
			cmd := workerCommand(ctx, filepath.Join(dir, "GrabVaultOCR.exe"), dir)
			cmd.Stdin = bytes.NewReader(data)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("%v: %s", err, stderr.String())
			}
			var result struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(output, &result); err != nil {
				t.Fatal(err)
			}
			if tc.contains == nil && result.Text != "" {
				t.Fatal("blank image produced text", result.Text)
			}
			for _, text := range tc.contains {
				if !strings.Contains(result.Text, text) {
					t.Fatalf("missing %q: %s", text, result.Text)
				}
			}
		})
	}
}

func TestNativeRecognizeRoundTrip(t *testing.T) {
	dir := os.Getenv("GRABVAULT_OCR_BUNDLE")
	if dir == "" || runtime.GOOS != "windows" {
		t.Skip("requires the Windows OCR bundle")
	}
	data, err := os.ReadFile(filepath.Join("testdata", "light.png"))
	if err != nil {
		t.Fatal(err)
	}
	im, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	text, err := New(dir).Recognize(context.Background(), im)
	if err != nil || !strings.Contains(text, "截图文字识别 GrabVault 2026") {
		t.Fatalf("full OCR request failed: %q %v", text, err)
	}
}
