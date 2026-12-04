// Command ocr-assets prepares pinned native build inputs, then seals a complete
// OCR bundle after CMake has installed the worker. Downloads are build-time only.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"grabvault/internal/ocr"
)

//go:embed dependencies.json
var lock []byte

type dependency struct{ Name, URL, SHA256 string }

func main() {
	cache := flag.String("cache", "build/ocr-deps", "Pinned download and source cache")
	out := flag.String("out", "resources/windows-amd64/ocr", "OCR bundle directory")
	platform := flag.String("platform", "windows/amd64", "Native target: windows/amd64 or linux/amd64 (validation)")
	finalize := flag.Bool("finalize", false, "Verify and seal an already built bundle; no downloads")
	flag.Parse()
	var err error
	if *finalize {
		err = seal(*out)
	} else {
		err = prepare(*cache, *out, *platform)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fetch(ctx context.Context, dir string, dep dependency) error {
	target := filepath.Join(dir, dep.Name)
	if sum, _ := digest(target); sum == dep.SHA256 {
		return nil
	}
	fmt.Println("Downloading", dep.Name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dep.URL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", dep.Name, resp.Status)
	}
	tmp, err := os.CreateTemp(dir, ".ocr-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(tmp, hash), resp.Body)
	if err := errors.Join(copyErr, tmp.Close()); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != dep.SHA256 {
		return fmt.Errorf("SHA-256 mismatch: %s", dep.Name)
	}
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Rename(tmp.Name(), target)
}

func copyFile(source, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.Create(target)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}

func untar(source, directory string) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	t := tar.NewReader(gz)
	for {
		header, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.FromSlash(header.Name)
		if !filepath.IsLocal(name) || strings.Contains(header.Name, `\`) {
			return errors.New("non-local archive path")
		}
		target := filepath.Join(directory, name)
		if header.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
		} else if header.Typeflag == tar.TypeReg {
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(header.Mode)&0755)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, t)
			if err := errors.Join(err, out.Close()); err != nil {
				return err
			}
		}
	}
}

func prepare(cache, out, platform string) error {
	if platform != "windows/amd64" && platform != "linux/amd64" {
		return errors.New("unsupported native target")
	}
	if err := os.MkdirAll(cache, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	var deps []dependency
	if err := json.Unmarshal(lock, &deps); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	for _, dep := range deps {
		if err := fetch(ctx, cache, dep); err != nil {
			return err
		}
	}
	for _, name := range []string{"det.onnx", "rec.onnx", "keys.txt", "LICENSE-PaddleOCR.txt"} {
		if err := copyFile(filepath.Join(cache, name), filepath.Join(out, name)); err != nil {
			return err
		}
	}
	for _, name := range []string{"opencv", "clipper"} {
		// Re-extract the checked source archive so local cache edits cannot
		// silently alter a release binary.
		if err := untar(filepath.Join(cache, name+".tar.gz"), filepath.Join(cache, name)); err != nil {
			return err
		}
	}
	for source, target := range map[string]string{
		"opencv/opencv-4.12.0/LICENSE":            "LICENSE-OpenCV.txt",
		"clipper/Clipper2-Clipper2_1.5.4/LICENSE": "LICENSE-Clipper2.txt",
	} {
		if err := copyFile(filepath.Join(cache, filepath.FromSlash(source)), filepath.Join(out, target)); err != nil {
			return err
		}
	}
	var notices strings.Builder
	for _, name := range []string{"libpng", "zlib"} {
		license, err := os.ReadFile(filepath.Join(cache, "opencv", "opencv-4.12.0", "3rdparty", name, "LICENSE"))
		if err != nil {
			return err
		}
		fmt.Fprintf(&notices, "%s\n\n%s\n\n", name, license)
	}
	if err := os.WriteFile(filepath.Join(out, "OpenCV-ThirdPartyNotices.txt"), []byte(notices.String()), 0644); err != nil {
		return err
	}
	z, err := zip.OpenReader(filepath.Join(cache, "ort.nupkg"))
	if err != nil {
		return err
	}
	defer z.Close()
	runtimePrefix := "runtimes/win-x64/native/"
	if platform == "linux/amd64" {
		runtimePrefix = "runtimes/linux-x64/native/"
	}
	for _, file := range z.File {
		var target string
		switch {
		case strings.HasPrefix(file.Name, "build/native/include/"):
			target = filepath.Join(cache, "ort", "include", filepath.Base(file.Name))
		case strings.HasPrefix(file.Name, runtimePrefix):
			target = filepath.Join(cache, "ort", "lib", filepath.Base(file.Name))
		case file.Name == "LICENSE":
			target = filepath.Join(out, "LICENSE-ONNXRuntime.txt")
		case file.Name == "ThirdPartyNotices.txt":
			target = filepath.Join(out, "ONNXRuntime-ThirdPartyNotices.txt")
		default:
			continue
		}
		if file.FileInfo().IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		dst, err := os.Create(target)
		if err != nil {
			src.Close()
			return err
		}
		_, err = io.Copy(dst, src)
		if err := errors.Join(err, src.Close(), dst.Close()); err != nil {
			return err
		}
	}
	libs := []string{"onnxruntime.dll", "onnxruntime_providers_shared.dll"}
	if platform == "linux/amd64" {
		libs = []string{"libonnxruntime.so", "libonnxruntime_providers_shared.so"}
	}
	for _, name := range libs {
		if err := copyFile(filepath.Join(cache, "ort", "lib", name), filepath.Join(out, name)); err != nil {
			return err
		}
	}
	if platform == "linux/amd64" {
		if err := copyFile(filepath.Join(out, "libonnxruntime.so"), filepath.Join(out, "libonnxruntime.so.1")); err != nil {
			return err
		}
	}
	return nil
}

func seal(directory string) error {
	files, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	manifest := ocr.BundleManifest{Model: ocr.Model, Files: map[string]string{}}
	for _, file := range files {
		if file.IsDir() || file.Name() == "manifest.json" {
			continue
		}
		if file.Type()&os.ModeSymlink != 0 {
			return errors.New("OCR bundle must contain regular files")
		}
		sum, err := digest(filepath.Join(directory, file.Name()))
		if err != nil {
			return err
		}
		manifest.Files[file.Name()] = sum
	}
	// Pin the model/dictionary independently of the generated binary manifest.
	var deps []dependency
	if err := json.Unmarshal(lock, &deps); err != nil {
		return err
	}
	for _, dep := range deps {
		if strings.HasSuffix(dep.Name, ".onnx") || dep.Name == "keys.txt" {
			if manifest.Files[dep.Name] != dep.SHA256 {
				return fmt.Errorf("model mismatch: %s", dep.Name)
			}
		}
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(directory, "manifest.json"), append(data, '\n'), 0644); err != nil {
		return err
	}
	return ocr.VerifyBundle(context.Background(), directory)
}
