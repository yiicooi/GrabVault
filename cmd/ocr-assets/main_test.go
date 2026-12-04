package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestFetchRejectsWrongDigestAndReusesCheckedCache(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); _, _ = w.Write([]byte("verified model")) }))
	defer server.Close()
	dir := t.TempDir()
	dep := dependency{Name: "model.onnx", URL: server.URL, SHA256: "incorrect"}
	if err := fetch(context.Background(), dir, dep); err == nil {
		t.Fatal("incorrect checksum accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, dep.Name)); !os.IsNotExist(err) {
		t.Fatal("unverified download was installed")
	}
	hash := sha256.Sum256([]byte("verified model"))
	dep.SHA256 = hex.EncodeToString(hash[:])
	if err := fetch(context.Background(), dir, dep); err != nil {
		t.Fatal(err)
	}
	if err := fetch(context.Background(), dir, dep); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatal("valid cache was downloaded again", calls.Load())
	}
}

func TestSourceArchiveCannotEscapeCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tarball := tar.NewWriter(gz)
	if err := tarball.WriteHeader(&tar.Header{Name: "../escape", Size: 1, Mode: 0644}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarball.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := tarball.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := untar(path, filepath.Join(dir, "cache")); err == nil {
		t.Fatal("non-local source path accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape")); !os.IsNotExist(err) {
		t.Fatal("archive escaped cache")
	}
}
