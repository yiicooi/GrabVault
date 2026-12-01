// Package annotate renders the editor preview and exported image with the same
// rasterizer. It never writes originals or edit history to disk.
package annotate

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

type Tool string

const (
	Arrow     Tool = "arrow"
	Rectangle Tool = "rectangle"
	Text      Tool = "text"
	Mosaic    Tool = "mosaic"
)

type Mark struct {
	Tool     Tool
	From, To image.Point
	Color    color.NRGBA
	Width    int
	Text     string
}

type Document struct {
	Base       *image.RGBA
	Marks      []Mark
	undo, redo []change
}

func New(src image.Image, area image.Rectangle) (*Document, error) {
	area = area.Intersect(src.Bounds())
	if area.Empty() {
		return nil, errors.New("截图选区为空")
	}
	im := image.NewRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
	draw.Draw(im, im.Bounds(), src, area.Min, draw.Src)
	return &Document{Base: im}, nil
}

// NewCaptured takes ownership of a frozen screenshot. A full-frame edit can
// retain its pixels; a crop copies only the selected area to release the rest.
// Callers must not change src after transferring it.
func NewCaptured(src image.Image, area image.Rectangle) (*Document, error) {
	if im, ok := src.(*image.RGBA); ok && area.Intersect(im.Bounds()) == im.Bounds() && im.Bounds().Min == (image.Point{}) && im.Stride == im.Bounds().Dx()*4 && !im.Bounds().Empty() {
		return &Document{Base: im}, nil
	}
	return New(src, area)
}

// A change stores just the affected mark, keeping text edits reversible without
// copying the screenshot or the entire annotation list.
type change struct {
	index          int
	before, after  Mark
	insert, remove bool
}

func (d *Document) CanUndo() bool { return len(d.undo) > 0 }
func (d *Document) CanRedo() bool { return len(d.redo) > 0 }

func (d *Document) Add(m Mark) {
	if m.Tool == Text && strings.TrimSpace(m.Text) == "" || m.Tool != Text && m.From == m.To {
		return
	}
	m.Width = max(1, m.Width)
	d.commit(change{index: len(d.Marks), after: m, insert: true})
}

// EditText replaces a text annotation in place. Clearing it removes it; both
// replacements and removals are one undoable action.
func (d *Document) EditText(index int, m Mark) {
	if index < 0 || index >= len(d.Marks) || d.Marks[index].Tool != Text || m.Tool != Text {
		return
	}
	m.Width = max(1, m.Width)
	if m == d.Marks[index] {
		return
	}
	d.commit(change{index: index, before: d.Marks[index], after: m, remove: strings.TrimSpace(m.Text) == ""})
}
func (d *Document) commit(c change) {
	d.apply(c, true)
	d.undo = append(d.undo, c)
	d.redo = nil
}
func (d *Document) apply(c change, forward bool) {
	m := c.after
	if !forward {
		m = c.before
	}
	switch {
	case c.insert && forward || c.remove && !forward:
		d.Marks = append(d.Marks, Mark{})
		copy(d.Marks[c.index+1:], d.Marks[c.index:])
		d.Marks[c.index] = m
	case c.remove && forward || c.insert && !forward:
		copy(d.Marks[c.index:], d.Marks[c.index+1:])
		d.Marks[len(d.Marks)-1] = Mark{}
		d.Marks = d.Marks[:len(d.Marks)-1]
	default:
		d.Marks[c.index] = m
	}
}
func (d *Document) Undo() {
	if n := len(d.undo); n > 0 {
		c := d.undo[n-1]
		d.undo = d.undo[:n-1]
		d.apply(c, false)
		d.redo = append(d.redo, c)
	}
}
func (d *Document) Redo() {
	if n := len(d.redo); n > 0 {
		c := d.redo[n-1]
		d.redo = d.redo[:n-1]
		d.apply(c, true)
		d.undo = append(d.undo, c)
	}
}
func (d *Document) Render(draft *Mark) *image.RGBA {
	marks := append([]Mark(nil), d.Marks...)
	if draft != nil {
		marks = append(marks, *draft)
	}
	return Render(d.Base, marks)
}
func Render(base *image.RGBA, marks []Mark) *image.RGBA {
	im := image.NewRGBA(base.Bounds())
	draw.Draw(im, im.Bounds(), base, base.Bounds().Min, draw.Src)
	for _, m := range marks {
		switch m.Tool {
		case Rectangle:
			r := Bounds(m.From, m.To).Intersect(im.Bounds())
			w := max(1, m.Width)
			fill(im, image.Rect(r.Min.X, r.Min.Y, r.Max.X, min(r.Min.Y+w, r.Max.Y)), m.Color)
			fill(im, image.Rect(r.Min.X, max(r.Min.Y, r.Max.Y-w), r.Max.X, r.Max.Y), m.Color)
			fill(im, image.Rect(r.Min.X, r.Min.Y, min(r.Min.X+w, r.Max.X), r.Max.Y), m.Color)
			fill(im, image.Rect(max(r.Min.X, r.Max.X-w), r.Min.Y, r.Max.X, r.Max.Y), m.Color)
		case Arrow:
			arrow(im, m)
		case Mosaic:
			mosaic(im, Bounds(m.From, m.To), max(8, m.Width*4))
		case Text:
			text(im, m)
		}
	}
	return im
}
func Bounds(a, b image.Point) image.Rectangle {
	return image.Rect(min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X), max(a.Y, b.Y))
}
func fill(im *image.RGBA, r image.Rectangle, c color.Color) {
	draw.Draw(im, r.Intersect(im.Bounds()), image.NewUniform(c), image.Point{}, draw.Over)
}
func arrow(im *image.RGBA, m Mark) {
	x, y := float64(m.From.X), float64(m.From.Y)
	tx, ty := float64(m.To.X), float64(m.To.Y)
	dx, dy := tx-x, ty-y
	n := math.Hypot(dx, dy)
	if n < 1 {
		return
	}
	ux, uy := dx/n, dy/n
	px, py := -uy, ux
	w := float64(max(1, m.Width)) / 2
	head := math.Min(n*.65, math.Max(12, w*6))
	hx, hy := tx-ux*head, ty-uy*head
	points := [][2]float64{{x + px*w, y + py*w}, {hx + px*w, hy + py*w}, {hx + px*head*.45, hy + py*head*.45}, {tx, ty}, {hx - px*head*.45, hy - py*head*.45}, {hx - px*w, hy - py*w}, {x - px*w, y - py*w}}
	minX, minY, maxX, maxY := points[0][0], points[0][1], points[0][0], points[0][1]
	for _, p := range points[1:] {
		minX, minY = math.Min(minX, p[0]), math.Min(minY, p[1])
		maxX, maxY = math.Max(maxX, p[0]), math.Max(maxY, p[1])
	}
	area := image.Rect(int(math.Floor(minX))-1, int(math.Floor(minY))-1, int(math.Ceil(maxX))+1, int(math.Ceil(maxY))+1).Intersect(im.Bounds())
	if area.Empty() {
		return
	}
	r := vector.NewRasterizer(area.Dx(), area.Dy())
	r.MoveTo(float32(points[0][0]-float64(area.Min.X)), float32(points[0][1]-float64(area.Min.Y)))
	for _, p := range points[1:] {
		r.LineTo(float32(p[0]-float64(area.Min.X)), float32(p[1]-float64(area.Min.Y)))
	}
	r.ClosePath()
	r.Draw(im, area, image.NewUniform(m.Color), image.Point{})
}
func mosaic(im *image.RGBA, area image.Rectangle, block int) {
	area = area.Intersect(im.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y += block {
		for x := area.Min.X; x < area.Max.X; x += block {
			r := image.Rect(x, y, min(x+block, area.Max.X), min(y+block, area.Max.Y))
			var rr, gg, bb, aa, n uint64
			for yy := r.Min.Y; yy < r.Max.Y; yy++ {
				for xx := r.Min.X; xx < r.Max.X; xx++ {
					c := im.RGBAAt(xx, yy)
					rr += uint64(c.R)
					gg += uint64(c.G)
					bb += uint64(c.B)
					aa += uint64(c.A)
					n++
				}
			}
			if n > 0 {
				fill(im, r, color.RGBA{uint8(rr / n), uint8(gg / n), uint8(bb / n), uint8(aa / n)})
			}
		}
	}
}

var systemFont = sync.OnceValue(func() *opentype.Font {
	var paths []string
	if runtime.GOOS == "windows" {
		root := os.Getenv("WINDIR")
		if root == "" {
			root = `C:\Windows`
		}
		paths = []string{filepath.Join(root, "Fonts", "msyh.ttc"), filepath.Join(root, "Fonts", "simhei.ttf")}
	} else {
		paths = []string{"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"}
	}
	for _, path := range paths {
		if b, err := os.ReadFile(path); err == nil {
			if collection, e := opentype.ParseCollection(b); e == nil {
				if f, e := collection.Font(0); e == nil {
					return f
				}
			}
			if f, e := opentype.Parse(b); e == nil {
				return f
			}
		}
	}
	f, _ := opentype.Parse(goregular.TTF)
	return f
})

// TextSize and TextBounds share the export font metrics with the editor's
// input placement and hit testing. From is the top-left of the first line.
func TextSize(m Mark) int { return max(18, m.Width*6) }
func TextBounds(m Mark) image.Rectangle {
	face, err := opentype.NewFace(systemFont(), &opentype.FaceOptions{Size: float64(TextSize(m)), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return image.Rectangle{}
	}
	defer face.Close()
	w := 1
	lines := strings.Split(m.Text, "\n")
	for _, line := range lines {
		w = max(w, font.MeasureString(face, line).Ceil())
	}
	h := (face.Metrics().Height * fixed.Int26_6(len(lines))).Ceil()
	return image.Rect(m.From.X, m.From.Y, m.From.X+w, m.From.Y+h)
}

func text(im *image.RGBA, m Mark) {
	face, err := opentype.NewFace(systemFont(), &opentype.FaceOptions{Size: float64(TextSize(m)), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return
	}
	defer face.Close()
	d := font.Drawer{Dst: im, Src: image.NewUniform(m.Color), Face: face}
	y := fixed.I(m.From.Y) + face.Metrics().Ascent
	for _, line := range strings.Split(m.Text, "\n") {
		d.Dot = fixed.Point26_6{X: fixed.I(m.From.X), Y: y}
		d.DrawString(line)
		y += face.Metrics().Height
	}
}

// Fit maps an image into a view without stretching. Pixel converts view-local
// pointer coordinates back into image pixels, including mixed-DPI displays.
type Fit struct {
	X, Y, W, H, Scale float64
	Width, Height     int
}

func FitImage(viewW, viewH float64, w, h int) Fit {
	if viewW <= 0 || viewH <= 0 || w <= 0 || h <= 0 {
		return Fit{}
	}
	s := math.Min(viewW/float64(w), viewH/float64(h))
	return Fit{X: (viewW - float64(w)*s) / 2, Y: (viewH - float64(h)*s) / 2, W: float64(w) * s, H: float64(h) * s, Scale: s, Width: w, Height: h}
}
func (f Fit) Pixel(x, y float64) (image.Point, bool) {
	if f.Scale <= 0 {
		return image.Point{}, false
	}
	inside := x >= f.X && y >= f.Y && x < f.X+f.W && y < f.Y+f.H
	return image.Pt(max(0, min(f.Width-1, int((x-f.X)/f.Scale))), max(0, min(f.Height-1, int((y-f.Y)/f.Scale)))), inside
}
