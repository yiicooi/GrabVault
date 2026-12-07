// Package ocr runs local OCR outside the UI process. Images travel over a pipe,
// never through temporary files or a network service.
package ocr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

const Timeout = 30 * time.Second

var (
	ErrUnsupported = errors.New("文字识别目前支持 Windows x64 和 macOS")
	ErrBusy        = errors.New("已有文字识别任务正在运行")
	ErrUnavailable = errors.New("OCR 组件缺失或损坏，请重新安装完整的 GrabVault 发布包")
)

type Recognizer interface {
	Recognize(context.Context, image.Image) (string, error)
}

type Func func(context.Context, image.Image) (string, error)

func (f Func) Recognize(ctx context.Context, im image.Image) (string, error) { return f(ctx, im) }

// New creates a lazy recognizer; it neither loads models nor starts a process.
func New(directory string) Recognizer {
	if native := nativeRecognizer(); native != nil {
		return native
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return Func(func(context.Context, image.Image) (string, error) { return "", ErrUnsupported })
	}
	return newProcess(directory)
}

type process struct {
	directory  string
	executable string // macOS reuses the application as an isolated Vision worker.
	gate       chan struct{}
	command    func(context.Context, string, ...string) *exec.Cmd
}

func newProcess(directory string) *process {
	if absolute, err := filepath.Abs(directory); err == nil {
		directory = absolute
	}
	return &process{directory: directory, gate: make(chan struct{}, 1), command: workerCommand}
}

func (p *process) Recognize(ctx context.Context, im image.Image) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	select {
	case p.gate <- struct{}{}:
		defer func() { <-p.gate }()
	default:
		return "", ErrBusy
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	if im == nil || im.Bounds().Empty() {
		return "", errors.New("请先选择截图区域")
	}
	if p.executable == "" {
		if err := VerifyBundle(ctx, p.directory); err != nil {
			log.Printf("ocr bundle: directory=%q: %v", p.directory, err)
			return "", err
		}
	}
	var input bytes.Buffer
	if err := png.Encode(&input, im); err != nil {
		return "", fmt.Errorf("生成识别图像：%w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var cmd *exec.Cmd
	if p.executable != "" {
		cmd = p.command(ctx, p.executable, "--grabvault-ocr")
	} else {
		cmd = p.command(ctx, filepath.Join(p.directory, "GrabVaultOCR.exe"), p.directory)
		cmd.Dir = p.directory
	}
	cmd.Stdin = &input
	output := &boundedBuffer{limit: 4 << 20}
	logs := &boundedBuffer{limit: 16 << 10}
	cmd.Stdout, cmd.Stderr = output, logs
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		failure := workerFailure(err, logs.String())
		// A loader failure or native crash often leaves stdout empty. Preserve
		// that failure before attempting JSON decoding; never log OCR text.
		log.Printf("ocr worker: directory=%q: %v", p.directory, failure)
		var result struct {
			Error string `json:"error"`
		}
		if !output.overflow && utf8.Valid(output.Bytes()) && json.Unmarshal(output.Bytes(), &result) == nil && result.Error != "" {
			return "", fmt.Errorf("本地文字识别失败：%s", result.Error)
		}
		return "", failure
	}
	if detail := workerLogDetail(logs.String()); detail != "" {
		log.Printf("ocr worker: %s", detail)
	}
	if output.overflow {
		return "", errors.New("识别结果过大，请缩小截图区域")
	}
	if !utf8.Valid(output.Bytes()) {
		return "", errors.New("识别结果编码无效")
	}
	var result struct {
		Text  *string `json:"text"`
		Error string  `json:"error"`
	}
	if decodeErr := json.Unmarshal(output.Bytes(), &result); decodeErr != nil {
		log.Printf("ocr worker: invalid response: directory=%q, stdout_bytes=%d, stderr=%q", p.directory, output.Len(), workerLogDetail(logs.String()))
		return "", errors.New("OCR 进程未返回有效结果，请重试；详细信息见日志")
	}
	if result.Error != "" {
		return "", fmt.Errorf("本地文字识别失败：%s", result.Error)
	}
	if result.Text == nil {
		return "", errors.New("OCR 进程未返回文字结果")
	}
	text := strings.ReplaceAll(*result.Text, "\r\n", "\n")
	if strings.TrimSpace(text) == "" {
		return "", nil
	}
	return text, nil
}

func workerFailure(err error, stderr string) error {
	var exit *exec.ExitError
	message := "OCR 进程启动失败"
	if errors.As(err, &exit) {
		message = fmt.Sprintf("OCR 进程异常退出（退出码 0x%08X）", uint32(exit.ExitCode()))
	}
	if detail := workerLogDetail(stderr); detail != "" {
		message += "：" + detail
	}
	return fmt.Errorf("%s：%w", message, err)
}

func workerLogDetail(stderr string) string {
	text := []rune(strings.Join(strings.Fields(strings.ToValidUTF8(stderr, "�")), " "))
	if len(text) > 512 {
		return string(text[:512]) + "…"
	}
	return string(text)
}

// Keep draining a misbehaving worker without retaining unbounded output.
type boundedBuffer struct {
	// Do not embed bytes.Buffer: its promoted ReadFrom would let io.Copy
	// bypass Write and retain unbounded worker output.
	buffer   bytes.Buffer
	limit    int
	overflow bool
}

func (b *boundedBuffer) Bytes() []byte  { return b.buffer.Bytes() }
func (b *boundedBuffer) Len() int       { return b.buffer.Len() }
func (b *boundedBuffer) String() string { return b.buffer.String() }

func (b *boundedBuffer) Write(data []byte) (int, error) {
	n := len(data)
	remaining := max(0, b.limit-b.Len())
	if n > remaining {
		b.overflow = true
		data = data[:remaining]
	}
	_, _ = b.buffer.Write(data)
	return n, nil
}
