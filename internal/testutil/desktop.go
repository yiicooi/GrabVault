//go:build (windows || darwin) && integration

package testutil

import (
	"context"
	"fmt"
	"image"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"grabvault/internal/history"
	"grabvault/internal/platform"
)

type Desktop struct {
	Context   context.Context
	Cancel    context.CancelFunc
	Directory string
	Store     *history.Store
	Clipboard *MemoryClipboard
	AfterStop func()
	wg        sync.WaitGroup
}

func (d *Desktop) Task(fn func()) {
	if d.Context.Err() != nil {
		return
	}
	d.wg.Add(1)
	go func() { defer d.wg.Done(); fn() }()
}
func (d *Desktop) Update(fn func()) {
	mygo.RunOnMain(func() {
		if d.Context.Err() == nil {
			fn()
		}
	})
}

// RunDesktop starts a temporary native app. Each feature's suite gets its own
// database, event loop and clipboard, while desktop coordination stays testable.
func RunDesktop(m *testing.M, ready func(*Desktop)) {
	dir, err := os.MkdirTemp("", "GrabVault-check-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, cancel := context.WithCancel(context.Background())
	d := &Desktop{Context: ctx, Cancel: cancel, Directory: dir, Clipboard: &MemoryClipboard{}}
	mygo.App.SetName("GrabVault Integration Check")
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.SetMenu(nil)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { cancel() })
	result := 1
	mygo.App.WhenReady(func() {
		d.Store, err = history.Open(ctx, dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			mygo.App.Quit()
			return
		}
		ready(d)
		go func() { result = m.Run(); mygo.App.Quit() }()
	})
	if err = mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		result = 1
	}
	cancel()
	d.wg.Wait()
	if d.AfterStop != nil {
		d.AfterStop()
	}
	if d.Store != nil {
		_ = d.Store.Close()
	}
	_ = os.RemoveAll(dir)
	os.Exit(result)
}
func WaitDesktop(t *testing.T, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var ok bool
		mygo.RunOnMain(func() { ok = fn() })
		if ok {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("native window operation timed out")
}

// WaitWindows is retained for the existing Windows integration suites.
func WaitWindows(t *testing.T, fn func() bool) { t.Helper(); WaitDesktop(t, fn) }

type SyntheticScreens struct{ platform.Desktop }

func (SyntheticScreens) Capture(ctx context.Context, d platform.Display) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	im := image.NewRGBA(image.Rect(0, 0, d.Bounds.Dx(), d.Bounds.Dy()))
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = 100, 150, 220, 255
	}
	return im, nil
}
