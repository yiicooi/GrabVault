package historyui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
)

func (a *Controller) resetHistoryFilters() bool {
	defer a.state.Refresh()
	changed := a.filter != "全部" || a.collection != ""
	a.filter, a.collection = "全部", ""
	return changed
}

func categoryLabel(e history.Entry) string {
	switch e.Category {
	case history.Links:
		return "链接"
	case history.Code:
		return "代码"
	case history.Pictures:
		return "图片"
	case history.FilePaths:
		return "文件"
	}
	if e.Kind == history.Files {
		return "文件"
	}
	if e.Kind == history.Image {
		return "图片"
	}
	return "文字"
}

func filterTab(name, label string, active bool) ui.Element {
	bg, fg := s.Transparent, s.Palette.TextMuted
	if active {
		bg, fg = s.Palette.Accent.Alpha(.13), s.Palette.Accent
	}
	b := ui.Button(l10n.T(label)).Label(l10n.T(name)).Style(s.FontSize(12), s.Height(30), s.Padding(6, 9), s.Radius(8), s.BorderWidth(0), s.BorderColor(s.Palette.Border), s.Background(bg), s.TextColor(fg), s.NoShrink(true))
	if active {
		b = b.Style(s.FontWeight(s.Bold))
	}
	return b
}

func (a *Controller) historyFilters() {
	ui.Dynamic(func() {
		a.state.Track()
		ui.Row().Key("history-filters").Style(s.Gap(2), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			for _, tab := range []struct {
				name     string
				category history.Category
			}{
				{"全部", ""}, {"文字", history.Words}, {"链接", history.Links}, {"图片", history.Pictures}, {"代码", history.Code}, {"文件", history.FilePaths},
			} {
				n := a.counts[tab.category]
				if tab.category == "" {
					n = a.counts.Total()
				}
				label := l10n.T(tab.name)
				if a.counts != nil {
					label = l10n.T(tab.name) + " " + compactCount(n)
				}
				active := a.filter == tab.name || (tab.name == "全部" && a.filter == "") || (tab.name == "文字" && a.filter == "文本")
				filterTab(tab.name, label, active).Tooltip(fmt.Sprintf(l10n.T("%s：%d 条"), l10n.T(tab.name), n)).OnClick(func() {
					defer a.state.Refresh()
					a.filter = tab.name
					a.reload(true)
				})
			}
		})

	})
}

func compactCount(n int64) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/10000)
	}
	return fmt.Sprint(n)
}

func (a *Controller) historyCollections() {
	ui.Dynamic(func() {
		a.state.Track()
		ui.Row().Key("history-collections").Style(s.Gap(2), s.Padding(3), s.Radius(11), s.Background(s.Palette.SurfaceHover), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			all := a.collection == "" || a.collection == "全部记录"
			filterTab("全部记录", "全部记录", all).OnClick(func() {
				defer a.state.Refresh()
				a.collection = ""
				a.reload(true)
			})
			for _, tab := range []struct{ name, label string }{{"收藏", "仅收藏"}, {"备注", "有备注"}, {"置顶", "已置顶"}} {
				filterTab(l10n.T("筛选")+l10n.T(tab.name), tab.label, a.collection == tab.name).OnClick(func() {
					defer a.state.Refresh()
					if a.collection == tab.name {
						a.collection = ""
					} else {
						a.collection = tab.name
					}
					a.reload(true)
				})
			}
		})

	})
}

func (a *Controller) historyPagingFooter() {
	ui.Dynamic(func() {
		a.state.Track()
		ui.Column().Style(s.Padding(10, 14), s.Gap(6), s.Width(s.Fill)).Children(func() {
			message := "暂无记录"
			if len(a.items) > 0 {
				message = fmt.Sprintf("已加载 %d–%d 条", a.pageStart+1, a.pageStart+len(a.items))
				if a.hasMore {
					message += " · 下滑继续加载"
				} else {
					message += " · 已到底"
				}
			}
			if a.loading {
				message = "正在加载…"
			}
			if a.pageError != "" {
				message = "加载失败，请重试"
				ui.Button(l10n.T("重试加载")).OnClick(func() {
					defer a.state.Refresh()
					a.loadHistoryPage(a.pageRetry)
				})
			}
			ui.Text(l10n.T(message)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(2))
		})

	})
}
