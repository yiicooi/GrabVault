package platform

import (
	"context"
	"image"
)

// Display bounds use physical pixels. On macOS each display's rectangle is
// scaled independently; use its ID to resolve its AppKit desktop position.
// UI code must not use these bounds as MyGo DIPs; PlaceOverlay handles that.
type Display struct {
	ID       uintptr
	Name     string
	Bounds   image.Rectangle
	WorkArea image.Rectangle // Physical pixels, excluding taskbars and docked app bars.
	Primary  bool
}
type ScreenCapturer interface {
	Displays() ([]Display, error)
	CursorDisplay() (Display, error)
	Capture(context.Context, Display) (*image.RGBA, error)
}
type Desktop struct{}
