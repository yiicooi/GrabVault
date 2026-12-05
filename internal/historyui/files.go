package historyui

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/l10n"
)

func (a *Controller) filesPreviewView(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, fmt.Sprintf(l10n.T("%d 项 · 保留原文件路径；移动或删除后将无法恢复"), len(a.previewFiles))).FontSize(11).TextColor(t.TextMuted).MaxLines(2).Padding(0, 18, 10, 18)
	ui.Scroll(c.Key(a.previewID)).Label(l10n.T("文件预览列表")).Grow(1).Basis(0).MinHeight(0).Padding(0, 16, 16, 16).Gap(8).Children(func() {
		for i, path := range a.previewFiles {
			ui.Row(c.Key(i)).Padding(10).Gap(10).AlignItems(ui.Center).Radius(9).Background(t.SurfaceHover).Children(func() {
				ui.Icon(c, historyFileIcon).FontSize(18).TextColor(t.Accent).Shrink(0)
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Selectable().Children(func() {
					ui.Text(c, filepath.Base(path)).FontSize(13).FontWeight(550).MaxLines(2)
					ui.Text(c, path).Label(l10n.T("文件路径 ") + path).FontSize(11).TextColor(t.TextMuted).MaxLines(3).Tooltip(path)
				})
				if ui.Button(c, l10n.T("打开")).Label(l10n.T("打开文件 ") + path).Tooltip(l10n.T("使用默认应用打开文件或文件夹")).Height(28).PaddingX(8).FontSize(11).Shrink(0).Clicked() {
					a.openHistoryFile(path)
				}
			})
		}
	})
}

func (a *Controller) openHistoryFile(path string) {
	a.task(func() {
		if a.config.Context.Err() != nil {
			return
		}
		_, err := os.Stat(path)
		if err == nil {
			err = a.config.OpenPath(path)
		}
		if err != nil {
			a.update(func() { a.notice(fmt.Sprintf("无法打开“%s”：%v", filepath.Base(path), err), true) })
		}
	})
}
