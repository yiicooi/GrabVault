package historyui

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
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
	}
	if e.Kind == history.Image {
		return "图片"
	}
	return "文字"
}

func filterTab(c *ui.Context, name, label string, active bool) ui.Element {
	t := c.Theme()
	bg, fg := t.Background, t.TextMuted
	if active {
		bg, fg = ui.RGBA(126, 87, 230, .15), ui.RGB(111, 75, 216)
		if t.Dark {
			bg, fg = ui.RGBA(155, 123, 244, .22), ui.RGB(192, 168, 255)
		}
	}
	b := ui.Button(c, label).Label(name).FontSize(13).Padding(9, 12).Radius(10).Border(0, t.Border).Background(bg).TextColor(fg)
	if active {
		b = b.Bold()
	}
	return b
}

func (a *Controller) historyFilters(c *ui.Context) {
	ui.Row(c.Key("history-filters")).Padding(0, 24, 14).Gap(4).FillWidth().AlignItems(ui.Center).Children(func() {
		for _, tab := range []struct {
			name     string
			category history.Category
		}{
			{"全部", ""}, {"文字", history.Words}, {"链接", history.Links}, {"图片", history.Pictures}, {"代码", history.Code},
		} {
			n := a.counts[tab.category]
			if tab.category == "" {
				n = a.counts.Total()
			}
			label := tab.name
			if a.counts != nil {
				label = fmt.Sprintf("%s %d", tab.name, n)
			}
			active := a.filter == tab.name || (tab.name == "全部" && a.filter == "") || (tab.name == "文字" && a.filter == "文本")
			if filterTab(c.Key(tab.name), tab.name, label, active).Clicked() {
				a.filter = tab.name
				a.reload(true)
			}
		}
		ui.Spacer(c)
		ui.Divider(c).Height(22)
		for _, name := range []string{"收藏", "备注", "置顶"} {
			label := "仅收藏"
			if name == "备注" {
				label = "有备注"
			}
			if name == "置顶" {
				label = "已置顶"
			}
			if filterTab(c.Key(name), "筛选"+name, label, a.collection == name).Clicked() {
				if a.collection == name {
					a.collection = ""
				} else {
					a.collection = name
				}
				a.reload(true)
			}
		}
	})
}

func (a *Controller) historyPagingFooter(c *ui.Context) {
	ui.Column(c).Padding(8, 10).Gap(6).FillWidth().Children(func() {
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
			if ui.Button(c, "重试加载").Clicked() {
				a.loadHistoryPage(a.pageRetry)
			}
		}
		ui.Text(c, message).FontSize(11).TextColor(c.Theme().TextMuted).MaxLines(2)
	})
}
