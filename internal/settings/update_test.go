package settings

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/branding"
	"grabvault/internal/testutil"
	"grabvault/internal/update"
)

type fakeUpdates struct {
	checks, downloads int
	release           update.Release
	pkg               update.Package
	err               error
}

func (f *fakeUpdates) Check(context.Context, string) (update.Release, error) {
	f.checks++
	return f.release, f.err
}
func (f *fakeUpdates) Download(_ context.Context, _ update.Release, notify func(update.Progress)) (update.Package, error) {
	f.downloads++
	notify(update.Progress{Downloaded: 100, Total: 100})
	return f.pkg, f.err
}
func updateFixture(t *testing.T) *fakeUpdates {
	t.Helper()
	dir, err := os.MkdirTemp(t.TempDir(), "update-")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "package.zip")
	if err = os.WriteFile(file, []byte("payload"), 0600); err != nil {
		t.Fatal(err)
	}
	return &fakeUpdates{release: update.Release{Version: "0.4.0", URL: update.ReleasesURL + "/tag/v0.4.0", Notes: "Example release notes", Mode: update.Portable, Available: true}, pkg: update.Package{Dir: dir, Path: file, Mode: update.Portable, Version: "0.4.0"}}
}
func TestUpdateCheckDownloadAndInstallAreSeparateActions(t *testing.T) {
	service := updateFixture(t)
	installed, quit := 0, 0
	opened := ""
	a := New(Config{Updates: service, UpdateMode: update.Portable, InstallUpdate: func(context.Context, update.Package) error { installed++; return nil }, QuitForUpdate: func() { quit++ }, OpenRelease: func(url string) error { opened = url; return nil }})
	a.section = "about"
	tt := ui.NewTester(a.view, float32(windowWidth), float32(windowHeight))
	if !tt.HasText("v" + branding.Version) {
		t.Fatal("current version not shown")
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	if service.checks != 1 || !tt.HasText("发现新版本 v0.4.0") || installed != 0 {
		t.Fatal("check triggered installation or failed to display the release")
	}
	if err := tt.Click("发布页面"); err != nil {
		t.Fatal(err)
	}
	if opened != service.release.URL {
		t.Fatal("release page incorrect")
	}
	if err := tt.Click("下载更新"); err != nil {
		t.Fatal(err)
	}
	if service.downloads != 1 || installed != 0 || !tt.HasText("下载已完成，校验通过") {
		t.Fatal("download installed without a user action")
	}
	testutil.WritePreview(t, tt.Image(), "settings-update-ready.png")
	if err := tt.Click("立即更新并重启"); err != nil {
		t.Fatal(err)
	}
	if installed != 1 || quit != 1 || !a.Installing() {
		t.Fatal("installation did not launch and quit")
	}
}
func TestCancelIgnoresLateChecksAndDownloads(t *testing.T) {
	service := updateFixture(t)
	var jobs []func()
	a := New(Config{Updates: service, Task: func(fn func()) { jobs = append(jobs, fn) }})
	a.checkUpdate()
	a.checkUpdate()
	if len(jobs) != 1 {
		t.Fatal("duplicate check")
	}
	a.cancelUpdate()
	jobs[0]()
	if a.updateRelease != nil || a.updateChecking {
		t.Fatal("late result replaced canceled check")
	}
	a.updateRelease = &service.release
	a.downloadUpdate()
	a.cancelUpdate()
	jobs[1]()
	if a.updatePackage.Path != "" || a.updateDownloading {
		t.Fatal("late download retained")
	}
	if _, err := os.Stat(service.pkg.Dir); !os.IsNotExist(err) {
		t.Fatal("late package not cleaned")
	}
}
func TestUpdateFailureKeepsApplicationRunningAndAllowsRetry(t *testing.T) {
	service := updateFixture(t)
	quit, attempts := 0, 0
	a := New(Config{Updates: service, InstallUpdate: func(context.Context, update.Package) error {
		attempts++
		if attempts == 1 {
			return errors.New("launch failed")
		}
		return nil
	}, QuitForUpdate: func() { quit++ }})
	a.updatePackage = service.pkg
	a.installUpdate()
	if quit != 0 || a.Installing() {
		t.Fatal("failed installer quit the application")
	}
	a.installUpdate()
	if quit != 1 || attempts != 2 {
		t.Fatal("installer retry failed")
	}
}
func TestNoUpdateAndUnsupportedPlatformHaveNoInstallAction(t *testing.T) {
	for _, available := range []bool{false, true} {
		service := &fakeUpdates{release: update.Release{Available: available, Version: "0.4.0", Mode: update.Unsupported}}
		a := New(Config{Updates: service, UpdateMode: update.Unsupported})
		a.section = "about"
		a.draft.Language = "en"
		tt := ui.NewTester(a.view, float32(504), float32(440))
		if err := tt.Click("Check for updates"); err != nil {
			t.Fatal(err)
		}
		if _, ok := tt.Find("Download update"); ok {
			t.Fatal("unsupported platform offered automatic installation")
		}
		if !available && !tt.HasText("You are up to date") {
			t.Fatal("up-to-date result missing")
		}
		for _, label := range []string{"Save settings", "Close", "Current version"} {
			r, ok := tt.Find(label)
			if !ok || r.Y+r.H > 440 {
				t.Fatalf("%s clipped: %+v", label, r)
			}
		}
	}
}
