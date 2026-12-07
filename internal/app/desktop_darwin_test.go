//go:build darwin && integration

package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"grabvault/internal/clipboard"
	"grabvault/internal/history"
	"grabvault/internal/platform"
	"grabvault/internal/testutil"
)

var macApp *App

func TestMain(m *testing.M) {
	testutil.RunDesktop(m, func(d *testutil.Desktop) {
		a := &App{ctx: d.Context, cancel: d.Cancel, source: d.Clipboard, screens: platform.Desktop{}, store: d.Store, settings: history.DefaultSettings(), dir: d.Directory}
		a.settings.HistoryShortcut = "Ctrl+Alt+Shift+F10"
		a.settings.CaptureShortcut = "Ctrl+Alt+Shift+F11"
		d.AfterStop = a.wg.Wait
		a.initFeatures()
		a.registerActivationHandlers()
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			a.releaseDesktopTray()
			mygo.GlobalShortcut.UnregisterAll()
			if a.monitor != nil {
				a.monitor.Close()
			}
		})
		a.createHistoryWindow()
		a.show()
		a.setupDesktop()
		macApp = a
	})
}

// This opt-in test temporarily replaces the system clipboard, then restores
// every original representation. Other native tests use MemoryClipboard.
func TestMacOSSystemClipboard(t *testing.T) {
	if os.Getenv("GRABVAULT_TEST_SYSTEM_CLIPBOARD") != "1" {
		t.Skip("set GRABVAULT_TEST_SYSTEM_CLIPBOARD=1 to test the system clipboard")
	}
	previous, err := mygo.Clipboard.Read()
	if err != nil {
		t.Fatal("snapshot system clipboard:", err)
	}
	defer func() {
		if err := mygo.Clipboard.Write(previous); err != nil {
			t.Error("restore system clipboard:", err)
		}
	}()
	source := clipboard.Native{}
	im := image.NewRGBA(image.Rect(0, 0, 3, 2))
	im.Set(1, 1, color.RGBA{R: 64, G: 128, B: 192, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, im); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "中文 file.txt")
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	files, err := history.NewFiles([]string{path, dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []history.Content{
		{Kind: history.Text, Data: []byte("GrabVault macOS 剪贴板测试\nsecond line")},
		{Kind: history.Image, Data: encoded.Bytes()},
		files,
	} {
		t.Run(string(content.Kind), func(t *testing.T) {
			changed := make(chan struct{}, 1)
			off := source.Watch(func() {
				select {
				case changed <- struct{}{}:
				default:
				}
			})
			defer off()
			if err := source.Write(macApp.ctx, content); err != nil {
				t.Fatal(err)
			}
			select {
			case <-changed:
			case <-time.After(5 * time.Second):
				t.Fatal("native clipboard change notification timed out")
			}
			got, err := source.Read(macApp.ctx)
			if err != nil {
				t.Fatal(err)
			}
			if got.Kind != content.Kind {
				t.Fatalf("kind = %s, want %s", got.Kind, content.Kind)
			}
			if content.Kind == history.Image {
				decoded, err := png.Decode(bytes.NewReader(got.Data))
				if err != nil || decoded.Bounds() != im.Bounds() {
					t.Fatal("PNG dimensions did not survive clipboard round trip", err)
				}
				for y := 0; y < im.Bounds().Dy(); y++ {
					for x := 0; x < im.Bounds().Dx(); x++ {
						if color.RGBAModel.Convert(decoded.At(x, y)) != im.RGBAAt(x, y) {
							t.Fatal("PNG pixels changed during clipboard round trip")
						}
					}
				}
			} else if !bytes.Equal(got.Data, content.Data) {
				t.Fatal("clipboard payload changed during round trip")
			}
		})
	}
}

func TestMacOSDesktopHistoryLifecycle(t *testing.T) {
	a := macApp
	testutil.WaitDesktop(t, func() bool { return a.win.IsVisible() && !a.historyView.Loading() })
	mygo.RunOnMain(func() {
		if !a.hasTray() {
			t.Error("macOS status item was not created")
		}
		if err := a.registerShortcuts(a.settings); err != nil {
			t.Errorf("register global shortcuts: %v", err)
		}
	})
	text := fmt.Sprintf("macOS 原生历史测试 %d", time.Now().UnixNano())
	if err := a.source.Write(a.ctx, history.Content{Kind: history.Text, Data: []byte(text)}); err != nil {
		t.Fatal(err)
	}
	testutil.WaitDesktop(t, func() bool {
		e, ok := a.historyView.SelectedEntry()
		return !a.historyView.Loading() && ok && e.Text == text
	})
	mygo.RunOnMain(func() {
		e, _ := a.historyView.SelectedEntry()
		a.historyView.Copy(e)
	})
	testutil.WaitDesktop(t, func() bool { return a.win.IsDestroyed() })
	// Recording must continue after releasing the hidden window's renderer.
	text += " 后台记录"
	if err := a.source.Write(a.ctx, history.Content{Kind: history.Text, Data: []byte(text)}); err != nil {
		t.Fatal(err)
	}
	testutil.WaitDesktop(t, func() bool {
		rows, err := a.store.List(a.ctx, history.Query{Search: text})
		return err == nil && len(rows) == 1
	})
	mygo.RunOnMain(a.show)
	testutil.WaitDesktop(t, func() bool {
		e, ok := a.historyView.SelectedEntry()
		return a.win.IsVisible() && !a.historyView.Loading() && ok && e.Text == text
	})
	mygo.RunOnMain(a.preferences.Open)
	testutil.WaitDesktop(t, func() bool { return a.preferences.Visible() })
	mygo.RunOnMain(func() {
		if !a.win.IsVisible() || a.win.IsDestroyed() {
			t.Error("opening settings hid history")
		}
		a.preferences.Window().Close()
		a.show()
	})
}
