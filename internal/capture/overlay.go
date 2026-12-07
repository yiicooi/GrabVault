package capture

import (
	"image"

	"github.com/egoist/mygo/style"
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
	defer s.state.Refresh()
	if s.edit != nil {
		s.edit.release()
		s.edit = nil
	}
}

func (s *selection) ensureEditor(index int) *Editor {
	defer s.state.Refresh()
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

func (s *selection) annotationInput(index int, ev ui.PointerEvent, p image.Point, tolerance int) bool {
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

func (s *selection) overlayControls(index int) {
	c := ui.Current()
	ui.DynamicOn(func() *Editor {
		s.state.Track()
		if s.closed || !s.selected || s.dragging || s.active != index {
			return nil
		}
		return s.edit
	}, func(e *Editor) {
		if e == nil {
			return
		}
		geometry := func() (ui.Rect, ui.Rect) {
			s.state.Track()
			e.state.Track()
			sz := c.Size().Get()
			fit := annotate.FitImage(float64(sz.Width), float64(sz.Height), e.doc.Base.Bounds().Dx(), e.doc.Base.Bounds().Dy())
			work := overlayWorkRect(s.frames[index].display, sz.Width, sz.Height)
			return overlayWorkPanelRects(selectionRect(fit, s.area()), work, e.ocr != nil)
		}
		ui.Column().Key("capture-tools").Label(l10n.T("截图工具栏")).Style(style.Position(style.Absolute), style.Padding(6), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(10), style.Cursor(style.CursorDefault), style.Dynamic(func() style.Attr {
			r, _ := geometry()
			return style.Of(style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H))
		})).Children(func() {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).Children(func() {
				ui.DynamicOn(func() float32 { r, _ := geometry(); return r.W }, func(width float32) {
					ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() { s.overlayTools(e, width) })
				})
			})
		})
		uikit.Dynamic(&e.state, func() *ocrSession { return e.ocr }, func() {
			if e.ocr == nil {
				return
			}
			session := e.ocr
			ui.Box().Key("ocr-sidebar").Label(l10n.T("文字识别侧栏")).Style(style.Position(style.Absolute), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(10), style.Cursor(style.CursorDefault), style.Dynamic(func() style.Attr {
				_, r := geometry()
				return style.Of(style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H))
			})).Children(func() {
				initial := ui.Untrack(func() ui.Rect { _, r := geometry(); return r })
				session.sidebar(initial.W-2, initial.H-2)
			})
		})
	})
}

func (s *selection) overlayTools(e *Editor, width float32) {
	narrow := width < 250
	buttonSize := float32(34)
	if narrow {
		buttonSize = 30
	}
	button := func(icon *ui.SVG, label string, active, primary bool) ui.Element {
		return e.toolButton(icon, label, active, primary).Style(style.Width(buttonSize), style.Height(buttonSize))
	}
	tools := func() {
		for _, t := range []struct {
			tool  annotate.Tool
			label string
			icon  *ui.SVG
		}{
			{adjustSelection, "调整选区", selectionIcon}, {annotate.Rectangle, "矩形", rectangleIcon}, {annotate.Arrow, "箭头", arrowIcon}, {annotate.Text, "文字", textIcon}, {annotate.Mosaic, "马赛克", mosaicIcon},
		} {

			button(t.icon, t.label, e.tool == t.tool, false).OnClick(func() {
				defer s.state.Refresh()
				defer e.state.Refresh()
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
			})

		}
	}
	edits := func() {

		button(undoIcon, "撤销", false, false).Disabled(func() bool {
			e.state.Track()
			return e.closed || e.doc == nil || e.busy || !e.doc.CanUndo() && e.textEdit == nil
		}).OnClick(func() {
			defer s.state.Refresh()
			defer e.state.Refresh()
			e.undo(false)
		})

		button(redoIcon, "重做", false, false).Disabled(func() bool {
			e.state.Track()
			return e.closed || e.doc == nil || e.busy || !e.doc.CanRedo() || e.textEdit != nil
		}).OnClick(func() {
			defer s.state.Refresh()
			defer e.state.Refresh()
			e.undo(true)
		})

		button(reselectIcon, "重新选择区域", false, false).Tooltip(l10n.T("重选区域并清除本次标注")).OnClick(func() {
			defer s.state.Refresh()
			defer e.state.Refresh()
			s.reset()
			s.canvases[s.editIndex].Focus()
		})

	}
	outputs := func() {

		button(ocrIcon, "提取文字", e.ocr != nil, false).OnClick(func() {
			defer s.state.Refresh()
			defer e.state.Refresh()
			e.extractText()
		})

		button(saveIcon, "另存 PNG", false, false).OnClick(func() {
			defer s.state.Refresh()
			defer e.state.Refresh()
			e.export(true)
		})

		button(closeIcon, "关闭", false, false).Tooltip(l10n.T("取消截图 · Esc")).OnClick(func() {
			defer s.state.Refresh()
			defer e.state.Refresh()
			e.close()
		})

		button(uikit.CopyIcon, "复制", false, true).Tooltip(l10n.T("复制截图 · Enter / Ctrl+C")).OnClick(func() {
			defer s.state.Refresh()
			defer e.state.Refresh()
			e.export(false)
		})

	}
	row := func(fn func()) {
		ui.Row().Style(style.Width(style.Fill), style.Height(buttonSize), style.Gap(4), style.Align(style.Center)).Children(fn)
	}
	if width >= 490 {
		row(func() {
			tools()
			if width >= 760 {
				editorDivider()
				e.properties()
			}
			editorDivider()
			edits()
			ui.Spacer()
			outputs()
		})
	} else {
		row(tools)
		if narrow {
			row(edits)
			row(outputs)
		} else {
			row(func() { edits(); ui.Spacer(); outputs() })
		}
	}
	if e.closed {
		return
	}
	if width < 760 {
		ui.Row().Style(style.Height(30), style.Align(style.Center)).Children(func() { e.properties(narrow) })
	}
	ui.Text(func() string { e.state.Track(); return l10n.T(e.message) }).Tooltip(func() string { e.state.Track(); return l10n.T(e.message) }).Style(style.FontSize(11), style.MaxLines(1), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill), style.Height(18))
}
