//go:build windows

package update

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestPortableHelperProcess(t *testing.T) {
	file := os.Getenv("GRABVAULT_UPDATE_TEST_PLAN")
	if file == "" {
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var p plan
	if err = json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	if err = runPlan(p); err != nil {
		t.Fatal(err)
	}
}

func TestPortableHelperWaitsReplacesAndRestarts(t *testing.T) {
	dir, err := os.MkdirTemp(t.TempDir(), "update-")
	if err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	payload := filepath.Join(dir, "payload")
	os.Mkdir(payload, 0700)
	// A small Windows utility stands in for the restarted app. No real installed
	// program, user history or physical desktop is touched by this test.
	native := filepath.Join(os.Getenv("SystemRoot"), "System32", "whoami.exe")
	for _, to := range []string{filepath.Join(target, "GrabVault.exe"), filepath.Join(payload, "GrabVault.exe")} {
		if err = copyFile(native, to); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(target, "resource.txt"), []byte("old"), 0600)
	os.WriteFile(filepath.Join(target, "user.txt"), []byte("keep"), 0600)
	os.WriteFile(filepath.Join(payload, "resource.txt"), []byte("new"), 0600)
	archive := filepath.Join(dir, "package.zip")
	os.WriteFile(archive, []byte("verified fixture"), 0600)
	sum := sha256.Sum256([]byte("verified fixture"))
	parent := exec.Command("cmd.exe", "/c", "exit", "0")
	if err = parent.Start(); err != nil {
		t.Fatal(err)
	}
	pid := parent.Process.Pid
	if err = parent.Wait(); err != nil {
		t.Fatal(err)
	}
	p := plan{Package: Package{Dir: dir, Path: archive, SHA256: fmt.Sprintf("%x", sum), Mode: Portable}, Parent: pid, Executable: filepath.Join(target, "GrabVault.exe"), Payload: payload}
	data, _ := json.Marshal(p)
	file := filepath.Join(dir, "plan.json")
	os.WriteFile(file, data, 0600)
	executable, _ := os.Executable()
	helper := filepath.Join(dir, "GrabVault-update-helper.exe")
	if err = copyFile(executable, helper); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(helper, "-test.run=^TestPortableHelperProcess$", "-test.timeout=20s")
	command.Env = append(os.Environ(), "GRABVAULT_UPDATE_TEST_PLAN="+file)
	if output, e := command.CombinedOutput(); e != nil {
		t.Fatalf("update helper failed: %v\n%s", e, output)
	}
	for name, want := range map[string]string{"resource.txt": "new", "user.txt": "keep"} {
		data, e := os.ReadFile(filepath.Join(target, name))
		if e != nil || string(data) != want {
			t.Fatalf("%s=%q %v", name, data, e)
		}
	}
	// Wait for the restarted utility to leave its executable before TempDir cleanup.
	deadline := time.Now().Add(3 * time.Second)
	for {
		err = os.Remove(filepath.Join(target, "GrabVault.exe"))
		if err == nil || os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
