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
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

const Timeout = 30 * time.Second

var (
	ErrUnsupported = errors.New("文字识别目前仅支持 Windows x64")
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
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return Func(func(context.Context, image.Image) (string, error) { return "", ErrUnsupported })
	}
	return newProcess(directory)
}

type process struct {
	directory string
	gate      chan struct{}
	command   func(context.Context, string, ...string) *exec.Cmd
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
	if err := VerifyBundle(ctx, p.directory); err != nil {
		return "", err
	}
	var input bytes.Buffer
	if err := png.Encode(&input, im); err != nil {
		return "", fmt.Errorf("生成识别图像：%w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	cmd := p.command(ctx, filepath.Join(p.directory, "GrabVaultOCR.exe"), p.directory)
	cmd.Dir = p.directory
	cmd.Stdin = &input
	output := &boundedBuffer{limit: 4 << 20}
	logs := &boundedBuffer{limit: 16 << 10}
	cmd.Stdout, cmd.Stderr = output, logs
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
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
		return "", errors.New("OCR 进程未返回有效结果，请重试或重新安装完整发布包")
	}
	if result.Error != "" {
		return "", fmt.Errorf("本地文字识别失败：%s", result.Error)
	}
	if err != nil {
		return "", errors.New("OCR 进程运行失败，请重试")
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

// Keep draining a misbehaving worker without retaining unbounded output.
type boundedBuffer struct {
	bytes.Buffer
	limit    int
	overflow bool
}

func (b *boundedBuffer) Write(data []byte) (int, error) {
	n := len(data)
	remaining := max(0, b.limit-b.Len())
	if n > remaining {
		b.overflow = true
		data = data[:remaining]
	}
	_, _ = b.Buffer.Write(data)
	return n, nil
}
