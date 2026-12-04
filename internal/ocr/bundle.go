package ocr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const Model = "PP-OCRv6_small"

// BundleManifest is generated after compiling the native worker and checked by
// the packager and before starting an OCR process.
type BundleManifest struct {
	Model string            `json:"model"`
	Files map[string]string `json:"files"`
}

func VerifyBundle(ctx context.Context, directory string) error {
	f, err := os.Open(filepath.Join(directory, "manifest.json"))
	if err != nil {
		return fmt.Errorf("%w：manifest.json", ErrUnavailable)
	}
	defer f.Close()
	var manifest BundleManifest
	if err := json.NewDecoder(io.LimitReader(f, 64<<10)).Decode(&manifest); err != nil || manifest.Model != Model {
		return fmt.Errorf("%w：模型清单无效", ErrUnavailable)
	}
	for _, name := range []string{"GrabVaultOCR.exe", "onnxruntime.dll", "det.onnx", "rec.onnx", "keys.txt", "LICENSE-ONNXRuntime.txt", "LICENSE-PaddleOCR.txt", "LICENSE-OpenCV.txt", "LICENSE-Clipper2.txt"} {
		if manifest.Files[name] == "" {
			return fmt.Errorf("%w：%s", ErrUnavailable, name)
		}
	}
	for name, expected := range manifest.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." || filepath.Base(name) != name || strings.ContainsAny(name, `/\\:`) {
			return fmt.Errorf("%w：清单文件名无效", ErrUnavailable)
		}
		file, err := os.Open(filepath.Join(directory, name))
		if err != nil {
			return fmt.Errorf("%w：%s", ErrUnavailable, name)
		}
		hash := sha256.New()
		_, err = io.Copy(hash, file)
		closeErr := file.Close()
		if err != nil || closeErr != nil || hex.EncodeToString(hash.Sum(nil)) != expected {
			return fmt.Errorf("%w：%s 校验失败", ErrUnavailable, name)
		}
	}
	return ctx.Err()
}
