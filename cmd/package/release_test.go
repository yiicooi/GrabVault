package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareReleaseStableAssetsAndChecksums(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	files := map[string]string{
		"grabvault-setup-1.2.3-amd64.exe":    "installer bytes",
		"grabvault-portable-1.2.3-amd64.zip": "portable bytes",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(source, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := prepareRelease(source, target, "1.2.3"); err != nil {
		t.Fatal(err)
	}
	checksums, err := os.ReadFile(filepath.Join(target, "SHA256SUMS.txt"))
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{"GrabVault-Setup-x64.exe": "installer bytes", "GrabVault-Portable-x64.zip": "portable bytes"}
	lines := strings.Split(strings.TrimSpace(string(checksums)), "\n")
	if len(lines) != len(expected) {
		t.Fatal("release checksums don't cover the downloadable assets")
	}
	for _, line := range lines {
		fields := strings.SplitN(line, "  ", 2)
		if len(fields) != 2 {
			t.Fatalf("invalid checksum line: %s", line)
		}
		content, ok := expected[fields[1]]
		if !ok {
			t.Fatalf("unexpected release file: %s", fields[1])
		}
		data, err := os.ReadFile(filepath.Join(target, fields[1]))
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(data)
		if string(data) != content || fields[0] != hex.EncodeToString(hash[:]) {
			t.Fatalf("release asset content or checksum changed: %s", fields[1])
		}
		delete(expected, fields[1])
	}
	if len(expected) != 0 {
		t.Fatal("duplicate or missing release checksum")
	}
}
func TestPrepareReleaseRequiresInstallerAndPortable(t *testing.T) {
	for _, missing := range []string{"grabvault-setup-1.2.3-amd64.exe", "grabvault-portable-1.2.3-amd64.zip"} {
		t.Run(missing, func(t *testing.T) {
			source := t.TempDir()
			target := filepath.Join(t.TempDir(), "release")
			for _, name := range []string{"grabvault-setup-1.2.3-amd64.exe", "grabvault-portable-1.2.3-amd64.zip"} {
				if name != missing {
					if err := os.WriteFile(filepath.Join(source, name), []byte("asset"), 0644); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := prepareRelease(source, target, "1.2.3"); err == nil {
				t.Fatal("incomplete release accepted")
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatal("incomplete release modified the staging directory")
			}
		})
	}
}
