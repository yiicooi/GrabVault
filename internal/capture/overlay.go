package capture

import (
	"image"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/l10n"
	"grabvault/internal/platform"
	"grabvault/internal/uikit"
)

const adjustSelection annotate.Tool = "selection"

var (
	selectionIcon = uikit.ActionSVG(`<path d="M8 3H3v5M16 3h5v5M21 16v5h-5M8 21H3v-5M8 8h8v8H8z"/>`, false)
	reselectIcon  = uikit.ActionSVG(`<path d="M4 9V4h5M4 4l5 5M20 15v5h-5M20 20l-5-5M8 3h8a5 5 0 0 1 5 5M16 21H8a5 5 0 0 1-5-5"/>`, false)
)

func (s *selection) dropEditor() {
	if s.edit != nil {
		s.edit.release()
		s.edit = nil
	}
}

func (s *selection) ensureEditor(index int) *Editor {
	if s.closed || !s.selected || index != s.active {
		return nil
	}
	if s.edit != nil && s.editIndex == index {
		if index < len(s.windows) {
			s.edit.win = s.windows[index]
		}
		return s.edit
	}
	s.dropEditor()
	doc, err := annotate.NewCaptured(s.frames[index].image, s.frames[index].image.Bounds())
	if err != nil {
		s.host.config.Report(err)
		return nil
	}
	e := s.host.newEditor(doc)
	e.owner, e.tool = s, adjustSelection
	e.message = "拖动内部移动选区 · 拉动边角缩放 · 选择工具直接标注 · Enter 复制"
	if index < len(s.windows) {
		e.win = s.windows[index]
	}
	e.canvas = s.canvases[index]
	s.edit, s.editIndex, s.host.editor = e, index, e
	return e
}

func (s *selection) refreshRegion() {
	if s.edit != nil && s.editIndex == s.active && len(s.edit.doc.Marks) > 0 {
		s.edit.render()
	}
}

func (s *selection) annotationInput(index int, ev ui.InputEvent, p image.Point, tolerance int) bool {
	e := s.edit
	if e == nil || s.editIndex != index || !s.selected || s.dragging {
		return false
	}
	if e.busy {
		return true
	}
	area := s.area()
	p.X, p.Y = max(area.Min.X, min(area.Max.X-1, p.X)), max(area.Min.Y, min(area.Max.Y-1, p.Y))
	return e.pointer(ev, p, true)
}

// The floating panel follows the crop, growing into additional rows on narrow
// displays. It scrolls only when the display itself cannot fit all controls.
func overlayToolbarRect(cut ui.Rect, w, h float32) ui.Rect {
	width := min(float32(760), w-16)
	height := float32(76)
	if width < 760 {
		height = 110
	}
	if width < 490 {
		height = 148
	}
	if width < 250 {
		height = 190
	}
	height = min(height, h-16)
	x := max(8, min(w-width-8, cut.X+cut.W-width))
	y := cut.Y + cut.H + 12
	if y+height > h-8 {
		y = cut.Y - height - 12
	}
	return ui.Rect{X: x, Y: max(8, min(h-height-8, y)), W: width, H: height}
}

// Keep the frozen image's coordinates unchanged. Prefer the space immediately
// to the right of the selection; at the screen edge the panel docks on-screen.
func ocrSidebarRect(cut ui.Rect, w, h float32) ui.Rect {
	width, height := min(float32(360), w-16), min(float32(520), h-16)
	x := max(8, min(w-width-8, cut.X+cut.W+12))
	y := max(8, min(h-height-8, cut.Y))
	return ui.Rect{X: x, Y: y, W: width, H: height}
}

func overlayPanelRects(cut ui.Rect, w, h float32, withOCR bool) (tools, sidebar ui.Rect) {
	tools = overlayToolbarRect(cut, w, h)
	if !withOCR {
		return
	}
	sidebar = ocrSidebarRect(cut, w, h)
	if sidebar.X >= 220 {
		tools = overlayToolbarRect(cut, sidebar.X-8, h)
		return
	}
	// On narrow displays stack the two panels rather than cover the toolbar.
	above, below := tools.Y-16, h-tools.Y-tools.H-16
	if above >= below {
		sidebar.Y, sidebar.H = 8, max(1, min(sidebar.H, above))
	} else {
		sidebar.Y, sidebar.H = tools.Y+tools.H+8, max(1, min(sidebar.H, below))
	}
	return
}

// The overlay still spans the complete captured monitor. Only its controls
// are constrained to the physical work area, converted into the UI's DIPs.
func overlayWorkRect(display platform.Display, w, h float32) ui.Rect {
	work := display.WorkArea.Intersect(display.Bounds)
	if work.Empty() || display.Bounds.Empty() {
		return ui.Rect{W: w, H: h}
	}
	sx, sy := w/float32(display.Bounds.Dx()), h/float32(display.Bounds.Dy())
	return ui.Rect{X: float32(work.Min.X-display.Bounds.Min.X) * sx, Y: float32(work.Min.Y-display.Bounds.Min.Y) * sy, W: float32(work.Dx()) * sx, H: float32(work.Dy()) * sy}
}

func overlayWorkPanelRects(cut, work ui.Rect, withOCR bool) (tools, sidebar ui.Rect) {
	cut.X, cut.Y = cut.X-work.X, cut.Y-work.Y
	tools, sidebar = overlayPanelRects(cut, work.W, work.H, withOCR)
	tools.X, tools.Y = tools.X+work.X, tools.Y+work.Y
	sidebar.X, sidebar.Y = sidebar.X+work.X, sidebar.Y+work.Y
	return
}

func (s *selection) overlayControls(c *ui.Context, index int) {
	if s.closed || !s.selected || s.dragging || s.active != index {
		return
	}
	e := s.ensureEditor(index)
	if e == nil {
		return
	}
	w, h := c.Size()
	fit := annotate.FitImage(float64(w), float64(h), e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())
	session := e.ocr
	work := overlayWorkRect(s.frames[index].display, w, h)
	r, sidebar := overlayWorkPanelRects(selectionRect(fit, s.area()), work, session != nil)
	ui.Column(c.Key("capture-tools")).Label(l10n.T("截图工具栏")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Padding(6).Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(10).Cursor(ui.CursorDefault).Children(func() {
		ui.Scroll(c).Fill().MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() { s.overlayTools(c, e, r.W) })
		})
	})
	if !e.closed && session != nil && e.ocr == session {
		r := sidebar
		ui.Box(c.Key("ocr-sidebar")).Label(l10n.T("文字识别侧栏")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(10).Cursor(ui.CursorDefault).Children(func() { session.sidebar(c, r.W-2, r.H-2) })
	}
}

func (s *selection) overlayTools(c *ui.Context, e *Editor, width float32) {
	narrow := width < 250
	buttonSize := float32(34)
	if narrow {
		buttonSize = 30
	}
	button := func(icon *ui.SVG, label string, active, primary bool) ui.Element {
		return e.toolButton(c.Key(label), icon, label, active, primary).Size(buttonSize, buttonSize)
	}
	tools := func() {
		for _, t := range []struct {
			tool  annotate.Tool
			label string
			icon  *ui.SVG
		}{
			{adjustSelection, "调整选区", selectionIcon}, {annotate.Rectangle, "矩形", rectangleIcon}, {annotate.Arrow, "箭头", arrowIcon}, {annotate.Text, "文字", textIcon}, {annotate.Mosaic, "马赛克", mosaicIcon},
		} {
			if button(t.icon, t.label, e.tool == t.tool, false).Clicked() {
				e.commitText()
				e.tool = t.tool
				e.canvas.Focus()
				e.message = "拖动添加标注 · Ctrl+Z 撤销 · Enter 复制"
				if t.tool == adjustSelection {
					e.message = "拖动内部移动选区 · 拉动边角缩放 · 标注位置保持在原图上"
				}
				if t.tool == annotate.Text {
					e.message = "点击选区输入文字 · Enter 确认文字 · Shift+Enter 换行"
				}
			}
		}
	}
	edits := func() {
		if button(undoIcon, "撤销", false, false).Disabled(e.busy || !e.doc.CanUndo() && e.textEdit == nil).Clicked() {
			e.undo(false)
		}
		if button(redoIcon, "重做", false, false).Disabled(e.busy || !e.doc.CanRedo() || e.textEdit != nil).Clicked() {
			e.undo(true)
		}
		if button(reselectIcon, "重新选择区域", false, false).Tooltip(l10n.T("重选区域并清除本次标注")).Clicked() {
			s.reset()
			s.canvases[s.editIndex].Focus()
		}
	}
	outputs := func() {
		if button(ocrIcon, "提取文字", e.ocr != nil, false).Clicked() {
			e.extractText()
		}
		if button(saveIcon, "另存 PNG", false, false).Clicked() {
			e.export(true)
		}
		if button(closeIcon, "关闭", false, false).Tooltip(l10n.T("取消截图 · Esc")).Clicked() {
			e.close()
		}
		if button(uikit.CopyIcon, "复制", false, true).Tooltip(l10n.T("复制截图 · Enter / Ctrl+C")).Clicked() {
			e.export(false)
		}
	}
	row := func(fn func()) { ui.Row(c).FillWidth().Height(buttonSize).Gap(4).AlignItems(ui.Center).Children(fn) }
	if width >= 490 {
		row(func() {
			tools()
			if width >= 760 {
				editorDivider(c)
				e.properties(c)
			}
			editorDivider(c)
			edits()
			ui.Spacer(c)
			outputs()
		})
	} else {
		row(tools)
		if narrow {
			row(edits)
			row(outputs)
		} else {
			row(func() { edits(); ui.Spacer(c); outputs() })
		}
	}
	if e.closed {
		return
	}
	if width < 760 {
		ui.Row(c).Height(30).AlignItems(ui.Center).Children(func() { e.properties(c, narrow) })
	}
	ui.Text(c, l10n.T(e.message)).Tooltip(l10n.T(e.message)).FontSize(11).MaxLines(1).TextColor(c.Theme().TextMuted).FillWidth().Height(18)
}
