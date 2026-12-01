//go:build windows && integration

package platform

import (
	"context"
	"testing"
)

// These opt-in tests inspect dimensions only. Screen pixels stay in memory
// and are never written to disk, logged, or uploaded.
func TestDesktopCapture(t *testing.T) {
	if proc := user32.NewProc("SetProcessDpiAwarenessContext"); proc.Find() == nil {
		proc.Call(^uintptr(3))
	}
	desktop := Desktop{}
	displays, err := desktop.Displays()
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := desktop.CursorDisplay()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, display := range displays {
		if display.ID == cursor.ID {
			found = true
		}
		im, err := desktop.Capture(context.Background(), display)
		if err != nil {
			t.Fatal(err)
		}
		if im.Bounds().Dx() != display.Bounds.Dx() || im.Bounds().Dy() != display.Bounds.Dy() {
			t.Fatal("capture doesn't match display's physical pixels")
		}
		if im.RGBAAt(0, 0).A != 255 {
			t.Fatal("GDI alpha wasn't normalized")
		}
	}
	if !found {
		t.Fatal("cursor display missing from enumerated monitors")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = desktop.Capture(ctx, cursor); err == nil {
		t.Fatal("canceled capture continued")
	}
}
