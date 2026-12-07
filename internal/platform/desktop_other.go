//go:build !windows && !darwin

package platform

import (
	"context"
	"errors"
	"image"
)

var errWindows = errors.New("截图采集仅支持 Windows；请使用 Windows 构建运行")

func (Desktop) Displays() ([]Display, error)                          { return nil, errWindows }
func (Desktop) CursorDisplay() (Display, error)                       { return Display{}, errWindows }
func (Desktop) Capture(context.Context, Display) (*image.RGBA, error) { return nil, errWindows }
func PlaceOverlay(uintptr, Display) error                             { return errWindows }
func ClipboardConcealed() bool                                        { return false }
func ClipboardSequence() uint64                                       { return 0 }
func DisableCaptureTransitions([]uintptr) (func(), error)             { return func() {}, nil }
func SettleCapture(ctx context.Context, _ []uintptr) error            { return ctx.Err() }

// MyGo focus and parent relationships cover the non-Windows UI. Windows also
// needs to recognize native owned windows that are not registered with MyGo.
func WindowFamilyFocused([]uintptr) bool { return false }
