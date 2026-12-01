package branding

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// Icon renders the same scissors-and-copy mark for packaging and the tray.
// Its geometry uses a 32-unit canvas, supersampled for small Windows icons.
func Icon(size int) []byte {
	size = max(1, size)
	resolution := max(256, size)
	canvas := image.NewRGBA(image.Rect(0, 0, resolution, resolution))
	background := image.NewRGBA(canvas.Bounds())
	for y := 0; y < resolution; y++ {
		for x := 0; x < resolution; x++ {
			t := float64(x+y) / float64(2*(resolution-1))
			background.SetRGBA(x, y, color.RGBA{R: uint8(244 - 45*t), G: uint8(62 - 38*t), B: uint8(79 - 30*t), A: 255})
		}
	}
	scale := float32(resolution) / 32
	mask := func(path func(*vector.Rasterizer)) *image.Alpha {
		raster := vector.NewRasterizer(resolution, resolution)
		path(raster)
		alpha := image.NewAlpha(canvas.Bounds())
		raster.Draw(alpha, alpha.Bounds(), image.White, image.Point{})
		return alpha
	}
	paint := func(alpha *image.Alpha, source image.Image) {
		draw.DrawMask(canvas, canvas.Bounds(), source, image.Point{}, alpha, image.Point{}, draw.Over)
	}
	rounded := func(x, y, w, h, radius float32) *image.Alpha {
		return mask(func(r *vector.Rasterizer) {
			x, y, w, h, radius = x*scale, y*scale, w*scale, h*scale, radius*scale
			const k = float32(0.55228475)
			r.MoveTo(x+radius, y)
			r.LineTo(x+w-radius, y)
			r.CubeTo(x+w-radius+k*radius, y, x+w, y+radius-k*radius, x+w, y+radius)
			r.LineTo(x+w, y+h-radius)
			r.CubeTo(x+w, y+h-radius+k*radius, x+w-radius+k*radius, y+h, x+w-radius, y+h)
			r.LineTo(x+radius, y+h)
			r.CubeTo(x+radius-k*radius, y+h, x, y+h-radius+k*radius, x, y+h-radius)
			r.LineTo(x, y+radius)
			r.CubeTo(x, y+radius-k*radius, x+radius-k*radius, y, x+radius, y)
			r.ClosePath()
		})
	}
	disc := func(x, y, radius float32) *image.Alpha {
		return rounded(x-radius, y-radius, radius*2, radius*2, radius)
	}
	subtract := func(outer, inner *image.Alpha) *image.Alpha {
		for i := range outer.Pix {
			outer.Pix[i] = uint8(max(0, int(outer.Pix[i])-int(inner.Pix[i])))
		}
		return outer
	}
	line := func(x1, y1, x2, y2, width float32, source image.Image) {
		dx, dy := float64(x2-x1), float64(y2-y1)
		length := math.Hypot(dx, dy)
		nx, ny := float32(-dy/length)*width/2, float32(dx/length)*width/2
		paint(mask(func(r *vector.Rasterizer) {
			r.MoveTo((x1+nx)*scale, (y1+ny)*scale)
			r.LineTo((x2+nx)*scale, (y2+ny)*scale)
			r.LineTo((x2-nx)*scale, (y2-ny)*scale)
			r.LineTo((x1-nx)*scale, (y1-ny)*scale)
			r.ClosePath()
		}), source)
		paint(disc(x1, y1, width/2), source)
		paint(disc(x2, y2, width/2), source)
	}
	white := image.NewUniform(color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	paint(rounded(1, 1, 30, 30, 7), background)
	// Two offset sheets form the copy symbol behind the scissors.
	paint(subtract(rounded(15, 5.5, 11.2, 13.1, 2), rounded(16.7, 7.2, 7.8, 9.7, 0.5)), white)
	paint(subtract(rounded(11.1, 9, 11.2, 13.1, 2), rounded(12.8, 10.7, 7.8, 9.7, 0.5)), white)
	// A red separation around the foreground scissors keeps both symbols clear
	// where the blades cross the paper outlines.
	for _, width := range []float32{4.1, 1.9} {
		var source image.Image = background
		if width < 4 {
			source = white
		}
		line(9.35, 17.38, 23.4, 14.5, width, source)
		line(13.24, 22.05, 16.3, 7.6, width, source)
		if width > 4 {
			paint(disc(6.8, 17.9, 3.6), background)
			paint(disc(12.7, 24.6, 3.6), background)
		} else {
			paint(subtract(disc(6.8, 17.9, 2.6), disc(6.8, 17.9, 1.1)), white)
			paint(subtract(disc(12.7, 24.6, 2.6), disc(12.7, 24.6, 1.1)), white)
		}
	}
	paint(disc(14.4, 16.3, 0.55), background)
	if resolution != size {
		reduced := image.NewRGBA(image.Rect(0, 0, size, size))
		xdraw.CatmullRom.Scale(reduced, reduced.Bounds(), canvas, canvas.Bounds(), draw.Src, nil)
		canvas = reduced
	}
	var encoded bytes.Buffer
	_ = png.Encode(&encoded, canvas)
	return encoded.Bytes()
}
