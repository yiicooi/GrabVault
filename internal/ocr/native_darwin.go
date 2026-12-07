package ocr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"grabvault/internal/macnative"
)

func nativeRecognizer() Recognizer {
	exe, err := os.Executable()
	if err != nil {
		return Func(func(context.Context, image.Image) (string, error) { return "", err })
	}
	p := newProcess("")
	p.executable = exe
	return p
}

// RunHelper runs before any app/window/clipboard initialization. Killing this
// process on cancellation also cancels Vision, without blocking the UI process.
func RunHelper(args []string) (bool, error) {
	if len(args) == 0 || args[0] != "--grabvault-ocr" {
		return false, nil
	}
	var text string
	var err error
	if len(args) != 1 {
		err = errors.New("无效的 OCR 参数")
	} else {
		text, err = recognizeVision(os.Stdin)
	}
	result := struct {
		Text  string `json:"text"`
		Error string `json:"error,omitempty"`
	}{Text: text}
	if err != nil {
		result.Error = err.Error()
	}
	if encodeErr := json.NewEncoder(os.Stdout).Encode(result); err == nil {
		err = encodeErr
	}
	return true, err
}

var loadVision = sync.OnceValue(func() error { _, err := macnative.Load("Vision"); return err })

func recognizeVision(input io.Reader) (string, error) {
	// Bound both compressed input and decoded pixel count before invoking Vision.
	data, err := io.ReadAll(io.LimitReader(input, (64<<20)+1))
	if err != nil {
		return "", err
	}
	if len(data) > 64<<20 {
		return "", errors.New("识别图像过大，请缩小截图区域")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 64_000_000 {
		return "", errors.New("识别图像无效或过大")
	}
	if err := loadVision(); err != nil {
		return "", fmt.Errorf("无法加载 Apple Vision：%w", err)
	}
	defer macnative.Pool()()
	nsdata := macnative.Send(macnative.Class("NSData"), "dataWithBytes:length:", unsafe.Pointer(&data[0]), uintptr(len(data)))
	runtime.KeepAlive(data)
	handler := macnative.Send(macnative.Send(macnative.Class("VNImageRequestHandler"), "alloc"), "initWithData:options:", nsdata, macnative.Send(macnative.Class("NSDictionary"), "dictionary"))
	if handler == 0 {
		return "", errors.New("无法创建 Apple Vision 图像请求")
	}
	defer macnative.Send(handler, "release")
	request := macnative.Send(macnative.Class("VNRecognizeTextRequest"), "new")
	defer macnative.Send(request, "release")
	macnative.Send(request, "setRecognitionLevel:", 0) // VNRequestTextRecognitionLevelAccurate
	macnative.Send(request, "setRecognitionLanguages:", macnative.Array(macnative.String("zh-Hans"), macnative.String("en-US")))
	macnative.Send(request, "setUsesLanguageCorrection:", false) // Preserve code and identifiers.
	var failure objc.ID
	if macnative.Send(handler, "performRequests:error:", macnative.Array(request), &failure) == 0 {
		return "", macnative.Error(failure)
	}
	results := macnative.Send(request, "results")
	var lines []string
	for i, count := uintptr(0), uintptr(macnative.Send(results, "count")); i < count; i++ {
		observation := macnative.Send(results, "objectAtIndex:", i)
		candidates := macnative.Send(observation, "topCandidates:", uintptr(1))
		if macnative.Send(candidates, "count") == 0 {
			continue
		}
		candidate := macnative.Send(candidates, "objectAtIndex:", uintptr(0))
		lines = append(lines, macnative.GoString(macnative.Send(candidate, "string")))
	}
	return strings.Join(lines, "\n"), nil
}
