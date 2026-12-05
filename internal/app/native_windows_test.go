//go:build windows && integration

package app

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"grabvault/internal/capture"
	"grabvault/internal/history"
)

func TestWindowsHistoryPipeline(t *testing.T) {
	a := testApp
	var menu uintptr
	mygo.RunOnMain(func() {
		menu, _, _ = windows.NewLazySystemDLL("user32.dll").NewProc("GetMenu").Call(a.win.NativeHandle())
	})
	if menu != 0 {
		t.Fatal("the unused application menu is still visible")
	}
	content := history.Content{Kind: history.Text, Data: []byte("Windows 本地剪贴板集成测试 😀")}
	if err := a.source.Write(a.ctx, content); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var entries []history.Entry
	for time.Now().Before(deadline) {
		entries, _ = a.store.List(a.ctx, history.Query{})
		if len(entries) == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(entries) != 1 {
		t.Fatal("clipboard watch didn't persist the record")
	}
	entry := entries[0]
	mygo.RunOnMain(func() { a.show(); a.historyView.Copy(entry) })
	waitWindows(t, func() bool { return !a.win.IsVisible() })
	got, err := a.source.Read(a.ctx)
	if err != nil || string(got.Data) != string(content.Data) {
		t.Fatalf("history copy: %v", err)
	}
	entries, err = a.store.List(a.ctx, history.Query{})
	if err != nil || len(entries) != 1 {
		t.Fatal("restoring history produced a duplicate")
	}
	mygo.RunOnMain(func() { a.show(); a.win.Close() })
	waitWindows(t, func() bool { return !a.win.IsVisible() && !a.win.IsDestroyed() })
	if a.ctx.Err() != nil {
		t.Fatal("closing the history window stopped recording")
	}
}

func TestWindowsIdleStillRecordsAndRestoresHistory(t *testing.T) {
	a := testApp
	var other *mygo.Window
	mygo.RunOnMain(func() {
		a.show()
		other = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault · 失焦后后台记录测试", Width: 300, Height: 200, Hidden: true})
	})
	defer mygo.RunOnMain(func() { other.Destroy() })
	waitWindows(t, a.win.IsFocused)
	mygo.RunOnMain(func() { other.Show(); other.Focus() })
	waitWindows(t, func() bool { return !a.win.IsVisible() })
	waitWindows(t, func() bool { return a.win.IsDestroyed() })
	text := fmt.Sprintf("托盘休眠后仍记录 %d", time.Now().UnixNano())
	if err := a.source.Write(a.ctx, history.Content{Kind: history.Text, Data: []byte(text)}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		entries, err := a.store.List(a.ctx, history.Query{Search: text})
		if err == nil && len(entries) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("clipboard monitor stopped while the renderer was released", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	mygo.RunOnMain(func() {
		if !a.win.IsDestroyed() {
			t.Error("background copy recreated hidden rendering resources")
		}
		a.show()
	})
	waitWindows(t, func() bool {
		e, ok := a.historyView.SelectedEntry()
		return ok && e.Text == text && a.win.IsVisible() && !a.win.IsDestroyed()
	})
}

func TestWindowsBlurHidesToTrayAndReopenClearsFilters(t *testing.T) {
	a := testApp
	var other *mygo.Window
	mygo.RunOnMain(func() {
		other = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault · 切换窗口测试", Width: 300, Height: 200, Hidden: true})
	})
	defer mygo.RunOnMain(func() {
		other.Destroy()
		a.historyView.Filter(history.Query{})
		a.show()
	})
	for _, reopen := range []string{"tray", "released"} {
		t.Run(reopen, func(t *testing.T) {
			mygo.RunOnMain(func() {
				other.Hide()
				a.show()
				a.historyView.Filter(history.Query{Category: history.Links, Favorite: true})
				a.historyView.Reload()
			})
			waitWindows(t, a.win.IsFocused)
			mygo.RunOnMain(func() { other.Show(); other.Focus() })
			waitWindows(t, func() bool { return !a.win.IsVisible() })
			mygo.RunOnMain(func() {
				if a.win.IsMinimized() {
					t.Error("blur minimized history instead of hiding it to the tray")
				}
				if reopen == "tray" {
					a.show()
				}
			})
			if reopen == "released" {
				waitWindows(t, func() bool { return a.win.IsDestroyed() })
				mygo.RunOnMain(a.show)
			}
			waitWindows(t, func() bool {
				q := a.historyView.Query()
				return a.win.IsVisible() && !a.win.IsMinimized() && a.win.IsFocused() && !a.historyView.Loading() && q.Category == "" && !q.Favorite && !q.Noted && !q.Pinned
			})
		})
	}
}

func TestWindowsHistoryRemainsAccessibleBeforeTrayStartup(t *testing.T) {
	a := testApp
	var tray *mygo.Tray
	var other *mygo.Window
	mygo.RunOnMain(func() {
		a.show()
		tray, a.tray = a.tray, nil
		other = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault · 安装后启动焦点测试", Width: 300, Height: 200, Hidden: true})
	})
	defer mygo.RunOnMain(func() {
		a.tray = tray
		// Restore the application's foreground window before destroying the
		// temporary foreground owner; otherwise Windows may activate another
		// process and deny the next test's foreground request.
		a.show()
		other.Destroy()
	})
	waitWindows(t, a.win.IsFocused)
	mygo.RunOnMain(func() { other.Show(); other.Focus() })
	waitWindows(t, other.IsFocused)
	time.Sleep(idleReleaseDelay + 200*time.Millisecond)
	mygo.RunOnMain(func() {
		if !a.win.IsVisible() || a.win.IsDestroyed() {
			t.Error("history disappeared before a tray was available")
		}
		// Even an explicit hide during startup must not release the only
		// window and quit the process while database initialization is pending.
		a.win.Hide()
	})
	time.Sleep(idleReleaseDelay + 200*time.Millisecond)
	mygo.RunOnMain(func() {
		if a.win.IsDestroyed() {
			t.Error("idle release destroyed history without a tray")
		}
	})
}

func TestWindowsSettingsFocusAndIndependentHistoryRelease(t *testing.T) {
	a := testApp
	var other *mygo.Window
	mygo.RunOnMain(func() {
		other = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault · 设置期间切换窗口测试", Width: 300, Height: 200, Hidden: true})
		a.show()
	})
	defer mygo.RunOnMain(func() {
		a.show()
		if win := a.preferences.Window(); win != nil && !win.IsDestroyed() {
			win.Close()
		}
		other.Destroy()
	})
	waitWindows(t, a.win.IsFocused)
	mygo.RunOnMain(a.preferences.Open)
	waitWindows(t, func() bool {
		return a.preferences.Visible() && a.preferences.Window().IsFocused()
	})
	// Opening settings must neither hide history nor let the idle timer
	// destroy its renderer while the user edits preferences.
	time.Sleep(idleReleaseDelay + 200*time.Millisecond)
	mygo.RunOnMain(func() {
		if !a.win.IsVisible() || a.win.IsDestroyed() {
			t.Error("opening settings hid or released the history window")
		}
	})
	// Leaving settings for an unrelated foreground window must re-check
	// history even though history itself was already unfocused.
	mygo.RunOnMain(func() { other.Show(); other.Focus() })
	waitWindows(t, other.IsFocused)
	waitWindows(t, func() bool { return !a.win.IsVisible() })
	waitWindows(t, func() bool { return a.win.IsDestroyed() })
	mygo.RunOnMain(func() {
		if !a.preferences.Visible() || a.preferences.Window().IsDestroyed() {
			t.Error("history release destroyed the visible settings window or draft")
		}
		a.show()
	})
	waitWindows(t, a.win.IsFocused)
	mygo.RunOnMain(a.preferences.Open)
	waitWindows(t, func() bool { return a.preferences.Window().IsFocused() })
	mygo.RunOnMain(func() {
		if !a.win.IsVisible() {
			t.Error("switching back to settings hid history")
		}
		a.win.Focus()
	})
	waitWindows(t, a.win.IsFocused)
	mygo.RunOnMain(other.Focus)
	waitWindows(t, func() bool { return !a.win.IsVisible() })
}

func TestWindowsAutoHideCanBeDisabledWithoutDisablingExplicitHide(t *testing.T) {
	a := testApp
	var other *mygo.Window
	var previous history.Settings
	mygo.RunOnMain(func() {
		previous = a.settings
		a.settings.HideOnBlur = false
		other = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault · 自动隐藏开关测试", Width: 300, Height: 200, Hidden: true})
		a.show()
	})
	defer mygo.RunOnMain(func() {
		a.settings = previous
		a.show()
		other.Destroy()
	})
	waitWindows(t, a.win.IsFocused)
	mygo.RunOnMain(func() { other.Show(); other.Focus() })
	waitWindows(t, other.IsFocused)
	time.Sleep(idleReleaseDelay + 200*time.Millisecond)
	mygo.RunOnMain(func() {
		if !a.win.IsVisible() || a.win.IsDestroyed() {
			t.Error("disabled auto-hide still hid or released history")
		}
		a.win.Close()
	})
	waitWindows(t, func() bool { return a.win.IsDestroyed() })
}

func TestWindowsQueuedBlurDoesNotHideRefocusedHistoryOrOwnedWindow(t *testing.T) {
	a := testApp
	var other, owned *mygo.Window
	mygo.RunOnMain(func() {
		a.show()
		other = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault · 过期失焦测试", Width: 300, Height: 200, Hidden: true})
		owned = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault · 子窗口焦点测试", Width: 300, Height: 200, Hidden: true, Parent: a.win})
	})
	defer mygo.RunOnMain(func() { a.show(); owned.Destroy(); other.Destroy() })
	waitWindows(t, a.win.IsFocused)
	mygo.RunOnMain(func() {
		other.Show()
		other.Focus()
		a.win.Focus()
	})
	waitWindows(t, a.win.IsFocused)
	// Queue behind blur callbacks so the assertion observes their result.
	done := make(chan struct{})
	a.win.Update(func() {
		if !a.win.IsVisible() {
			t.Error("an old blur hid the refocused history window")
		}
		owned.Show()
		owned.Focus()
		close(done)
	})
	<-done
	waitWindows(t, owned.IsFocused)
	mygo.RunOnMain(func() {
		if !a.historyOwnsFocus() || !a.win.IsVisible() {
			t.Error("owned window was treated as an unrelated app")
		}
	})
}

func TestWindowsIdleReleaseWaitsForEditorRestore(t *testing.T) {
	a := testApp
	var e *capture.Editor
	var main *mygo.Window
	mygo.RunOnMain(func() {
		a.show()
		main = a.win
		im := image.NewRGBA(image.Rect(0, 0, 240, 160))
		a.capturer.OpenEditor(im, im.Bounds(), []*mygo.Window{main})
		e = a.capturer.CurrentEditor()
		main.Hide()
	})
	time.Sleep(idleReleaseDelay + 200*time.Millisecond)
	mygo.RunOnMain(func() {
		if main.IsDestroyed() || e.Closed() {
			t.Error("idle release destroyed a window needed for capture restoration")
		}
		e.Window().Close()
	})
	waitWindows(t, func() bool { return a.capturer.CurrentEditor() == nil && main.IsVisible() })
	mygo.RunOnMain(func() {
		if !e.Closed() {
			t.Error("closed editor still retains screenshot buffers")
		}
	})
}

func TestWindowsCaptureCopyRefreshesRestoredHistory(t *testing.T) {
	a := testApp
	// Use a silent clipboard so only the editor's explicit history write can
	// refresh the list; clipboard notifications must not be required.
	source := a.source.(*memoryClipboard)
	restoreWatch := source.Silence()
	defer restoreWatch()
	var e *capture.Editor
	mygo.RunOnMain(func() { a.historyView.Filter(history.Query{}); a.show() })
	waitWindows(t, func() bool { return !a.historyView.Loading() })
	mygo.RunOnMain(func() {
		a.win.Hide()
		im := image.NewRGBA(image.Rect(0, 0, 160, 90))
		for i := 0; i < len(im.Pix); i += 4 {
			im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = 63, 124, 219, 255
		}
		a.capturer.OpenEditor(im, im.Bounds(), []*mygo.Window{a.win})
		e = a.capturer.CurrentEditor()
	})
	defer mygo.RunOnMain(func() {
		if !e.Closed() {
			e.Window().Close()
		}
	})
	waitWindows(t, e.Window().IsVisible)
	mygo.RunOnMain(func() { e.Export(false) })
	waitWindows(t, func() bool { return !e.Busy() })
	content, err := source.Read(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := a.store.List(a.ctx, history.Query{Kind: history.Image})
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	for _, row := range rows {
		if row.Hash == content.Hash() {
			id = row.ID
		}
	}
	if id == 0 {
		t.Fatal("copied screenshot wasn't stored without a clipboard notification")
	}
	defer a.store.Delete(a.ctx, id)
	mygo.RunOnMain(func() {
		if !e.Closed() {
			e.Window().Close()
		}
	})
	waitWindows(t, func() bool { return e.Closed() && a.win.IsVisible() && !a.historyView.Loading() })
	mygo.RunOnMain(func() {
		entry, ok := a.historyView.SelectedEntry()
		if !ok || entry.ID != id {
			t.Error("copied screenshot wasn't selected after history was restored")
		}
	})
}

func TestWindowsLongSelectionCancelReleasesHiddenHistory(t *testing.T) {
	a := testApp
	defer mygo.RunOnMain(func() {
		if a.capturer.Active() {
			a.capturer.Cancel()
		}
		a.show()
	})
	mygo.RunOnMain(func() {
		a.show()
		a.win.Hide()
		a.capturer.Start(true, nil)
	})
	waitWindows(t, func() bool {
		return a.capturer.CurrentEditor() != nil && a.capturer.CurrentEditor().Window().IsVisible()
	})

	mygo.RunOnMain(func() {
		a.show()
		if a.win.IsVisible() {
			t.Error("history reopened during active capture")
		}
	})
	time.Sleep(idleReleaseDelay + 200*time.Millisecond)
	mygo.RunOnMain(func() {
		if a.win.IsDestroyed() {
			t.Error("history resources were released during active capture")
		}
		a.capturer.Cancel()
	})
	waitWindows(t, func() bool { return a.win.IsDestroyed() && !a.capturer.Active() && !a.capturer.Capturing() })
}

func TestWindowsLatestCopiedEntrySelectedVisibleAndInTray(t *testing.T) {
	a := testApp
	for i, hidden := range []bool{false, true} {
		mygo.RunOnMain(func() { a.show() })
		waitWindows(t, func() bool { return !a.historyView.Loading() })
		mygo.RunOnMain(func() {
			a.historyView.Filter(history.Query{Search: "不会匹配新复制", Category: history.Pictures, Favorite: true})
			if hidden {
				a.win.Hide()
			}
		})
		if hidden {
			waitWindows(t, func() bool { return a.win.IsDestroyed() })
		}
		text := fmt.Sprintf("自动选中最新复制 %d %d", i, time.Now().UnixNano())
		if err := a.source.Write(a.ctx, history.Content{Kind: history.Text, Data: []byte(text)}); err != nil {
			t.Fatal(err)
		}
		waitWindows(t, func() bool {
			return a.historyView.Query().Search == "" && a.historyView.Query().Category == "" && !a.historyView.Query().Favorite
		})
		if hidden {
			mygo.RunOnMain(func() {
				if !a.win.IsDestroyed() {
					t.Error("background copy recreated the tray window")
				}
				a.show()
			})
		}
		waitWindows(t, func() bool {
			entry, ok := a.historyView.SelectedEntry()
			return !a.historyView.Loading() && ok && entry.Text == text
		})
		// Recopy an older entry: the existing row must be selected, without duplicates.
		other := text + " 第二条"
		if err := a.source.Write(a.ctx, history.Content{Kind: history.Text, Data: []byte(other)}); err != nil {
			t.Fatal(err)
		}
		waitWindows(t, func() bool {
			entry, ok := a.historyView.SelectedEntry()
			return !a.historyView.Loading() && ok && entry.Text == other
		})
		if err := a.source.Write(a.ctx, history.Content{Kind: history.Text, Data: []byte(text)}); err != nil {
			t.Fatal(err)
		}
		waitWindows(t, func() bool {
			entry, ok := a.historyView.SelectedEntry()
			return !a.historyView.Loading() && ok && entry.Text == text
		})
		rows, err := a.store.List(a.ctx, history.Query{Search: text})
		if err != nil || len(rows) != 2 {
			t.Fatal("recopy created duplicate history rows", len(rows), err)
		}
	}
}
