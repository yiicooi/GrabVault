package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fixtureRelease(data []byte) Release {
	hash := sha256.Sum256(data)
	prefix := ReleasesURL + "/download/v0.4.0/"
	return Release{Version: "0.4.0", Tag: "v0.4.0", URL: ReleasesURL + "/tag/v0.4.0", Mode: Portable, Available: true, Asset: Asset{Name: "GrabVault-Portable-x64.zip", URL: prefix + "GrabVault-Portable-x64.zip", Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", hash)}, Checksums: Asset{Name: "SHA256SUMS.txt", URL: prefix + "SHA256SUMS.txt"}}
}
func testClient(t *testing.T, body []byte) (*Client, Release) {
	t.Helper()
	r := fixtureRelease(body)
	sum := sha256.Sum256(body)
	c := NewClient(Portable)
	c.CacheDir = t.TempDir()
	c.HTTP = &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if err := req.Context().Err(); err != nil {
			return nil, err
		}
		var result []byte
		switch req.URL.String() {
		case "https://api.github.com/repos/" + Repository + "/releases/latest":
			result, _ = json.Marshal(map[string]any{"tag_name": r.Tag, "body": "Release notes", "assets": []Asset{r.Asset, r.Checksums}})
		case r.Asset.URL:
			result = body
		case r.Checksums.URL:
			result = []byte(fmt.Sprintf("%x  %s\n", sum, r.Asset.Name))
		default:
			t.Errorf("unexpected request: %s", req.URL)
			return nil, errors.New("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(result)), Header: make(http.Header), Request: req}, nil
	})}
	return c, r
}
func TestCheckUsesSemanticVersionAndStableRelease(t *testing.T) {
	c, _ := testClient(t, []byte("payload"))
	for _, tc := range []struct {
		current string
		want    bool
	}{{"0.3.99", true}, {"0.4.0", false}, {"0.10.0", false}, {"1.0.0", false}} {
		r, err := c.Check(context.Background(), tc.current)
		if err != nil || r.Available != tc.want || r.Version != "0.4.0" {
			t.Fatalf("check %s: %+v %v", tc.current, r, err)
		}
	}
	for _, tag := range []string{"v1.2.3-beta", "v1.2.03", "v1.2", "v1.2.3/evil"} {
		if _, err := parseVersion(tag); err == nil {
			t.Errorf("invalid tag accepted: %s", tag)
		}
	}
	for _, wire := range []string{`{"tag_name":"v0.4.0","prerelease":true}`, `{"tag_name":"v0.4.0","draft":true}`, `{"tag_name":"v0.4.0","assets":[]}`} {
		c.HTTP.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(wire))}, nil
		})
		if _, err := c.Check(context.Background(), "0.3.23"); err == nil {
			t.Fatalf("invalid release accepted: %s", wire)
		}
	}
}
func TestDownloadVerifiesCompletePackage(t *testing.T) {
	payload := []byte("verified update package")
	c, r := testClient(t, payload)
	var progress []Progress
	pkg, err := c.Download(context.Background(), r, func(p Progress) { progress = append(progress, p) })
	if err != nil {
		t.Fatal(err)
	}
	defer pkg.Cleanup()
	data, err := os.ReadFile(pkg.Path)
	if err != nil || !bytes.Equal(data, payload) {
		t.Fatal("download not preserved")
	}
	if len(progress) == 0 || progress[len(progress)-1].Downloaded != int64(len(payload)) {
		t.Fatal("download progress missing")
	}
	if err = verifyPackage(pkg); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(pkg.Path, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = verifyPackage(pkg); err == nil {
		t.Fatal("changed package passed final verification")
	}
}
func TestRejectUntrustedAssetAndCorruptDownloads(t *testing.T) {
	c, r := testClient(t, []byte("payload"))
	r.Asset.URL = "https://example.com/payload.exe"
	if _, err := c.Download(context.Background(), r, nil); err == nil {
		t.Fatal("external executable URL accepted")
	}
	c, r = testClient(t, []byte("payload"))
	r.Asset.Size++
	if _, err := c.Download(context.Background(), r, nil); err == nil {
		t.Fatal("truncated download accepted")
	}
	entries, _ := os.ReadDir(c.CacheDir)
	if len(entries) != 0 {
		t.Fatal("partial download retained")
	}
	c, r = testClient(t, []byte("payload"))
	r.Asset.Digest = "sha256:" + strings.Repeat("0", 64)
	if _, err := c.Download(context.Background(), r, nil); err == nil {
		t.Fatal("conflicting checksum metadata accepted")
	}
	if _, err := checksum([]byte(strings.Repeat("a", 64)+"  file\n"+strings.Repeat("b", 64)+"  file\n"), "file"); err == nil {
		t.Fatal("duplicate checksums accepted")
	}
}
func TestCanceledDownloadCleansPartialFiles(t *testing.T) {
	c, r := testClient(t, bytes.Repeat([]byte("x"), 100000))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := c.Download(ctx, r, func(Progress) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	entries, _ := os.ReadDir(c.CacheDir)
	if len(entries) != 0 {
		t.Fatal("canceled package retained")
	}
}
func TestVerifyPackageRejectsUnscopedPaths(t *testing.T) {
	pkg := Package{Dir: t.TempDir(), Path: filepath.Join(t.TempDir(), "payload.exe"), Mode: Installer}
	if err := verifyPackage(pkg); err == nil {
		t.Fatal("unscoped update path accepted")
	}
}

func TestOfficialReleaseMetadata(t *testing.T) {
	if os.Getenv("GRABVAULT_CHECK_RELEASE_METADATA") != "1" {
		t.Skip("manual network check")
	}
	for _, mode := range []Mode{Installer, Portable} {
		client := NewClient(mode)
		release, err := client.Check(context.Background(), "0.0.0")
		if err != nil {
			t.Fatal(err)
		}
		if !release.Available || release.Asset.Size <= 0 || release.Checksums.Name != "SHA256SUMS.txt" {
			t.Fatalf("incomplete official release: %+v", release)
		}
		t.Logf("%s: %s %s (%d bytes)", mode, release.Version, release.Asset.Name, release.Asset.Size)
	}
}
