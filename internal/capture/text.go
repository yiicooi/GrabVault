package capture

import (
	"fmt"
	"grabvault/internal/uikit"
	"image"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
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
	defer e.state.Refresh()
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
	defer e.state.Refresh()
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
	defer e.state.Refresh()
	e.textEdit, e.text, e.textComposing = nil, "", false
	e.message = "已取消本次文字编辑"
	e.render()
}

func (e *Editor) inlineText() {
	e.state.Mount()
	ui.DynamicOn(func() uint64 {
		e.state.Track()
		if e.textEdit == nil {
			return 0
		}
		return e.textSession
	}, func(session uint64) {
		if session == 0 {
			return
		}
		canvasSize := e.canvas.Size()
		layout := func() (r, handle ui.Rect, fontSize, lineHeight float32, col s.Color) {
			e.state.Track()
			m := e.textEdit.mark
			m.Text = e.text
			r0 := canvasSize.Get()
			if r0.Width == 0 {
				b := e.canvas.Bounds()
				r0 = ui.Size{Width: b.W, Height: b.H}
			}
			w, h := r0.Width, r0.Height
			fit := annotate.FitImage(float64(w), float64(h), e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())
			bounds := annotate.TextBounds(m)
			fontSize = max(1, float32(annotate.TextSize(m))*float32(fit.Scale))
			lineHeight = max(fontSize, float32(bounds.Dy())/float32(strings.Count(m.Text, "\n")+1)*float32(fit.Scale))
			x := max(0, float32(fit.X+float64(m.From.X)*fit.Scale)-4)
			y := max(0, float32(fit.Y+float64(m.From.Y)*fit.Scale)-4)
			if e.owner != nil {
				cut := selectionRect(fit, e.owner.area())
				x, y = max(cut.X-4, x), max(cut.Y-4, y)
				w, h = min(w, cut.X+cut.W), min(h, cut.Y+cut.H)
			}
			width := max(1, min(w-x, max(170, float32(bounds.Dx())*float32(fit.Scale)+20)))
			height := max(1, min(h-y, max(42, lineHeight*float32(strings.Count(m.Text, "\n")+1)+10)))
			r = ui.Rect{X: x, Y: y, W: width, H: height}
			hx, hy := x-24, y
			if hx < 0 {
				hx, hy = x, y-24
				if hy < 0 {
					hy = min(h-22, y+height+2)
				}
			}
			handle = ui.Rect{X: max(0, min(w-22, hx)), Y: max(0, min(h-22, hy)), W: 22, H: 22}
			col = s.RGB(m.Color.R, m.Color.G, m.Color.B)
			return
		}
		uikit.TextAreaBase(&e.state, &e.text).Placeholder(l10n.T("输入文字…")).Key(session).Label(l10n.T("图中文字编辑框")).Ref(&e.textInput).Style(s.Position(s.Absolute), s.MinWidth(0), s.MinHeight(0), s.Padding(4), s.NoWrap(true), s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Palette.Accent), s.Radius(3), s.Dynamic(func() s.Attr {
			r, _, font, line, col := layout()
			return s.Of(s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H), s.FontSize(font), s.FixedLineHeight(line), s.TextColor(col), s.CaretColor(col))
		})).Scrollbars(false).AutoFocus().Disabled(func() bool { e.state.Track(); return e.busy }).ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind == ui.InputCompose {
				e.textComposing = ev.Text != ""
			}
		}).OnKey(func(ev ui.KeyEvent) bool {
			if !e.textComposing && ev.Key == ui.KeyEnter && ev.Mods&ui.Shift == 0 {
				e.commitText()
				e.canvas.Focus()
				return true
			}
			return false
		})
		var handle ui.Element
		uikit.Pointer(ui.Box().Key("text-move").Label(l10n.T("拖动文字")).Tooltip(l10n.T("按住拖动以移动文字")).Ref(&handle).Style(s.Position(s.Absolute), s.Padding(3), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Accent), s.Radius(4), s.Cursor(s.CursorMove), s.Dynamic(func() s.Attr {
			_, r, _, _, _ := layout()
			return s.Of(s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H))
		})).KeepFocus().Disabled(func() bool { e.state.Track(); return e.busy }), func(ev ui.PointerEvent) bool {
			r := handle.Bounds()
			b := e.canvas.Bounds()
			sz := ui.Size{Width: b.W, Height: b.H}
			fit := annotate.FitImage(float64(sz.Width), float64(sz.Height), e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())
			return e.moveText(ev, ui.Point{X: r.X + ev.X, Y: r.Y + ev.Y}, fit.Scale)
		}).Children(func() { ui.Icon(moveTextIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent)) })
	})
}

func (e *Editor) moveText(ev ui.PointerEvent, p ui.Point, scale float64) bool {
	defer e.state.Refresh()
	edit := e.textEdit
	if edit == nil || e.busy || e.closed || scale <= 0 {
		return false
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return false
		}
		edit.dragging, edit.dragStart, edit.dragMark = true, p, edit.mark
		return true
	case ui.PointerMove, ui.PointerRelease, ui.PointerCancel:
		if !edit.dragging {
			return false
		}
		delta := image.Pt(int(math.Round(float64(p.X-edit.dragStart.X)/scale)), int(math.Round(float64(p.Y-edit.dragStart.Y)/scale)))
		area := e.exportArea()
		from := edit.dragMark.From
		delta.X = max(area.Min.X-from.X, min(area.Max.X-1-from.X, delta.X))
		delta.Y = max(area.Min.Y-from.Y, min(area.Max.Y-1-from.Y, delta.Y))
		edit.mark.From, edit.mark.To = from.Add(delta), edit.dragMark.To.Add(delta)
		if ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel {
			if ev.Kind == ui.PointerCancel {
				edit.mark = edit.dragMark
			}
			edit.dragging = false
			e.textInput.Focus()
		}
		return true
	}
	return false
}
