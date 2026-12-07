package platform

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"

	"grabvault/internal/macnative"
)

func TestMacDisplayPhysicalPixels(t *testing.T) {
	for _, scale := range []float64{1, 1.5, 2} {
		d := displayFromMac(mygo.Display{ID: 42, Bounds: mygo.Rectangle{X: -1000, Y: -100, Width: 1000, Height: 800}, WorkArea: mygo.Rectangle{X: -1000, Y: -70, Width: 1000, Height: 740}, ScaleFactor: scale})
		if d.Bounds.Dx() != int(1000*scale) || d.Bounds.Dy() != int(800*scale) || d.WorkArea.Min.Y-d.Bounds.Min.Y != int(30*scale) || d.ID != 42 {
			t.Fatalf("invalid scaled display: %+v", d)
		}
	}
}

// Verify channel order and top-to-bottom image coordinates without capturing
// the user's desktop or requiring screen recording access.
func TestMacCaptureImagePixels(t *testing.T) {
	a, err := loadCapture()
	if err != nil {
		t.Fatal(err)
	}
	defer macnative.Pool()()
	im := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i, c := range []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 0, 255}} {
		im.SetRGBA(i%2, i/2, c)
	}
	var input bytes.Buffer
	if err := png.Encode(&input, im); err != nil {
		t.Fatal(err)
	}
	data := macnative.Send(macnative.Class("NSData"), "dataWithBytes:length:", unsafe.Pointer(&input.Bytes()[0]), uintptr(input.Len()))
	lib, err := macnative.Load("ImageIO")
	if err != nil {
		t.Fatal(err)
	}
	var source func(uintptr, uintptr) uintptr
	var create func(uintptr, uintptr, uintptr) uintptr
	var release func(uintptr)
	purego.RegisterLibFunc(&source, lib, "CGImageSourceCreateWithData")
	purego.RegisterLibFunc(&create, lib, "CGImageSourceCreateImageAtIndex")
	cf, err := macnative.Load("CoreFoundation")
	if err != nil {
		t.Fatal(err)
	}
	purego.RegisterLibFunc(&release, cf, "CFRelease")
	src := source(uintptr(data), 0)
	if src == 0 {
		t.Fatal("cannot decode fixture")
	}
	defer release(src)
	shot := create(src, 0, 0)
	if shot == 0 {
		t.Fatal("cannot create fixture CGImage")
	}
	defer release(shot)
	got, err := a.image(shot)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != im.Bounds() || !bytes.Equal(got.Pix, im.Pix) {
		t.Fatalf("capture changed pixel orientation or color channels: %v", got.Pix)
	}
}
