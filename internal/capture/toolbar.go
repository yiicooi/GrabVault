package capture

import (
	"image"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

func (e *Editor) toolButton(icon *ui.SVG, label string, active, primary bool) ui.Element {
	return uikit.IconAction(icon, label, false, primary).Style(s.Width(34), s.Height(34)).Style(s.Padding(7), s.Shrink(1), s.MinWidth(0), s.NoShrink(false)).Style(s.Radius(7), s.When(func() bool {
		e.state.Track()
		switch label {
		case "矩形":
			return e.tool == annotate.Rectangle
		case "箭头":
			return e.tool == annotate.Arrow
		case "文字":
			return e.tool == annotate.Text
		case "马赛克":
			return e.tool == annotate.Mosaic
		case "调整选区":
			return e.tool == adjustSelection
		case "提取文字":
			return e.ocr != nil
		}
		return active
	}, s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent))).Disabled(func() bool {
		e.state.Track()
		return e.busy
	})
}

func editorDivider() {
	ui.Box().Style(s.Width(1), s.Height(22)).Style(s.Margin(0, 4), s.Background(s.Palette.Border))
}

func (e *Editor) properties(narrow ...bool) {
	gap, button, dot, width := float32(4), float32(22), float32(14), float32(56)
	if len(narrow) > 0 && narrow[0] {
		gap, button, dot, width = 3, 18, 12, 46
	}
	ui.Row().Style(s.Gap(gap), s.Align(s.Center)).Children(func() {
		for _, name := range []string{"红色", "蓝色", "黄色", "白色", "黑色"} {
			markColor := annotationColors[name]
			col := s.RGB(markColor.R, markColor.G, markColor.B)
			b := ui.Button("").Key(name).Label(l10n.T(name)).Tooltip(l10n.T(name)).Style(s.Width(button), s.Height(26)).Style(s.Padding(3), s.Radius(6)).Disabled(func() bool {
				e.state.Track()
				return e.busy
			})
			b.Style(s.Dynamic(func() s.Attr {
				e.state.Track()
				if e.color == name {
					return s.Of(s.Background(s.Palette.Selection), s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
				}
				return s.Of()
			}))
			b.Children(func() {
				ui.Box().Style(s.Width(dot), s.Height(dot)).Style(s.Radius(dot/2), s.Background(col), s.BorderWidth(1), s.BorderColor(s.RGBA(100, 110, 125, 0.5)))
			}).OnClick(func() {
				defer e.state.Refresh()
				e.color = name
				if e.textEdit != nil {
					e.textEdit.mark.Color = markColor
					e.textInput.Focus()
				}
			})
		}
		uikit.Select(&e.state, &e.width, uikit.AnnotationWidths).Key("stroke-width").Label(l10n.T("标注粗细")).Tooltip(l10n.T("粗细 / 字号")).Style(s.Width(width), s.MinWidth(0), s.Height(30)).Disabled(func() bool {
			e.state.Track()
			return e.busy
		}).OnChange(func() {
			defer e.state.Refresh()
			if e.textEdit != nil {
				e.textEdit.mark.Width = e.newMark(image.Point{}).Width
				e.textInput.Focus()
			}
		})

	})
}

func (e *Editor) toolbar(compact bool) {
	height := float32(44)
	if compact {
		height = 78
	}
	ui.Column().Key("editor-toolbar").Label(l10n.T("截图工具栏")).Style(s.Width(s.Fill), s.Height(height), s.NoShrink(true), s.Padding(4, 6), s.Gap(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(34), s.Gap(4), s.Align(s.Center)).Children(func() {
			for _, tool := range []struct {
				kind  annotate.Tool
				label string
				icon  *ui.SVG
			}{{annotate.Rectangle, "矩形", rectangleIcon}, {annotate.Arrow, "箭头", arrowIcon}, {annotate.Text, "文字", textIcon}, {annotate.Mosaic, "马赛克", mosaicIcon}} {
				e.toolButton(tool.icon, tool.label, e.tool == tool.kind, false).OnClick(func() {
					defer e.state.Refresh()
					e.commitText()
					e.tool = tool.kind
					if e.tool == annotate.Text {
						e.message = "点击图片输入文字 · 点击已有文字编辑"
					} else {
						e.message = "拖动添加标注 · Ctrl+Z 撤销"
					}
				})
			}
			editorDivider()
			if !compact {
				e.properties()
				editorDivider()
			}
			e.toolButton(undoIcon, "撤销", false, false).Disabled(func() bool {
				e.state.Track()
				return e.closed || e.doc == nil || e.busy || !e.doc.CanUndo() && e.textEdit == nil
			}).OnClick(func() {
				defer e.state.Refresh()
				e.undo(false)
			})
			e.toolButton(redoIcon, "重做", false, false).Disabled(func() bool {
				e.state.Track()
				return e.closed || e.doc == nil || e.busy || !e.doc.CanRedo() || e.textEdit != nil
			}).OnClick(func() {
				defer e.state.Refresh()
				e.undo(true)
			})
			ui.Spacer()
			e.toolButton(ocrIcon, "提取文字", e.ocr != nil, false).OnClick(func() {
				defer e.state.Refresh()
				e.extractText()
			})
			e.toolButton(saveIcon, "另存 PNG", false, false).OnClick(func() {
				defer e.state.Refresh()
				e.export(true)
			})
			e.toolButton(closeIcon, "关闭", false, false).OnClick(func() {
				defer e.state.Refresh()
				e.close()
			})
			e.toolButton(uikit.CopyIcon, "复制", false, true).OnClick(func() {
				defer e.state.Refresh()
				e.export(false)
			})
		})
		if compact {
			ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center)).Children(func() {
				e.properties()
				ui.Spacer()
				ui.Text(l10n.T("颜色 / 粗细")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		}
	})
}
