package historyui

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
)

func (a *Controller) resetHistoryFilters() bool {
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

func filterTab(c *ui.Context, name, label string, active bool) ui.Element {
	t := c.Theme()
	bg, fg := ui.Transparent, t.TextMuted
	if active {
		bg, fg = t.Accent.Alpha(.13), t.Accent
	}
	b := ui.Button(c, l10n.T(label)).Label(l10n.T(name)).FontSize(12).Height(30).Padding(6, 9).Radius(8).Border(0, t.Border).Background(bg).TextColor(fg).Shrink(0)
	if active {
		b = b.Bold()
	}
	return b
}

func (a *Controller) historyFilters(c *ui.Context) {
	ui.Row(c.Key("history-filters")).Gap(2).Shrink(0).AlignItems(ui.Center).Children(func() {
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
			if filterTab(c.Key(tab.name), tab.name, label, active).Tooltip(fmt.Sprintf(l10n.T("%s：%d 条"), l10n.T(tab.name), n)).Clicked() {
				a.filter = tab.name
				a.reload(true)
			}
		}
	})
}

func compactCount(n int64) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/10000)
	}
	return fmt.Sprint(n)
}

func (a *Controller) historyCollections(c *ui.Context) {
	t := c.Theme()
	ui.Row(c.Key("history-collections")).Gap(2).Padding(3).Radius(11).Background(t.SurfaceHover).Shrink(0).AlignItems(ui.Center).Children(func() {
		all := a.collection == "" || a.collection == "全部记录"
		if filterTab(c.Key("all-records"), "全部记录", "全部记录", all).Clicked() {
			a.collection = ""
			a.reload(true)
		}
		for _, tab := range []struct{ name, label string }{{"收藏", "仅收藏"}, {"备注", "有备注"}, {"置顶", "已置顶"}} {
			if filterTab(c.Key(tab.name), l10n.T("筛选")+l10n.T(tab.name), tab.label, a.collection == tab.name).Clicked() {
				if a.collection == tab.name {
					a.collection = ""
				} else {
					a.collection = tab.name
				}
				a.reload(true)
			}
		}
	})
}

func (a *Controller) historyPagingFooter(c *ui.Context) {
	ui.Column(c).Padding(10, 14).Gap(6).FillWidth().Children(func() {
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
			if ui.Button(c, l10n.T("重试加载")).Clicked() {
				a.loadHistoryPage(a.pageRetry)
			}
		}
		ui.Text(c, l10n.T(message)).FontSize(11).TextColor(c.Theme().TextMuted).MaxLines(2)
	})
}
