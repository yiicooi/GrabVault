//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	gdi32             = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi            = windows.NewLazySystemDLL("dwmapi.dll")
	enumMonitors      = user32.NewProc("EnumDisplayMonitors")
	getMonitorInfo    = user32.NewProc("GetMonitorInfoW")
	getCursorPos      = user32.NewProc("GetCursorPos")
	getDC             = user32.NewProc("GetDC")
	releaseDC         = user32.NewProc("ReleaseDC")
	setWindowPos      = user32.NewProc("SetWindowPos")
	getWindowLong     = user32.NewProc("GetWindowLongW")
	setWindowLong     = user32.NewProc("SetWindowLongW")
	createDC          = gdi32.NewProc("CreateCompatibleDC")
	deleteDC          = gdi32.NewProc("DeleteDC")
	createDIB         = gdi32.NewProc("CreateDIBSection")
	deleteObject      = gdi32.NewProc("DeleteObject")
	selectObject      = gdi32.NewProc("SelectObject")
	bitBlt            = gdi32.NewProc("BitBlt")
	registerFormat    = user32.NewProc("RegisterClipboardFormatW")
	isFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	clipboardSequence = user32.NewProc("GetClipboardSequenceNumber")
	windowVisible     = user32.NewProc("IsWindowVisible")
	foregroundWindow  = user32.NewProc("GetForegroundWindow")
	windowOwner       = user32.NewProc("GetWindow")
	dwmSetAttribute   = dwmapi.NewProc("DwmSetWindowAttribute")
	dwmComposition    = dwmapi.NewProc("DwmIsCompositionEnabled")
	dwmFlush          = dwmapi.NewProc("DwmFlush")
)

// WindowFamilyFocused includes native owned dialogs and menus, whose HWNDs
// need not appear in MyGo's window list. Unrelated foreground windows are left
// alone; this only reads ownership and never activates a window.
func WindowFamilyFocused(roots []uintptr) bool {
	window, _, _ := foregroundWindow.Call()
	for window != 0 {
		for _, root := range roots {
			if root != 0 && window == root {
				return true
			}
		}
		owner, _, _ := windowOwner.Call(window, 4) // GW_OWNER
		if owner == window {
			break
		}
		window = owner
	}
	return false
}

// DisableCaptureTransitions is called on the UI thread before Hide. It only
// changes our own windows, and leaves normal show animations enabled afterward.
func DisableCaptureTransitions(handles []uintptr) (restore func(), err error) {
	restore = func() {}
	var enabled uint32
	hr, _, _ := dwmComposition.Call(uintptr(unsafe.Pointer(&enabled)))
	if int32(hr) < 0 {
		return restore, fmt.Errorf("无法检查桌面合成状态：0x%08x", uint32(hr))
	}
	if enabled == 0 {
		return restore, nil
	}
	var changed []uintptr
	restore = func() {
		value := uint32(0)
		for _, h := range changed {
			dwmSetAttribute.Call(h, 3, uintptr(unsafe.Pointer(&value)), 4)
		}
	}
	value := uint32(1)
	for _, h := range handles {
		hr, _, _ := dwmSetAttribute.Call(h, 3, uintptr(unsafe.Pointer(&value)), 4) // DWMWA_TRANSITIONS_FORCEDISABLED
		if int32(hr) < 0 {
			restore()
			return func() {}, fmt.Errorf("无法暂时关闭窗口淡出：0x%08x", uint32(hr))
		}
		changed = append(changed, h)
	}
	return restore, nil
}

// SettleCapture runs after the menu callback has returned, on the UI thread.
// A hidden HWND is not by itself proof that its last composed frame is gone.
func SettleCapture(ctx context.Context, hidden []uintptr) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, h := range hidden {
		if visible, _, _ := windowVisible.Call(h); visible != 0 {
			return errors.New("窗口尚未隐藏，已取消截图，请重试")
		}
	}
	var enabled uint32
	hr, _, _ := dwmComposition.Call(uintptr(unsafe.Pointer(&enabled)))
	if int32(hr) < 0 {
		return fmt.Errorf("无法检查桌面合成状态：0x%08x", uint32(hr))
	}
	if enabled != 0 {
		// Drain our composition updates and wait for the following presentation;
		// do not guess the user's animation duration with a fixed sleep.
		for range 2 {
			if err := ctx.Err(); err != nil {
				return err
			}
			hr, _, _ := dwmFlush.Call()
			if int32(hr) < 0 {
				return fmt.Errorf("等待截图画面更新失败：0x%08x", uint32(hr))
			}
		}
	}
	return ctx.Err()
}

type winRect struct{ Left, Top, Right, Bottom int32 }
type monitorInfo struct {
	Size          uint32
	Monitor, Work winRect
	Flags         uint32
	Device        [32]uint16
}

// One callback for the process: Windows callback thunks cannot be freed.
var enumState struct {
	sync.Mutex
	list []Display
	err  error
}
var monitorCallback = syscall.NewCallback(func(h, dc, r, p uintptr) uintptr {
	i := monitorInfo{}
	i.Size = uint32(unsafe.Sizeof(i))
	if ok, _, err := getMonitorInfo.Call(h, uintptr(unsafe.Pointer(&i))); ok == 0 {
		enumState.err = fmt.Errorf("读取显示器：%w", err)
		return 0
	}
	enumState.list = append(enumState.list, Display{ID: h, Name: windows.UTF16ToString(i.Device[:]), Bounds: image.Rect(int(i.Monitor.Left), int(i.Monitor.Top), int(i.Monitor.Right), int(i.Monitor.Bottom)), WorkArea: image.Rect(int(i.Work.Left), int(i.Work.Top), int(i.Work.Right), int(i.Work.Bottom)), Primary: i.Flags&1 != 0})
	return 1
})

func (Desktop) Displays() ([]Display, error) {
	enumState.Lock()
	defer enumState.Unlock()
	enumState.list = nil
	enumState.err = nil
	if ok, _, err := enumMonitors.Call(0, 0, monitorCallback, 0); ok == 0 && enumState.err == nil {
		return nil, fmt.Errorf("枚举显示器：%w", err)
	}
	if enumState.err != nil {
		return nil, enumState.err
	}
	if len(enumState.list) == 0 {
		return nil, errors.New("没有可截图的显示器")
	}
	return append([]Display(nil), enumState.list...), nil
}
func (d Desktop) CursorDisplay() (Display, error) {
	list, err := d.Displays()
	if err != nil {
		return Display{}, err
	}
	var p struct{ X, Y int32 }
	if ok, _, e := getCursorPos.Call(uintptr(unsafe.Pointer(&p))); ok == 0 {
		return Display{}, e
	}
	for _, screen := range list {
		if image.Pt(int(p.X), int(p.Y)).In(screen.Bounds) {
			return screen, nil
		}
	}
	for _, screen := range list {
		if screen.Primary {
			return screen, nil
		}
	}
	return list[0], nil
}
func (Desktop) Capture(ctx context.Context, d Display) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, h := d.Bounds.Dx(), d.Bounds.Dy()
	if w <= 0 || h <= 0 || int64(w)*int64(h) > 64_000_000 {
		return nil, errors.New("显示器尺寸无效或过大")
	}
	// GDI DCs belong to their creating thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	src, _, err := getDC.Call(0)
	if src == 0 {
		return nil, fmt.Errorf("获取桌面：%w", err)
	}
	defer releaseDC.Call(0, src)
	dst, _, err := createDC.Call(src)
	if dst == 0 {
		return nil, fmt.Errorf("创建截图 DC：%w", err)
	}
	defer deleteDC.Call(dst)
	info := struct {
		Size                   uint32
		Width, Height          int32
		Planes, BitCount       uint16
		Compression, SizeImage uint32
		XPels, YPels           int32
		Used, Important        uint32
	}{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	bmp, _, err := createDIB.Call(src, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil, fmt.Errorf("创建截图位图：%w", err)
	}
	defer deleteObject.Call(bmp)
	old, _, err := selectObject.Call(dst, bmp)
	if old == 0 || old == ^uintptr(0) {
		return nil, fmt.Errorf("选择截图位图：%w", err)
	}
	defer selectObject.Call(dst, old)
	if ok, _, err := bitBlt.Call(dst, 0, 0, uintptr(w), uintptr(h), src, uintptr(d.Bounds.Min.X), uintptr(d.Bounds.Min.Y), 0x00CC0020|0x40000000); ok == 0 {
		return nil, fmt.Errorf("截取屏幕：%w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pixels := unsafe.Slice((*byte)(bits), w*h*4)
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(pixels); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = pixels[i+2], pixels[i+1], pixels[i], 255
	}
	runtime.KeepAlive(bits)
	return im, nil
}

// PlaceOverlay uses physical coordinates, bypassing MyGo's mixed-scale desktop
// layout. Remove decorations and rounded corners so the frozen image aligns
// exactly with the selected monitor, including its taskbar.
func PlaceOverlay(hwnd uintptr, d Display) error {
	const styleIndex = ^uintptr(15) // GWL_STYLE (-16)
	style, _, _ := getWindowLong.Call(hwnd, styleIndex)
	setWindowLong.Call(hwnd, styleIndex, style&^uintptr(0x00C00000|0x00040000|0x00800000))
	policy := uint32(1)
	dwmapi.NewProc("DwmSetWindowAttribute").Call(hwnd, 33, uintptr(unsafe.Pointer(&policy)), 4)
	if ok, _, err := setWindowPos.Call(hwnd, ^uintptr(0), uintptr(d.Bounds.Min.X), uintptr(d.Bounds.Min.Y), uintptr(d.Bounds.Dx()), uintptr(d.Bounds.Dy()), 0x0020|0x0040); ok == 0 {
		return err
	}
	return nil
}

var concealedFormats = sync.OnceValue(func() []uintptr {
	var out []uintptr
	for _, name := range []string{"ExcludeClipboardContentFromMonitorProcessing", "Clipboard Viewer Ignore", "org.nspasteboard.ConcealedType"} {
		p, _ := windows.UTF16PtrFromString(name)
		id, _, _ := registerFormat.Call(uintptr(unsafe.Pointer(p)))
		if id != 0 {
			out = append(out, id)
		}
	}
	return out
})

func ClipboardConcealed() bool {
	for _, id := range concealedFormats() {
		ok, _, _ := isFormatAvailable.Call(id)
		if ok != 0 {
			return true
		}
	}
	return false
}
func ClipboardSequence() uint64 { n, _, _ := clipboardSequence.Call(); return uint64(n) }
