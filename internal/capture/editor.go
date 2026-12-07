package capture

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"grabvault/internal/annotate"
	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

type Editor struct {
	state         uikit.State
	host          *Controller
	win           *mygo.Window
	owner         *selection
	previewArea   image.Rectangle
	doc           *annotate.Document
	bitmap        *ui.Bitmap
	tool          annotate.Tool
	color         string
	width         string
	text          string
	textEdit      *textEdit
	textSession   uint64
	textInput     ui.Element
	textComposing bool
	draft         *annotate.Mark
	canvas        ui.Element
	version       uint64
	rendering     bool
	busy          bool
	message       string
	returnWindows []*mygo.Window
	closed        bool
	ocr           *ocrSession
}

func (a *Controller) openEditor(im image.Image, area image.Rectangle, restore []*mygo.Window) {
	doc, err := annotate.NewCaptured(im, area)
	if err != nil {
		restoreWindows(restore)
		a.config.Report(err)
		return
	}
	e := a.newEditor(doc)
	e.returnWindows = restore
	a.editor = e
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	w, h := editorWindowSize(doc.Base.Bounds().Dx(), doc.Base.Bounds().Dy(), display)
	e.win = mygo.NewWindow(mygo.WindowOptions{Title: l10n.T("GrabVault · 截图标注"), Width: w, Height: h, UseContentSize: true, X: display.WorkArea.X + (display.WorkArea.Width-w)/2, Y: display.WorkArea.Y + (display.WorkArea.Height-h)/2, MinWidth: 416, MinHeight: 128, Content: ui.View(e.view)})
	uikit.SetWindowIcon(e.win)
	e.win.OnClosed(func() {
		restore := e.returnWindows
		e.release()
		restoreWindows(restore)
		if !a.config.Quitting() {
			a.config.HistoryChanged(0)
		}
		a.config.Finished()
	})
}

func (a *Controller) newEditor(doc *annotate.Document) *Editor {
	width := a.config.Settings().DefaultAnnotationWidth
	if width < 3 || width > 16 {
		width = history.DefaultSettings().DefaultAnnotationWidth
	}
	return &Editor{host: a, doc: doc, bitmap: ui.NewBitmap(editorPreview(doc.Base)), previewArea: doc.Base.Bounds(), tool: annotate.Arrow, color: "红色", width: strconv.Itoa(width), message: "拖动添加标注 · 文字工具点击图片输入"}
}

func (e *Editor) release() {
	e.state.Reset()

	e.closed = true
	if e.ocr != nil {
		e.ocr.dispose()
		e.ocr = nil
	}
	e.version++
	if e.host.editor == e {
		e.host.editor = nil
	}
	e.doc, e.bitmap, e.draft, e.returnWindows = nil, nil, nil, nil
	e.canvas, e.textInput = ui.Element{}, ui.Element{}
	e.textEdit, e.text, e.owner = nil, "", nil
}

func (e *Editor) exportArea() image.Rectangle {
	if e.owner != nil {
		return e.owner.area().Intersect(e.doc.Base.Bounds())
	}
	return e.doc.Base.Bounds()
}

// Render in screen coordinates before cropping, so clipping an existing
// rectangle or mosaic never changes its border or pixel-block alignment.
func renderRegion(base *image.RGBA, marks []annotate.Mark, area image.Rectangle) *image.RGBA {
	im := annotate.Render(base, marks)
	area = area.Intersect(im.Bounds())
	if area == im.Bounds() {
		return im
	}
	crop := image.NewRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
	draw.Draw(crop, crop.Bounds(), im, area.Min, draw.Src)
	return crop
}

// Size the content around the screenshot at its display scale. Large images
// shrink to the monitor's work area; small captures no longer open a fixed
// 1120x800 canvas. The only minimum width is for the compact toolbar.
func editorWindowSize(w, h int, display mygo.Display) (int, int) {
	scale := display.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	maxW, maxH := display.WorkArea.Width-32, display.WorkArea.Height-72
	if maxW <= 0 || maxH <= 0 {
		maxW, maxH = 1280, 840
	}
	s := math.Min(1/scale, math.Min(float64(maxW-16)/float64(w), float64(maxH-124)/float64(h)))
	width := min(maxW, max(400, int(math.Ceil(float64(w)*s))+16))
	height := min(maxH, max(32, int(math.Ceil(float64(h)*s)))+editorChrome(float32(width)))
	return width, height
}

var annotationColors = map[string]color.NRGBA{"红色": {R: 240, G: 65, B: 75, A: 255}, "蓝色": {R: 50, G: 110, B: 245, A: 255}, "黄色": {R: 255, G: 200, B: 30, A: 255}, "白色": {R: 255, G: 255, B: 255, A: 255}, "黑色": {A: 255}}

func (e *Editor) newMark(p image.Point) annotate.Mark {
	width := history.DefaultSettings().DefaultAnnotationWidth
	fmt.Sscan(e.width, &width)
	return annotate.Mark{Tool: e.tool, From: p, To: p, Color: annotationColors[e.color], Width: max(3, min(16, width)), Text: e.text}
}

// The editor fits its image into the window and has no pixel zoom. Upload a
// bounded display image rather than a 4K/8K texture; Base and PNG exports keep
// every original pixel. Marks are rasterized before scaling for consistency.
func editorPreview(im *image.RGBA) *image.RGBA {
	b := im.Bounds()
	const maxSide = 1920
	if max(b.Dx(), b.Dy()) <= maxSide {
		return im
	}
	w := max(1, b.Dx()*maxSide/max(b.Dx(), b.Dy()))
	h := max(1, b.Dy()*maxSide/max(b.Dx(), b.Dy()))
	preview := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(preview, preview.Bounds(), im, b, draw.Src, nil)
	return preview
}

// Render jobs are coalesced. Mouse input never waits for a full-resolution
// mosaic or text rasterization, and stale jobs cannot replace a newer frame.
func (e *Editor) render() {
	defer e.state.Refresh()
	e.version++
	if e.rendering {
		return
	}
	e.startRender()
}

func (e *Editor) startRender() {
	defer e.state.Refresh()
	if e.closed {
		return
	}
	e.rendering = true
	version := e.version
	marks := e.previewMarks()
	if e.draft != nil {
		marks = append(marks, *e.draft)
	}
	base, area := e.doc.Base, e.exportArea()
	if area.Empty() {
		e.rendering = false
		return
	}
	e.host.config.Task(func() {
		im := editorPreview(renderRegion(base, marks, area))
		e.win.Update(func() {
			defer e.state.Refresh()
			e.rendering = false
			if e.closed {
				return
			}
			if version == e.version {
				// Keep the image identity so the renderer replaces its texture
				// instead of caching another full-resolution image per edit.
				e.bitmap.Update(im)
				e.previewArea = area
				if e.owner != nil {
					e.owner.invalidate()
				}
			} else {
				e.startRender()
			}
		})
	})
}
