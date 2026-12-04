package ocr

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fakeBundle(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "OCR 组件")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	m := BundleManifest{Model: Model, Files: map[string]string{}}
	for _, name := range []string{"GrabVaultOCR.exe", "onnxruntime.dll", "det.onnx", "rec.onnx", "keys.txt", "LICENSE-ONNXRuntime.txt", "LICENSE-PaddleOCR.txt", "LICENSE-OpenCV.txt", "LICENSE-Clipper2.txt"} {
		data := []byte("fixture " + name)
		sum := sha256.Sum256(data)
		m.Files[name] = hex.EncodeToString(sum[:])
		if err := os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBundleRejectsMissingAndCorruptedFiles(t *testing.T) {
	dir := fakeBundle(t)
	if err := VerifyBundle(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rec.onnx"), []byte("corruption"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyBundle(context.Background(), dir); !errors.Is(err, ErrUnavailable) {
		t.Fatal("corrupted model accepted", err)
	}
	if err := os.Remove(filepath.Join(dir, "manifest.json")); err != nil {
		t.Fatal(err)
	}
	if err := VerifyBundle(context.Background(), dir); !errors.Is(err, ErrUnavailable) {
		t.Fatal("missing manifest accepted", err)
	}
}

func TestOCRWorkerHelper(t *testing.T) {
	if os.Getenv("GRABVAULT_OCR_HELPER") != "1" {
		return
	}
	im, err := png.Decode(os.Stdin)
	if err != nil || im.Bounds() != image.Rect(0, 0, 17, 11) {
		os.Exit(4)
	}
	switch os.Getenv("GRABVAULT_OCR_MODE") {
	case "wait":
		for {
			time.Sleep(time.Second)
		}
	case "bad":
		fmt.Print("not JSON")
	case "missing":
		fmt.Print(`{}`)
	case "encoding":
		_, _ = os.Stdout.Write([]byte{'{', '"', 't', 'e', 'x', 't', '"', ':', '"', 255, '"', '}'})
	case "overflow":
		_, _ = io.Copy(os.Stdout, strings.NewReader(strings.Repeat("a", (4<<20)+1)))
	case "error":
		fmt.Print(`{"error":"model failure"}`)
		os.Exit(1)
	case "crash":
		fmt.Fprintln(os.Stderr, "worker initialization failed")
		os.Exit(7)
	case "dll":
		os.Exit(-1073741515) // STATUS_DLL_NOT_FOUND (0xC0000135)
	case "result-exit":
		fmt.Print(`{"text":"incomplete result"}`)
		os.Exit(7)
	default:
		fmt.Print(`{"text":"中文 Test\r\n  x := 1"}`)
	}
	os.Exit(0)
}

func helperProcess(t *testing.T, mode string) *process {
	t.Helper()
	p := newProcess(fakeBundle(t))
	p.command = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestOCRWorkerHelper$")
		cmd.Env = append(os.Environ(), "GRABVAULT_OCR_HELPER=1", "GRABVAULT_OCR_MODE="+mode)
		return cmd
	}
	return p
}

func TestProcessTransportsPNGAndHandlesFailures(t *testing.T) {
	for _, mode := range []string{"success", "bad", "missing", "encoding", "overflow", "error", "result-exit"} {
		t.Run(mode, func(t *testing.T) {
			p := helperProcess(t, mode)
			text, err := p.Recognize(context.Background(), image.NewRGBA(image.Rect(0, 0, 17, 11)))
			if mode == "success" {
				if err != nil || text != "中文 Test\n  x := 1" {
					t.Fatal(text, err)
				}
			} else if err == nil || text != "" {
				t.Fatal("worker failure accepted", text, err)
			}
			if mode == "overflow" && !strings.Contains(err.Error(), "识别结果过大") {
				t.Fatalf("worker output bypassed the size limit: %v", err)
			}
		})
	}
}

func TestProcessPreservesStartupAndCrashErrors(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 17, 11))
	t.Run("cannot start", func(t *testing.T) {
		p := newProcess(fakeBundle(t))
		p.command = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
			return exec.CommandContext(ctx, filepath.Join(t.TempDir(), "missing-worker.exe"))
		}
		_, err := p.Recognize(context.Background(), im)
		if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "OCR 进程启动失败") {
			t.Fatalf("lost startup error: %v", err)
		}
	})
	t.Run("exits without JSON", func(t *testing.T) {
		_, err := helperProcess(t, "crash").Recognize(context.Background(), im)
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 7 || !strings.Contains(err.Error(), "0x00000007") || !strings.Contains(err.Error(), "worker initialization failed") {
			t.Fatalf("lost exit status or stderr: %v", err)
		}
	})
	t.Run("native model error", func(t *testing.T) {
		_, err := helperProcess(t, "error").Recognize(context.Background(), im)
		if err == nil || !strings.Contains(err.Error(), "model failure") {
			t.Fatalf("lost model error: %v", err)
		}
	})
}

func TestProcessReportsWindowsLoaderExitCode(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows process exit status")
	}
	_, err := helperProcess(t, "dll").Recognize(context.Background(), image.NewRGBA(image.Rect(0, 0, 17, 11)))
	if err == nil || !strings.Contains(err.Error(), "0xC0000135") {
		t.Fatalf("lost Windows loader exit status: %v", err)
	}
}

func TestProcessCancellationAndSingleTask(t *testing.T) {
	p := helperProcess(t, "wait")
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	command := p.command
	p.command = func(ctx context.Context, path string, args ...string) *exec.Cmd {
		close(started)
		return command(ctx, path, args...)
	}
	done := make(chan error, 1)
	go func() { _, err := p.Recognize(ctx, image.NewRGBA(image.Rect(0, 0, 17, 11))); done <- err }()
	<-started
	if _, err := p.Recognize(context.Background(), image.NewRGBA(image.Rect(0, 0, 17, 11))); !errors.Is(err, ErrBusy) {
		t.Fatal("parallel job accepted", err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled worker did not exit")
	}
}

func TestProcessDeadline(t *testing.T) {
	p := helperProcess(t, "wait")
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := p.Recognize(ctx, image.NewRGBA(image.Rect(0, 0, 17, 11))); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestBundlePathsCannotEscape(t *testing.T) {
	dir := fakeBundle(t)
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m BundleManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	m.Files["../outside"] = "anything"
	data, _ = json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyBundle(context.Background(), dir); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestBoundedOutputDoesNotRetainExcess(t *testing.T) {
	b := &boundedBuffer{limit: 16}
	data := bytes.Repeat([]byte("x"), 1024)
	if n, err := b.Write(data); n != len(data) || err != nil || b.Len() != 16 || !b.overflow {
		t.Fatal("output was not drained with bounded storage")
	}
}
