package platform

import (
	"context"
	"image"
)

// Display bounds are physical desktop pixels. UI code must not treat them as
// MyGo DIPs; PlaceOverlay positions the native HWND without that conversion.
type Display struct {
	ID      uintptr
	Name    string
	Bounds  image.Rectangle
	Primary bool
}
type ScreenCapturer interface {
	Displays() ([]Display, error)
	CursorDisplay() (Display, error)
	Capture(context.Context, Display) (*image.RGBA, error)
}
type Desktop struct{}
