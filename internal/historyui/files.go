package historyui

import (
	"fmt"
	"os"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/l10n"
)

func (a *Controller) filesPreviewView() {
	ui.Textf(l10n.T("%d 项 · 保留原文件路径；移动或删除后将无法恢复"), len(a.previewFiles)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(2), s.Padding(0, 18, 10, 18))
	ui.ScrollView().Key(a.previewID).Label(l10n.T("文件预览列表")).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Padding(0, 16, 16, 16), s.Gap(8)).Children(func() {
		for i, path := range a.previewFiles {
			ui.Row().Key(i).Style(s.Padding(10), s.Gap(10), s.Align(s.Center), s.Radius(9), s.Background(s.Palette.SurfaceHover)).Children(func() {
				ui.Icon(historyFileIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(4)).Selectable().Children(func() {
					ui.Text(filepath.Base(path)).Style(s.FontSize(13), s.FontWeight(550), s.MaxLines(2))
					ui.Text(path).Label(l10n.T("文件路径 ")+path).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(3)).Tooltip(path)
				})
				ui.Button(l10n.T("打开")).Label(l10n.T("打开文件 ")+path).Tooltip(l10n.T("使用默认应用打开文件或文件夹")).Style(s.Height(28), s.Padding(0, 8, 0, 8), s.FontSize(11), s.NoShrink(true)).OnClick(func() {
					defer a.state.Refresh()
					a.openHistoryFile(path)
				})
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
