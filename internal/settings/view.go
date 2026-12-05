package settings

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/uikit"
)

func (a *Controller) view(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(24).Gap(14).Children(func() {
		ui.Text(c, "设置").FontSize(24).Bold()
		ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() { a.form(c) })
		})
		ui.Row(c).Gap(10).Children(func() {
			if ui.PrimaryButton(c, "保存设置").Disabled(a.saving).Clicked() {
				a.save()
			}
			if ui.Button(c, "关闭").Clicked() {
				a.win.Close()
			}
		})
		ui.Text(c, a.status).MaxLines(2).FontSize(12).TextColor(t.TextMuted)
	})
}

func (a *Controller) form(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "剪贴板历史保存在本机，普通存储，不加密。").TextColor(t.TextMuted)
	ui.Text(c, "打开历史的快捷键")
	ui.TextInput(c, &a.draft.HistoryShortcut).FillWidth()
	ui.Checkbox(c, &a.draft.HideOnBlur, "失焦自动隐藏").Disabled(a.saving)
	ui.Text(c, "切换到其他应用时收起历史窗口；关闭后可保持展开，方便整理记录。").MaxLines(2).FontSize(12).TextColor(t.TextMuted)
	ui.Text(c, "区域截图的快捷键")
	ui.TextInput(c, &a.draft.CaptureShortcut).FillWidth()
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() { ui.Text(c, "历史容量（MB）"); ui.TextInput(c, &a.limitInput).Width(110) })
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "清理时保留最近（月）")
		ui.TextInput(c, &a.settingsMonths).Label("默认保留月份").Width(80)
	})
	ui.Text(c, "空间不足时提示，由你确认按月份清理。\n有备注、已收藏或已置顶的内容不会被批量清理。").FontSize(12).TextColor(t.TextMuted)
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "截图默认粗细")
		if a.annotationWidthInput == "" {
			a.annotationWidthInput = strconv.Itoa(a.draft.DefaultAnnotationWidth)
		}
		if ui.Select(c.Key("default-annotation-width"), &a.annotationWidthInput, uikit.AnnotationWidths).Label("截图默认粗细选项").Width(90).MinWidth(0).Disabled(a.saving).Changed() {
			a.draft.DefaultAnnotationWidth, _ = strconv.Atoi(a.annotationWidthInput)
		}
		ui.Text(c, "3–16 · 保存后用于新截图").FontSize(12).TextColor(t.TextMuted)
	})
	ui.Checkbox(c, &a.draft.HideMainOnCapture, "截图时隐藏主界面").Disabled(a.saving)
	ui.Text(c, "默认开启。关闭后，主界面可一起截入图片；截图结束或取消后会恢复原来的显示状态。").MaxLines(2).FontSize(12).TextColor(t.TextMuted)
	ui.Checkbox(c, &a.draft.CloseEditorAfterCopy, "复制截图后关闭编辑器").Disabled(a.saving)
	ui.Text(c, "默认开启。复制成功后关闭截图窗口；关闭此选项可继续编辑和复制。").MaxLines(2).FontSize(12).TextColor(t.TextMuted)
	if ui.Checkbox(c, &a.startup, "随 Windows 启动").Changed() {
		if err := mygo.App.SetOpenAtLogin(a.startup); err != nil {
			a.startup = !a.startup
			a.report(err)
		}
	}
	ui.Text(c, a.config.Directory).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
	ui.Row(c).Gap(10).Children(func() {
		if ui.Button(c, "打开数据目录").Clicked() {
			a.config.Task(func() { err := mygo.Shell.OpenPath(a.config.Directory); a.config.Update(func() { a.report(err) }) })
		}
		if ui.Button(c, "按月份清理…").Clicked() {
			a.config.OpenCleanup()
		}
	})
}
