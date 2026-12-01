package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Stable names keep the README's latest-release links valid across versions.
func prepareRelease(sourceDir, releaseDir, version string) error {
	assets := []struct{ source, name string }{
		{"grabvault-setup-" + version + "-amd64.exe", "GrabVault-Setup-x64.exe"},
		{"grabvault-portable-" + version + "-amd64.zip", "GrabVault-Portable-x64.zip"},
	}
	// Validate both inputs before touching the release staging directory.
	for _, asset := range assets {
		info, err := os.Stat(filepath.Join(sourceDir, asset.source))
		if err != nil {
			return fmt.Errorf("发布文件缺失 %s：%w", asset.source, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("发布文件不是普通文件：%s", asset.source)
		}
	}
	if err := os.MkdirAll(releaseDir, 0755); err != nil {
		return err
	}
	var sums strings.Builder
	for _, asset := range assets {
		digest, err := copyReleaseAsset(filepath.Join(sourceDir, asset.source), filepath.Join(releaseDir, asset.name))
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", digest, asset.name)
	}
	if err := os.WriteFile(filepath.Join(releaseDir, "SHA256SUMS.txt"), []byte(sums.String()), 0644); err != nil {
		return err
	}
	fmt.Println(releaseDir)
	return nil
}
func copyReleaseAsset(source, target string) ([]byte, error) {
	src, err := os.Open(source)
	if err != nil {
		return nil, err
	}
	dst, err := os.Create(target)
	if err != nil {
		return nil, errors.Join(err, src.Close())
	}
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(dst, hash), src)
	if err := errors.Join(copyErr, src.Close(), dst.Close()); err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}
