package uikit

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/branding"
	"grabvault/internal/l10n"
)

// Generate once from the same geometry as resources/icon.png and the tray.
// Runtime window icons also work when running with go run, without PE resources.
var applicationIconPNG = branding.Icon(256)
var applicationIconBitmap = func() *ui.Bitmap {
	bitmap, err := ui.DecodeBitmapScaled(applicationIconPNG, 64)
	if err != nil {
		panic(err)
	}
	return bitmap
}()

func BrandIcon(size float32) ui.Element {
	return ui.Image(applicationIconBitmap).Fit(ui.Contain).Label(l10n.T("GrabVault 图标")).Style(s.Width(size), s.Height(size)).Style(s.NoShrink(true))
}

func SetWindowIcon(window *mygo.Window) {
	if err := window.SetIcon(applicationIconPNG); err != nil {
		log.Printf("branding: setting window icon: %v", err)
	}
}
