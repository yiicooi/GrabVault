package historyui

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/uikit"
)

const historyBodyFontSize = 14

func (a *Controller) view(c *ui.Context) {
	if a.win != nil && a.win.IsDestroyed() {
		return
	}
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).Padding(18, 24).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "GrabVault").FontSize(24).Bold()
			ui.Text(c, "剪贴板与截图 · 仅存本机").FontSize(12).TextColor(t.TextMuted).Grow(1)
			if ui.Button(c, "区域截图").Disabled(a.config.Store == nil || a.config.CaptureActive()).Clicked() {
				a.config.Capture(false)
			}
			if ui.Button(c, "全屏截图").Disabled(a.config.Store == nil || a.config.CaptureActive()).Clicked() {
				a.config.Capture(true)
			}
			if ui.Button(c, "设置").Disabled(a.config.Store == nil).Clicked() {
				a.config.ShowSettings()
			}
			if uikit.IconAction(c.Key("cleanup"), uikit.CleanIcon, "按月份清理", false, false).Disabled(a.config.Store == nil).Clicked() {
				a.openCleanup()
			}
		})
		ui.Row(c).Padding(0, 24, 14).Gap(12).AlignItems(ui.Center).Children(func() {
			if ui.SearchField(c.Key("search"), &a.query).Label("搜索历史").Placeholder("搜索内容、备注或日期…").Grow(1).Bind(&a.search).Changed() {
				a.reload(true)
			}
		})
		a.historyFilters(c)
		if a.capacityBlocked {
			ui.Row(c).Padding(10, 24).Gap(10).AlignItems(ui.Center).Background(t.Selection).Children(func() {
				ui.Text(c, "空间不足，新增历史已暂停。收藏、备注和置顶内容会保留。").FontSize(12).MaxLines(2).Grow(1)
				if ui.Button(c, "清理空间").Clicked() {
					a.openCleanup()
				}
			})
		}
		ui.Divider(c)
		ui.Row(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(36).MinWidth(280).MaxWidth(380).FillHeight().Border(1, t.Border).Children(func() {
				if a.pageStart > 0 && ui.Button(c, "向前加载 100 条").FillWidth().Disabled(a.loading).Clicked() {
					a.loadHistoryPage(-1)
				}
				a.list.Selected = &a.selected
				a.list.Key = func(i int) any { return a.items[i].ID }
				a.list.Label = func(i int) string { return a.items[i].Name }
				a.list.NearEnd = 5
				a.list.EndReached = func(int) { a.loadHistoryPage(1) }
				list := ui.List(c.Key("history"), &a.list, len(a.items), func(i int) {
					e := a.items[i]
					kind := categoryLabel(e)
					ui.Column(c.Key(e.ID)).FillWidth().Label("历史记录 " + strconv.Itoa(a.pageStart+i+1)).Children(func() {
						ui.Column(c).Padding(12, 10).Gap(5).FillWidth().Children(func() {
							muted := t.TextMuted
							if i == a.selected {
								muted = t.AccentText
							}
							ui.Row(c).Gap(6).FillWidth().AlignItems(ui.Center).Children(func() {
								ui.Text(c, e.Name).MaxLines(2).FontSize(historyBodyFontSize).Grow(1).MinWidth(0)
								if e.Favorite {
									ui.Icon(c, uikit.StarFilledIcon).FontSize(14).Tooltip("已收藏").TextColor(ui.RGB(224, 157, 30))
								}
								if e.Pinned {
									ui.Icon(c, uikit.PinIcon).FontSize(14).Tooltip("已置顶")
								}
								if e.Note != "" {
									ui.Icon(c, uikit.NoteIcon).FontSize(14).Tooltip("备注：" + uikit.ShortText(e.Note, 100))
								}
							})
							ui.Row(c).Gap(8).FillWidth().AlignItems(ui.End).Children(func() {
								ui.Text(c, kind+"  ·  "+e.Used.Format("01-02 15:04")).FontSize(11).TextColor(muted).Grow(1).MinWidth(0)
								ui.Text(c, strconv.Itoa(a.pageStart+i+1)).FontSize(11).TextColor(muted).Shrink(0).Label("记录序号 " + strconv.Itoa(a.pageStart+i+1))
							})
						})
						ui.Divider(c)
					})
				}).Grow(1).MinHeight(0).Padding(0, 18, 0, 0).ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 12, ThumbWidth: 5}).KeepScrollbars(true).Children(func() {
					if len(a.items) == 0 {
						message := "复制一段文字或图片\n它会出现在这里"
						if a.query != "" || (a.filter != "" && a.filter != "全部") || (a.collection != "" && a.collection != "全部记录") {
							message = "没有匹配的记录"
						}
						ui.Text(c, message).Padding(24).TextColor(t.TextMuted)
					}
				})
				if list.Submitted() && a.selected >= 0 && a.selected < len(a.items) {
					a.copyEntry(a.items[a.selected])
				}
				a.historyPagingFooter(c)
			})
			ui.Column(c).Grow(1).FillHeight().MinHeight(0).MinWidth(0).Padding(20).Gap(14).Children(func() {
				if a.selected < 0 || a.selected >= len(a.items) {
					ui.Text(c, "选择一条记录查看内容").TextColor(t.TextMuted)
					return
				}
				e := a.items[a.selected]
				if e.ID != a.previewID {
					a.loadPreview(e)
				}
				ui.Text(c, e.Name).FontSize(17).Bold().MaxLines(2)
				ui.Text(c, e.Created.Format("2006-01-02 15:04:05")+"  ·  "+uikit.FormatBytes(e.Bytes)).FontSize(12).TextColor(t.TextMuted)
				if e.Note != "" {
					ui.Row(c).Gap(8).Padding(10).FillWidth().Radius(8).Background(t.Selection).Children(func() {
						ui.Icon(c, uikit.NoteIcon).FontSize(16).TextColor(t.Accent)
						ui.Text(c, uikit.ShortText(e.Note, 160)).MaxLines(2).FontSize(12).Grow(1)
					})
				}
				if e.Kind == history.Image && a.previewImage != nil {
					ui.Image(c, a.previewImage).Grow(1).FillWidth().MinHeight(0).Fit(ui.Contain)
				} else {
					ui.TextArea(c.Key(e.ID), &a.previewText).ReadOnly(true).FontSize(historyBodyFontSize).Grow(1).FillWidth().MinHeight(0)
				}
			})
			a.entryActions(c, a.selected >= 0 && a.selected < len(a.items))
		})
		ui.Divider(c)
		ui.Row(c).Padding(10, 20).Gap(12).AlignItems(ui.Center).Children(func() {
			state := "记录中"
			if a.config.Paused() {
				state = "已暂停"
			}
			if ui.Button(c, state).Disabled(a.config.Store == nil).Clicked() {
				a.config.TogglePause()
			}
			ui.Text(c, a.status).FontSize(12).MaxLines(2).TextColor(t.TextMuted).Grow(1)
			ui.Text(c, uikit.FormatBytes(a.usage)+" / "+uikit.FormatBytes(a.settings().Limit)).FontSize(12).TextColor(t.TextMuted)
		})
	})
	if !a.noteOpen && !a.cleanupOpen && !a.confirmOpen && c.Shortcut(0, ui.KeyEscape) {
		a.win.Hide()
	}
	if !c.FocusTakesText() && c.Shortcut(0, ui.KeyDelete) && a.selected >= 0 && a.selected < len(a.items) {
		a.deleteEntry(a.items[a.selected])
	}
	a.noteView(c)
	a.cleanupView(c)
	a.confirmationView(c)
}
