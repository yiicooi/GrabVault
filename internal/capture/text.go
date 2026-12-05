package capture

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/l10n"
)

type textEdit struct {
	index     int // -1 creates a new annotation; other indices replace in place.
	mark      annotate.Mark
	dragging  bool
	dragStart ui.Point
	dragMark  annotate.Mark
}

func (e *Editor) previewMarks() []annotate.Mark {
	marks := make([]annotate.Mark, 0, len(e.doc.Marks))
	for i, m := range e.doc.Marks {
		if e.textEdit == nil || e.textEdit.index != i {
			marks = append(marks, m)
		}
	}
	return marks
}

func (e *Editor) beginText(p image.Point) {
	e.commitText()
	index := -1
	m := e.newMark(p)
	// Last painted text wins when text annotations overlap. Test against
	// export metrics, with a few pixels of tolerance for small glyphs.
	for i := len(e.doc.Marks) - 1; i >= 0; i-- {
		candidate := e.doc.Marks[i]
		if candidate.Tool == annotate.Text && p.In(annotate.TextBounds(candidate).Inset(-4)) {
			index, m = i, candidate
			break
		}
	}
	e.textEdit = &textEdit{index: index, mark: m}
	e.text = m.Text
	e.width = fmt.Sprint(m.Width)
	for name, col := range annotationColors {
		if col == m.Color {
			e.color = name
			break
		}
	}
	e.textSession++
	e.message = "拖动文字旁手柄移动 · Enter 确认 · Shift+Enter 换行 · Esc 取消"
	e.render()
}

func (e *Editor) commitText() {
	if e.textEdit == nil {
		return
	}
	edit := e.textEdit
	edit.mark.Text = e.text
	if edit.index < 0 {
		e.doc.Add(edit.mark)
	} else {
		e.doc.EditText(edit.index, edit.mark)
	}
	e.textEdit, e.text, e.textComposing = nil, "", false
	e.message = "文字已确认 · 使用文字工具点击标注可再次编辑"
	e.render()
}

func (e *Editor) cancelText() {
	e.textEdit, e.text, e.textComposing = nil, "", false
	e.message = "已取消本次文字编辑"
	e.render()
}

func (e *Editor) inlineText(c *ui.Context, fit annotate.Fit, canvasW, canvasH float32) {
	if e.textEdit == nil {
		return
	}
	m := e.textEdit.mark
	m.Text = e.text
	bounds := annotate.TextBounds(m)
	fontSize := max(1, float32(annotate.TextSize(m))*float32(fit.Scale))
	lineHeight := max(fontSize, float32(bounds.Dy())/float32(strings.Count(m.Text, "\n")+1)*float32(fit.Scale))
	// Preserve the text's anchor near image edges; moving the whole input
	// left/up would show the text at a different position from the PNG.
	x := max(0, float32(fit.X+float64(m.From.X)*fit.Scale)-4)
	y := max(0, float32(fit.Y+float64(m.From.Y)*fit.Scale)-4)
	if e.owner != nil {
		cut := selectionRect(fit, e.owner.area())
		x, y = max(cut.X-4, x), max(cut.Y-4, y)
		canvasW, canvasH = min(canvasW, cut.X+cut.W), min(canvasH, cut.Y+cut.H)
	}
	width := max(1, min(canvasW-x, max(170, float32(bounds.Dx())*float32(fit.Scale)+20)))
	height := max(1, min(canvasH-y, max(42, lineHeight*float32(strings.Count(m.Text, "\n")+1)+10)))
	col := ui.RGB(m.Color.R, m.Color.G, m.Color.B)
	ui.TextAreaBase(c.Key(e.textSession), &e.text).Label(l10n.T("图中文字编辑框")).Bind(&e.textInput).Placeholder(l10n.T("输入文字…")).Absolute().Left(x).Top(y).Size(width, height).MinWidth(0).MinHeight(0).Padding(4).FontSize(fontSize).FixedLineHeight(lineHeight).NoWrap().Scrollbars(false).TextColor(col).CaretColor(col).Background(ui.RGBA(0, 0, 0, 0)).Border(1, c.Theme().Accent).Radius(3).AutoFocus().Disabled(e.busy).ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputCompose {
			e.textComposing = ev.Text != ""
		}
	}).HandleInput(func(ev ui.InputEvent) bool {
		if !e.textComposing && ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods&ui.Shift == 0 {
			e.commitText()
			e.canvas.Focus()
			return true
		}
		return false
	})
	// Keep the drag target separate from the input so text selection and IME
	// editing continue to work. Near the left edge, place it above or below.
	handleX, handleY := x-24, y
	if handleX < 0 {
		handleX, handleY = x, y-24
		if handleY < 0 {
			handleY = min(canvasH-22, y+height+2)
		}
	}
	handleX, handleY = max(0, min(canvasW-22, handleX)), max(0, min(canvasH-22, handleY))
	var handle ui.Handle
	ui.Box(c.Key("text-move")).Label(l10n.T("拖动文字")).Tooltip(l10n.T("按住拖动以移动文字")).Bind(&handle).Absolute().Left(handleX).Top(handleY).Size(22, 22).Padding(3).Background(c.Theme().Surface).Border(1, c.Theme().Accent).Radius(4).Cursor(ui.CursorMove).KeepFocus().Disabled(e.busy).HandleInput(func(ev ui.InputEvent) bool {
		bounds := handle.Bounds(c)
		return e.moveText(ev, ui.Point{X: bounds.X + ev.X, Y: bounds.Y + ev.Y}, fit.Scale)
	}).Children(func() { ui.Icon(c, moveTextIcon).FontSize(16).TextColor(c.Theme().Accent) })
}

func (e *Editor) moveText(ev ui.InputEvent, p ui.Point, scale float64) bool {
	edit := e.textEdit
	if edit == nil || e.busy || e.closed || scale <= 0 {
		return false
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		edit.dragging, edit.dragStart, edit.dragMark = true, p, edit.mark
		return true
	case ui.InputPointerMove, ui.InputPointerUp:
		if !edit.dragging {
			return false
		}
		delta := image.Pt(int(math.Round(float64(p.X-edit.dragStart.X)/scale)), int(math.Round(float64(p.Y-edit.dragStart.Y)/scale)))
		area := e.exportArea()
		from := edit.dragMark.From
		delta.X = max(area.Min.X-from.X, min(area.Max.X-1-from.X, delta.X))
		delta.Y = max(area.Min.Y-from.Y, min(area.Max.Y-1-from.Y, delta.Y))
		edit.mark.From, edit.mark.To = from.Add(delta), edit.dragMark.To.Add(delta)
		if ev.Kind == ui.InputPointerUp {
			if ev.Canceled {
				edit.mark = edit.dragMark
			}
			edit.dragging = false
			e.textInput.Focus()
		}
		return true
	}
	return false
}
