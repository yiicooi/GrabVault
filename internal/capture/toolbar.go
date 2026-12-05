package capture

import (
	"image"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/annotate"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

func (e *Editor) toolButton(c *ui.Context, icon *ui.SVG, label string, active, primary bool) ui.Element {
	return uikit.IconAction(c, icon, label, active, primary).Size(34, 34).Padding(7).Radius(7).Disabled(e.busy)
}

func editorDivider(c *ui.Context) {
	ui.Box(c).Size(1, 22).Margin(0, 4).Background(c.Theme().Border)
}

func (e *Editor) properties(c *ui.Context, narrow ...bool) {
	gap, button, dot, width := float32(4), float32(22), float32(14), float32(56)
	if len(narrow) > 0 && narrow[0] {
		gap, button, dot, width = 3, 18, 12, 46
	}
	ui.Row(c).Gap(gap).AlignItems(ui.Center).Children(func() {
		for _, name := range []string{"红色", "蓝色", "黄色", "白色", "黑色"} {
			markColor := annotationColors[name]
			col := ui.RGB(markColor.R, markColor.G, markColor.B)
			b := ui.Button(c.Key(name), "").Label(l10n.T(name)).Tooltip(l10n.T(name)).Size(button, 26).Padding(3).Radius(6).Disabled(e.busy)
			if e.color == name {
				b = b.Background(c.Theme().Selection).Border(1, c.Theme().Accent)
			}
			if b.Children(func() { ui.Box(c).Size(dot, dot).Radius(dot/2).Background(col).Border(1, ui.RGBA(100, 110, 125, 0.5)) }).Clicked() {
				e.color = name
				if e.textEdit != nil {
					e.textEdit.mark.Color = markColor
					e.textInput.Focus()
				}
			}
		}
		if ui.Select(c.Key("stroke-width"), &e.width, uikit.AnnotationWidths).Label(l10n.T("标注粗细")).Tooltip(l10n.T("粗细 / 字号")).Width(width).MinWidth(0).Height(30).Disabled(e.busy).Changed() && e.textEdit != nil {
			e.textEdit.mark.Width = e.newMark(image.Point{}).Width
			e.textInput.Focus()
		}
	})
}

func (e *Editor) toolbar(c *ui.Context, compact bool) {
	height := float32(44)
	if compact {
		height = 78
	}
	ui.Column(c.Key("editor-toolbar")).Label(l10n.T("截图工具栏")).FillWidth().Height(height).Shrink(0).Padding(4, 6).Gap(4).Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(10).Children(func() {
		ui.Row(c).FillWidth().Height(34).Gap(4).AlignItems(ui.Center).Children(func() {
			for _, tool := range []struct {
				kind  annotate.Tool
				label string
				icon  *ui.SVG
			}{{annotate.Rectangle, "矩形", rectangleIcon}, {annotate.Arrow, "箭头", arrowIcon}, {annotate.Text, "文字", textIcon}, {annotate.Mosaic, "马赛克", mosaicIcon}} {
				if e.toolButton(c.Key(tool.kind), tool.icon, tool.label, e.tool == tool.kind, false).Clicked() {
					e.commitText()
					e.tool = tool.kind
					if e.tool == annotate.Text {
						e.message = "点击图片输入文字 · 点击已有文字编辑"
					} else {
						e.message = "拖动添加标注 · Ctrl+Z 撤销"
					}
				}
			}
			editorDivider(c)
			if !compact {
				e.properties(c)
				editorDivider(c)
			}
			if e.toolButton(c.Key("undo"), undoIcon, "撤销", false, false).Disabled(e.busy || !e.doc.CanUndo() && e.textEdit == nil).Clicked() {
				e.undo(false)
			}
			if e.toolButton(c.Key("redo"), redoIcon, "重做", false, false).Disabled(e.busy || !e.doc.CanRedo() || e.textEdit != nil).Clicked() {
				e.undo(true)
			}
			ui.Spacer(c)
			if e.toolButton(c.Key("ocr"), ocrIcon, "提取文字", e.ocr != nil, false).Clicked() {
				e.extractText()
			}
			if e.toolButton(c.Key("save"), saveIcon, "另存 PNG", false, false).Clicked() {
				e.export(true)
			}
			if e.toolButton(c.Key("close"), closeIcon, "关闭", false, false).Clicked() {
				e.close()
			}
			if e.toolButton(c.Key("copy"), uikit.CopyIcon, "复制", false, true).Clicked() {
				e.export(false)
			}
		})
		if compact {
			ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Children(func() {
				e.properties(c)
				ui.Spacer(c)
				ui.Text(c, l10n.T("颜色 / 粗细")).FontSize(11).TextColor(c.Theme().TextMuted)
			})
		}
	})
}
