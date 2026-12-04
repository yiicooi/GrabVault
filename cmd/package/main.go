// Command package produces a portable ZIP and checksums from a MyGo build.
package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"grabvault/internal/ocr"
)

func main() {
	dir := flag.String("dir", "dist/windows-amd64", "MyGo Windows output directory")
	releaseDir := flag.String("release-dir", "", "Prepare stable Windows release filenames in this directory")
	flag.Parse()
	if err := pack(*dir); err != nil {
		log.Fatal(err)
	}
	if *releaseDir != "" {
		version, err := projectVersion()
		if err != nil {
			log.Fatal(err)
		}
		if err = prepareRelease(*dir, *releaseDir, version); err != nil {
			log.Fatal(err)
		}
	}
}
func projectVersion() (string, error) {
	var config struct {
		Version string `json:"version"`
	}
	data, err := os.ReadFile("mygo.json")
	if err != nil {
		return "", err
	}
	if err = json.Unmarshal(data, &config); err != nil {
		return "", err
	}
	if config.Version == "" || strings.ContainsAny(config.Version, "/\\") {
		return "", errors.New("mygo.json 中的版本号无效")
	}
	return config.Version, nil
}
func pack(dir string) error {
	version, err := projectVersion()
	if err != nil {
		return err
	}
	if err := ocr.VerifyBundle(context.Background(), filepath.Join(dir, "ocr")); err != nil {
		return fmt.Errorf("OCR 发布资源不完整：%w", err)
	}
	for _, name := range []string{"GrabVault.exe", "Sqlitecore.dll", "THIRD_PARTY_NOTICES.md", "licenses/mygo.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("发布文件缺失 %s：%w", name, err)
		}
	}
	zipName := "grabvault-portable-" + version + "-amd64.zip"
	outPath := filepath.Join(dir, zipName)
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if strings.HasSuffix(name, ".zip") || name == "SHA256SUMS.txt" || strings.HasPrefix(name, "grabvault-setup-") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = "GrabVault/" + name
		header.Method = zip.Deflate
		entry, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = io.Copy(entry, src)
		return errors.Join(err, src.Close())
	})
	err = errors.Join(err, zw.Close())
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var sums strings.Builder
	for _, file := range files {
		name := file.Name()
		if file.IsDir() || (name != "GrabVault.exe" && name != "Sqlitecore.dll" && name != zipName && name != "grabvault-setup-"+version+"-amd64.exe") {
			continue
		}
		src, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, err = io.Copy(hash, src)
		err = errors.Join(err, src.Close())
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", hash.Sum(nil), name)
	}
	if err = os.WriteFile(filepath.Join(dir, "SHA256SUMS.txt"), []byte(sums.String()), 0644); err != nil {
		return err
	}
	fmt.Println(outPath)
	return nil
}
