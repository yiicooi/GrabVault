package platform

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"

	"grabvault/internal/macnative"
)

var ErrScreenPermission = errors.New("请在“系统设置 → 隐私与安全性 → 屏幕与系统音频录制”中允许 GrabVault 录制屏幕，然后重新打开应用")

func displayFromMac(d mygo.Display) Display {
	scale := d.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	rect := func(r mygo.Rectangle) image.Rectangle {
		return image.Rect(int(math.Round(float64(r.X)*scale)), int(math.Round(float64(r.Y)*scale)), int(math.Round(float64(r.X+r.Width)*scale)), int(math.Round(float64(r.Y+r.Height)*scale)))
	}
	return Display{ID: uintptr(d.ID), Name: d.Label, Bounds: rect(d.Bounds), WorkArea: rect(d.WorkArea), Primary: d.Primary}
}

func (Desktop) Displays() ([]Display, error) {
	var out []Display
	for _, d := range mygo.Screen.Displays() {
		out = append(out, displayFromMac(d))
	}
	if len(out) == 0 {
		return nil, errors.New("没有可截图的显示器")
	}
	return out, nil
}

func (Desktop) CursorDisplay() (Display, error) {
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	if d.Bounds.Width <= 0 {
		return Display{}, errors.New("没有可截图的显示器")
	}
	return displayFromMac(d), nil
}

type cgRect struct{ X, Y, Width, Height float64 }

type captureAPI struct {
	preflight                    func() bool
	request                      func() bool
	width, height                func(uintptr) uintptr
	colorSpace                   func() uintptr
	releaseColor, releaseContext func(uintptr)
	bitmap                       func(unsafe.Pointer, uintptr, uintptr, uintptr, uintptr, uintptr, uint32) uintptr
	draw                         func(uintptr, cgRect, uintptr)
}

var loadCapture = sync.OnceValues(func() (*captureAPI, error) {
	if _, err := macnative.Load("ScreenCaptureKit"); err != nil {
		return nil, err
	}
	if macnative.Class("SCScreenshotManager") == 0 {
		return nil, errors.New("macOS 截图需要 macOS 14 或更新版本")
	}
	lib, err := macnative.Load("CoreGraphics")
	if err != nil {
		return nil, err
	}
	a := &captureAPI{}
	purego.RegisterLibFunc(&a.preflight, lib, "CGPreflightScreenCaptureAccess")
	purego.RegisterLibFunc(&a.request, lib, "CGRequestScreenCaptureAccess")
	purego.RegisterLibFunc(&a.width, lib, "CGImageGetWidth")
	purego.RegisterLibFunc(&a.height, lib, "CGImageGetHeight")
	purego.RegisterLibFunc(&a.colorSpace, lib, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&a.releaseColor, lib, "CGColorSpaceRelease")
	purego.RegisterLibFunc(&a.releaseContext, lib, "CGContextRelease")
	purego.RegisterLibFunc(&a.bitmap, lib, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&a.draw, lib, "CGContextDrawImage")
	return a, nil
})

func (a *captureAPI) image(shot uintptr) (*image.RGBA, error) {
	w, h := int(a.width(shot)), int(a.height(shot))
	if w <= 0 || h <= 0 || int64(w)*int64(h) > 64_000_000 {
		return nil, errors.New("显示器尺寸无效或过大")
	}
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	space := a.colorSpace()
	defer a.releaseColor(space)
	// Premultiplied RGBA, big-endian byte order matches image.RGBA.
	bitmap := a.bitmap(unsafe.Pointer(&im.Pix[0]), uintptr(w), uintptr(h), 8, uintptr(im.Stride), space, 1|4<<12)
	if bitmap == 0 {
		return nil, errors.New("无法创建截图位图")
	}
	a.draw(bitmap, cgRect{Width: float64(w), Height: float64(h)}, shot)
	a.releaseContext(bitmap)
	runtime.KeepAlive(im)
	return im, nil
}

func (Desktop) Capture(ctx context.Context, d Display) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if d.Bounds.Empty() || int64(d.Bounds.Dx())*int64(d.Bounds.Dy()) > 64_000_000 {
		return nil, errors.New("显示器尺寸无效或过大")
	}
	a, err := loadCapture()
	if err != nil {
		return nil, err
	}
	if !a.preflight() && !a.request() {
		return nil, ErrScreenPermission
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	type result struct {
		im  *image.RGBA
		err error
	}
	done := make(chan result, 1)
	contentBlock := objc.NewBlock(func(_ objc.Block, content, failure objc.ID) {
		defer macnative.Pool()()
		if failure != 0 || content == 0 {
			done <- result{err: macnative.Error(failure)}
			return
		}
		if ctx.Err() != nil {
			done <- result{err: ctx.Err()}
			return
		}
		displays := macnative.Send(content, "displays")
		var display objc.ID
		for i, count := uintptr(0), uintptr(macnative.Send(displays, "count")); i < count; i++ {
			item := macnative.Send(displays, "objectAtIndex:", i)
			if uintptr(macnative.Send(item, "displayID")) == d.ID {
				display = item
				break
			}
		}
		if display == 0 {
			done <- result{err: errors.New("显示器配置已变化，请重新截图")}
			return
		}
		filter := macnative.Send(macnative.Send(macnative.Class("SCContentFilter"), "alloc"), "initWithDisplay:excludingWindows:", display, macnative.Array())
		defer macnative.Send(filter, "release")
		cfg := macnative.Send(macnative.Class("SCStreamConfiguration"), "new")
		defer macnative.Send(cfg, "release")
		macnative.Send(cfg, "setWidth:", uintptr(d.Bounds.Dx()))
		macnative.Send(cfg, "setHeight:", uintptr(d.Bounds.Dy()))
		macnative.Send(cfg, "setShowsCursor:", false)
		// Create this block inside the content callback: even if the caller
		// cancels, its lifetime lasts until the capture API has copied it.
		imageBlock := objc.NewBlock(func(_ objc.Block, shot uintptr, failure objc.ID) {
			defer macnative.Pool()()
			if ctx.Err() != nil {
				done <- result{err: ctx.Err()}
				return
			}
			if failure != 0 || shot == 0 {
				done <- result{err: macnative.Error(failure)}
				return
			}
			im, err := a.image(shot)
			done <- result{im, err}
		})
		defer imageBlock.Release()
		macnative.Send(macnative.Class("SCScreenshotManager"), "captureImageWithFilter:configuration:completionHandler:", filter, cfg, imageBlock)
	})
	defer contentBlock.Release()
	func() {
		defer macnative.Pool()()
		macnative.Send(macnative.Class("SCShareableContent"), "getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:", false, true, contentBlock)
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-done:
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return r.im, r.err
	}
}

// Resolve the original AppKit point coordinates by display ID. Multiplying a
// mixed-scale desktop's global coordinates cannot locate an NSWindow correctly.
func PlaceOverlay(handle uintptr, d Display) error {
	for _, screen := range mygo.Screen.Displays() {
		if uintptr(screen.ID) != d.ID {
			continue
		}
		for _, win := range mygo.Windows() {
			if win.NativeHandle() != handle {
				continue
			}
			// MyGo's Frameless option retains a titled full-size content window.
			// Remove the native title style so AppKit does not constrain the
			// overlay below the menu bar or round the screenshot's corners.
			macnative.Send(objc.ID(handle), "setStyleMask:", uintptr(0))
			macnative.Send(objc.ID(handle), "setHasShadow:", false)
			macnative.Send(objc.ID(handle), "setLevel:", 1000)
			macnative.Send(objc.ID(handle), "setCollectionBehavior:", uintptr(1|64|256))
			macnative.Send(objc.ID(handle), "setAnimationBehavior:", 2)
			win.SetBounds(screen.Bounds)
			return nil
		}
	}
	return fmt.Errorf("无法定位截图窗口：显示器或窗口已关闭")
}

func DisableCaptureTransitions(handles []uintptr) (func(), error) {
	for _, h := range handles {
		macnative.Send(objc.ID(h), "setAnimationBehavior:", 2)
	}
	return func() {
		for _, h := range handles {
			macnative.Send(objc.ID(h), "setAnimationBehavior:", 0)
		}
	}, nil
}

func SettleCapture(ctx context.Context, handles []uintptr) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, h := range handles {
		if macnative.Send(objc.ID(h), "isVisible") != 0 {
			return errors.New("窗口尚未隐藏，已取消截图，请重试")
		}
	}
	// Submit pending window changes before ScreenCaptureKit requests a new frame.
	macnative.Send(macnative.Class("CATransaction"), "flush")
	return ctx.Err()
}

func ClipboardConcealed() bool {
	pasteboard := macnative.Send(macnative.Class("NSPasteboard"), "generalPasteboard")
	return macnative.Send(pasteboard, "availableTypeFromArray:", macnative.Array(macnative.String("org.nspasteboard.ConcealedType"))) != 0
}
func ClipboardSequence() uint64 {
	return uint64(macnative.Send(macnative.Send(macnative.Class("NSPasteboard"), "generalPasteboard"), "changeCount"))
}
func WindowFamilyFocused([]uintptr) bool { return false }
