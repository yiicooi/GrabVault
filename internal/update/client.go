// Package update checks and downloads complete releases from the official repository.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const Repository = "yiicooi/GrabVault"
const ReleasesURL = "https://github.com/" + Repository + "/releases"
const maxDownload = int64(1 << 30)

type Mode string

const (
	Installer   Mode = "installer"
	Portable    Mode = "portable"
	Unsupported Mode = "unsupported"
)

func DetectMode(executable string) Mode {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return Unsupported
	}
	if !strings.EqualFold(filepath.Base(executable), "GrabVault.exe") {
		return Unsupported
	}
	if info, err := os.Stat(filepath.Join(filepath.Dir(executable), "Uninstall.exe")); err == nil && info.Mode().IsRegular() {
		return Installer
	}
	return Portable
}

type Asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}
type Release struct {
	Version, Tag, URL, Notes string
	Available                bool
	Mode                     Mode
	Asset, Checksums         Asset
}
type Progress struct{ Downloaded, Total int64 }
type Package struct {
	Dir, Path, SHA256, Version string
	Mode                       Mode
}

func (p Package) Cleanup() {
	if filepath.IsAbs(p.Dir) && strings.HasPrefix(filepath.Base(p.Dir), "update-") {
		_ = os.RemoveAll(p.Dir)
	}
}

type Service interface {
	Check(context.Context, string) (Release, error)
	Download(context.Context, Release, func(Progress)) (Package, error)
}
type Client struct {
	HTTP     *http.Client
	Mode     Mode
	CacheDir string
}

func NewClient(mode Mode) *Client {
	return &Client{Mode: mode, HTTP: &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 20 * time.Second}, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 8 {
			return errors.New("更新下载重定向过多")
		}
		if req.URL.Scheme != "https" {
			return errors.New("更新下载必须使用 HTTPS")
		}
		return nil
	}}}
}
func parseVersion(value string) ([3]uint64, error) {
	var result [3]uint64
	value = strings.TrimPrefix(value, "v")
	parts := strings.Split(value, ".")
	if len(parts) != 3 {
		return result, errors.New("无效的更新版本号")
	}
	for i, p := range parts {
		if p == "" || (len(p) > 1 && p[0] == '0') {
			return result, errors.New("无效的更新版本号")
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return result, errors.New("无效的更新版本号")
			}
		}
		n, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return result, errors.New("无效的更新版本号")
		}
		result[i] = n
	}
	return result, nil
}
func newer(latest, current [3]uint64) bool {
	for i := range latest {
		if latest[i] != current[i] {
			return latest[i] > current[i]
		}
	}
	return false
}
func (c *Client) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "GrabVault-Updater")
	req.Header.Set("Accept", "application/vnd.github+json")
	response, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		if response.StatusCode == 403 || response.StatusCode == 429 {
			return nil, errors.New("检查更新过于频繁，请稍后重试")
		}
		return nil, fmt.Errorf("更新服务器返回 HTTP %d", response.StatusCode)
	}
	return response, nil
}
func readBounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("更新响应过大")
	}
	return data, err
}
func (c *Client) Check(ctx context.Context, current string) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	original, err := parseVersion(current)
	if err != nil {
		return Release{}, err
	}
	response, err := c.get(ctx, "https://api.github.com/repos/"+Repository+"/releases/latest")
	if err != nil {
		return Release{}, err
	}
	defer response.Body.Close()
	data, err := readBounded(response.Body, 2<<20)
	if err != nil {
		return Release{}, err
	}
	var wire struct {
		Tag               string `json:"tag_name"`
		Body              string `json:"body"`
		Draft, Prerelease bool
		Assets            []Asset `json:"assets"`
	}
	if err = json.Unmarshal(data, &wire); err != nil {
		return Release{}, errors.New("更新信息格式无效")
	}
	latest, err := parseVersion(wire.Tag)
	if err != nil {
		return Release{}, err
	}
	if wire.Draft || wire.Prerelease {
		return Release{}, errors.New("更新渠道未返回稳定版本")
	}
	release := Release{Version: strings.TrimPrefix(wire.Tag, "v"), Tag: wire.Tag, URL: ReleasesURL + "/tag/" + wire.Tag, Notes: wire.Body, Available: newer(latest, original), Mode: c.Mode}
	if !release.Available || c.Mode == Unsupported {
		return release, nil
	}
	name := "GrabVault-Setup-x64.exe"
	if c.Mode == Portable {
		name = "GrabVault-Portable-x64.zip"
	}
	for _, asset := range wire.Assets {
		if asset.Name == name {
			release.Asset = asset
		}
		if asset.Name == "SHA256SUMS.txt" {
			release.Checksums = asset
		}
	}
	if err = validateRelease(release); err != nil {
		return Release{}, err
	}
	return release, nil
}
func validateRelease(r Release) error {
	if _, err := parseVersion(r.Tag); err != nil {
		return err
	}
	if r.Version != strings.TrimPrefix(r.Tag, "v") {
		return errors.New("更新版本不一致")
	}
	name := "GrabVault-Setup-x64.exe"
	if r.Mode == Portable {
		name = "GrabVault-Portable-x64.zip"
	} else if r.Mode != Installer {
		return errors.New("当前平台不支持自动安装更新")
	}
	prefix := ReleasesURL + "/download/" + r.Tag + "/"
	if r.Asset.Name != name || r.Checksums.Name != "SHA256SUMS.txt" || r.Asset.URL != prefix+name || r.Checksums.URL != prefix+"SHA256SUMS.txt" || r.Asset.Size <= 0 || r.Asset.Size > maxDownload {
		return errors.New("更新发布文件缺失或地址无效")
	}
	return nil
}
func checksum(data []byte, name string) (string, error) {
	found := ""
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != name {
			continue
		}
		raw, err := hex.DecodeString(fields[0])
		if err != nil || len(raw) != sha256.Size || found != "" {
			return "", errors.New("更新校验文件无效")
		}
		found = strings.ToLower(fields[0])
	}
	if found == "" {
		return "", errors.New("更新校验文件缺少下载项")
	}
	return found, nil
}

type progressWriter struct {
	file        io.Writer
	notify      func(Progress)
	size, total int64
	last        time.Time
}

func (w *progressWriter) Write(data []byte) (int, error) {
	n, err := w.file.Write(data)
	w.size += int64(n)
	if w.notify != nil && time.Since(w.last) >= 200*time.Millisecond {
		w.last = time.Now()
		w.notify(Progress{w.size, w.total})
	}
	return n, err
}
func (c *Client) Download(ctx context.Context, r Release, notify func(Progress)) (pkg Package, err error) {
	if err = validateRelease(r); err != nil {
		return pkg, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	response, err := c.get(ctx, r.Checksums.URL)
	if err != nil {
		return pkg, err
	}
	sums, readErr := readBounded(response.Body, 64<<10)
	response.Body.Close()
	if readErr != nil {
		return pkg, readErr
	}
	expected, err := checksum(sums, r.Asset.Name)
	if err != nil {
		return pkg, err
	}
	if r.Asset.Digest != "" && r.Asset.Digest != "sha256:"+expected {
		return pkg, errors.New("更新文件校验信息不一致")
	}
	cache := c.CacheDir
	if cache == "" {
		cache, err = os.UserCacheDir()
		if err != nil {
			return pkg, err
		}
		cache = filepath.Join(cache, "GrabVault", "updates")
	}
	if err = os.MkdirAll(cache, 0700); err != nil {
		return pkg, err
	}
	if entries, e := os.ReadDir(cache); e == nil {
		for _, entry := range entries {
			if entry.IsDir() && strings.HasPrefix(entry.Name(), "update-") {
				if info, e := entry.Info(); e == nil && time.Since(info.ModTime()) > 7*24*time.Hour {
					_ = os.RemoveAll(filepath.Join(cache, entry.Name()))
				}
			}
		}
	}
	pkg.Dir, err = os.MkdirTemp(cache, "update-")
	if err != nil {
		return pkg, err
	}
	defer func() {
		if err != nil {
			pkg.Cleanup()
		}
	}()
	pkg.Path = filepath.Join(pkg.Dir, r.Asset.Name)
	pkg.Version, pkg.Mode, pkg.SHA256 = r.Version, r.Mode, expected
	file, err := os.OpenFile(pkg.Path+".part", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return pkg, err
	}
	defer file.Close()
	response, err = c.get(ctx, r.Asset.URL)
	if err != nil {
		return pkg, err
	}
	defer response.Body.Close()
	hash := sha256.New()
	progress := &progressWriter{file: io.MultiWriter(file, hash), total: r.Asset.Size, notify: notify}
	n, err := io.Copy(progress, io.LimitReader(response.Body, r.Asset.Size+1))
	if err != nil {
		return pkg, err
	}
	if err = ctx.Err(); err != nil {
		return pkg, err
	}
	if n != r.Asset.Size || hex.EncodeToString(hash.Sum(nil)) != expected {
		return pkg, errors.New("更新文件校验失败，请重新下载")
	}
	if err = file.Sync(); err != nil {
		return pkg, err
	}
	if err = file.Close(); err != nil {
		return pkg, err
	}
	if err = os.Rename(pkg.Path+".part", pkg.Path); err != nil {
		return pkg, err
	}
	if notify != nil {
		notify(Progress{n, n})
	}
	return pkg, nil
}
