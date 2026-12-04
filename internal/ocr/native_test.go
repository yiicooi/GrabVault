package ocr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"os/exec"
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

func nativeRuntimeFixture(t *testing.T) (string, string) {
	t.Helper()
	bundle, fixture := os.Getenv("GRABVAULT_OCR_BUNDLE"), os.Getenv("GRABVAULT_OCR_TEST_RUNTIME")
	if runtime.GOOS != "windows" || bundle == "" || fixture == "" {
		t.Skip("requires the Windows OCR bundle and incompatible test runtime")
	}
	return bundle, fixture
}

func copyNativeFixture(t *testing.T, source, target string) {
	t.Helper()
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0755); err != nil {
		t.Fatal(err)
	}
}

func isolatedNativeWorker(t *testing.T, bundle string) string {
	t.Helper()
	dir := t.TempDir()
	copyNativeFixture(t, filepath.Join(bundle, "GrabVaultOCR.exe"), filepath.Join(dir, "GrabVaultOCR.exe"))
	files, err := filepath.Glob(filepath.Join(bundle, "*.dll"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if !strings.EqualFold(filepath.Base(file), "onnxruntime.dll") {
			copyNativeFixture(t, file, filepath.Join(dir, filepath.Base(file)))
		}
	}
	return dir
}

func TestNativeRuntimeUsesExplicitBundleWithForeignSearchPath(t *testing.T) {
	bundle, fixture := nativeRuntimeFixture(t)
	worker := isolatedNativeWorker(t, bundle)
	foreign := t.TempDir()
	copyNativeFixture(t, fixture, filepath.Join(foreign, "onnxruntime.dll"))
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	cmd := workerCommand(ctx, filepath.Join(worker, "GrabVaultOCR.exe"), bundle)
	cmd.Dir = foreign
	cmd.Env = append(os.Environ(), "PATH="+foreign+string(os.PathListSeparator)+os.Getenv("PATH"))
	data, err := os.ReadFile(filepath.Join("testdata", "light.png"))
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("foreign runtime affected bundled OCR: %v: %s", err, stderr.String())
	}
	var result struct{ Text string }
	if err := json.Unmarshal(output, &result); err != nil || !strings.Contains(result.Text, "截图文字识别") {
		t.Fatalf("unexpected recognition result: %v: %s", err, output)
	}
}

func TestNativeRuntimeMismatchAndMissingReturnJSONInsteadOfCrashing(t *testing.T) {
	bundle, fixture := nativeRuntimeFixture(t)
	for _, mode := range []string{"incompatible", "missing"} {
		t.Run(mode, func(t *testing.T) {
			worker := isolatedNativeWorker(t, bundle)
			if mode == "incompatible" {
				copyNativeFixture(t, fixture, filepath.Join(worker, "onnxruntime.dll"))
			}
			ctx, cancel := context.WithTimeout(context.Background(), Timeout)
			defer cancel()
			cmd := workerCommand(ctx, filepath.Join(worker, "GrabVaultOCR.exe"), worker)
			cmd.Env = append(os.Environ(), "PATH="+bundle+string(os.PathListSeparator)+os.Getenv("PATH"))
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Fatalf("runtime failure crashed or silently fell back: %v: %s", err, stderr.String())
			}
			var result struct{ Error string }
			if err := json.Unmarshal(output, &result); err != nil || result.Error == "" {
				t.Fatalf("runtime failure did not return JSON: %v: %s", err, output)
			}
			if mode == "incompatible" && (!strings.Contains(result.Error, "required=32") || !strings.Contains(result.Error, "loaded=1.17.1")) {
				t.Fatalf("lost API mismatch detail: %s", result.Error)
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
