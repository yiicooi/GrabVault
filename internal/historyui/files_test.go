package historyui

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

func TestFilePreviewFilterOpenAndCopy(t *testing.T) {
	a, _, _ := actionTestApp(t)
	paths := []string{filepath.Join(t.TempDir(), "项目资料 中文.txt"), filepath.Join(t.TempDir(), "screenshots")}
	if err := os.WriteFile(paths[0], []byte("keep original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths[1], 0700); err != nil {
		t.Fatal(err)
	}
	content, err := history.NewFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.config.Store.Add(a.config.Context, content)
	if err != nil {
		t.Fatal(err)
	}
	a.Reload()
	tt := ui.NewTester(a.view, float32(1000), float32(680))
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.items) != 1 || a.items[0].ID != e.ID || a.historyQuery().Category != history.FilePaths || !reflect.DeepEqual(a.previewFiles, paths) {
		t.Fatal("file filtering or preview failed", a.items, a.previewFiles)
	}
	var opened string
	a.config.OpenPath = func(path string) error { opened = path; return nil }
	if err := tt.Click("打开文件 " + paths[0]); err != nil {
		t.Fatal(err)
	}
	if opened != paths[0] {
		t.Fatal("open action targeted a different path", opened)
	}
	clipboard := &testutil.MemoryClipboard{}
	a.config.Clipboard = clipboard
	if err := tt.Click("复制内容"); err != nil {
		t.Fatal(err)
	}
	got, err := clipboard.Read(context.Background())
	gotPaths, pathsErr := got.FilePaths()
	if err != nil || pathsErr != nil || !reflect.DeepEqual(gotPaths, paths) {
		t.Fatal("file copy lost paths", gotPaths, err, pathsErr)
	}
	if err := os.Remove(paths[0]); err != nil {
		t.Fatal(err)
	}
	opened = ""
	a.openHistoryFile(paths[0])
	if opened != "" || !strings.Contains(a.status, "无法打开") {
		t.Fatal("missing file did not show an error", a.status)
	}
}

func TestFilesAndCodePreviewStateAreDiscardedOnSwitchAndRelease(t *testing.T) {
	a, plain, _ := actionTestApp(t)
	c, _ := history.NewFiles([]string{filepath.Join(t.TempDir(), "file.txt")})
	file, err := a.config.Store.Add(a.config.Context, c)
	if err != nil {
		t.Fatal(err)
	}
	code, err := a.config.Store.Add(a.config.Context, history.Content{Kind: history.Text, Data: []byte("package main\nfunc main() {}")})
	if err != nil {
		t.Fatal(err)
	}
	a.loadPreview(file)
	if len(a.previewFiles) != 1 || a.previewCode != nil {
		t.Fatal("wrong files state")
	}
	a.loadPreview(code)
	if a.previewFiles != nil || a.previewCode == nil {
		t.Fatal("file state leaked into code")
	}
	a.loadPreview(plain)
	if a.previewCode != nil || a.previewFiles != nil {
		t.Fatal("special preview leaked into ordinary text")
	}
	a.loadPreview(code)
	a.Release()
	if a.previewCode != nil || a.previewFiles != nil {
		t.Fatal("release retained preview resources")
	}
	var jobs []func()
	a.config.Task = func(fn func()) { jobs = append(jobs, fn) }
	a.loadPreview(file)
	a.loadPreview(code)
	jobs[0]()
	jobs[1]()
	if a.previewCode == nil || a.previewFiles != nil || a.previewID != code.ID {
		t.Fatal("stale file task replaced code preview")
	}
}

func TestFilePreviewLayoutInBothThemes(t *testing.T) {
	a, _, _ := actionTestApp(t)
	paths := []string{filepath.Join(t.TempDir(), "项目资料.pdf"), filepath.Join(t.TempDir(), strings.Repeat("长文件夹名称", 10), "screenshots")}
	c, err := history.NewFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.config.Store.Add(a.config.Context, c)
	if err != nil {
		t.Fatal(err)
	}
	a.Filter(history.Query{Category: history.FilePaths})
	for _, size := range [][2]int{{1000, 680}, {800, 500}} {
		a.loadPreview(e)
		tt := ui.NewTester(a.view, float32(size[0]), float32(size[1]))
		for _, dark := range []bool{false, true} {
			tt.SetDark(dark)
			for _, label := range []string{"文件预览列表", "文件路径 " + paths[0], "打开文件 " + paths[0], "打开文件 " + paths[1], "复制内容"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+1 || r.Y+r.H > float32(size[1])+1 {
					t.Fatalf("clipped %q at %v dark=%v: %+v", label, size, dark, r)
				}
			}
			if size[0] == 1000 {
				name := "history-files.png"
				if dark {
					name = "history-files-dark.png"
				}
				testutil.WritePreview(t, tt.Image(), name)
			}
		}
	}
}
