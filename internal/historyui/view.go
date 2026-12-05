package historyui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

const historyBodyFontSize = 14

func (a *Controller) view(c *ui.Context) {
	if a.win != nil && a.win.IsDestroyed() {
		return
	}
	t := historyLightTheme
	if c.Theme().Dark {
		t = historyDarkTheme
	}
	ui.Themed(c, t).Column().Fill().Background(t.Background).Children(func() {
		a.historyHeader(c)
		if a.capacityBlocked {
			ui.Row(c).Padding(10, 20).Gap(10).AlignItems(ui.Center).Background(t.Selection).Children(func() {
				ui.Text(c, l10n.T("空间不足，新增历史已暂停。收藏、备注和置顶内容会保留。")).FontSize(12).MaxLines(2).Grow(1)
				if ui.Button(c, l10n.T("清理空间")).Clicked() {
					a.openCleanup()
				}
			})
		}
		ui.Row(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
			ui.Row(c).Grow(1).Basis(0).FillHeight().MinWidth(0).Padding(12, 14, 14, 20).Gap(14).Children(func() {
				a.historyList(c)
				a.historyPreview(c)
			})
			a.entryActions(c, a.selected >= 0 && a.selected < len(a.items))
		})
		a.historyFooter(c)
		a.noteView(c)
		a.cleanupView(c)
		a.confirmationView(c)
	})
	if !a.noteOpen && !a.cleanupOpen && !a.confirmOpen && c.Shortcut(0, ui.KeyEscape) {
		if a.win != nil {
			a.win.Hide()
		}
	}
	if !c.FocusTakesText() && c.Shortcut(0, ui.KeyDelete) && a.selected >= 0 && a.selected < len(a.items) {
		a.deleteEntry(a.items[a.selected])
	}
}

func (a *Controller) historyHeader(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	stackCollections := width < 960 && strings.HasPrefix(l10n.Language(), "en")
	ui.Row(c).Padding(16, 20, 12, 20).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Gap(9).Shrink(0).AlignItems(ui.Center).Children(func() {
			uikit.BrandIcon(c, 28)
			ui.Text(c, "GrabVault").FontSize(18).FontWeight(700).LetterSpacing(-.3)
		})
		if !stackCollections {
			a.historyCollections(c)
		}
		ui.Spacer(c)
		ui.Row(c).Gap(6).Shrink(0).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, l10n.T("区域截图")).Height(30).PaddingX(10).FontSize(12).Disabled(a.config.Store == nil || a.config.CaptureActive()).Clicked() {
				a.config.Capture(false)
			}
			if ui.Button(c, l10n.T("全屏截图")).Height(30).PaddingX(10).FontSize(12).Disabled(a.config.Store == nil || a.config.CaptureActive()).Clicked() {
				a.config.Capture(true)
			}
			if ui.Button(c, l10n.T("设置")).Height(30).PaddingX(10).FontSize(12).Disabled(a.config.Store == nil).Clicked() {
				a.config.ShowSettings()
			}
			if uikit.IconAction(c.Key("cleanup"), uikit.CleanIcon, "按月份清理", false, false).Size(30, 30).Padding(6).Disabled(a.config.Store == nil).Clicked() {
				a.openCleanup()
			}
		})
	})
	if stackCollections {
		ui.Row(c).Padding(0, 20, 8, 20).Children(func() { a.historyCollections(c) })
	}
	ui.Row(c).Padding(0, 20).Gap(12).AlignItems(ui.Center).Children(func() {
		search := ui.SearchField(c.Key("search"), &a.query).Label(l10n.T("搜索历史")).Placeholder(l10n.T("搜索内容、备注或日期…")).
			Height(36).Grow(1).Basis(0).MinWidth(180).Radius(10).Background(t.Surface).Bind(&a.search)
		if search.Changed() {
			a.reload(true)
		}
		a.historyFilters(c)
	})
}

func (a *Controller) historyList(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	historyPane(c, ui.Column(c.Key("history-list-pane")).Label(l10n.T("历史列表面板")).Width(min(float32(340), max(float32(260), width*.34))).Shrink(0).FillHeight().MinHeight(0)).Children(func() {
		if a.pageStart > 0 && ui.Button(c, l10n.T("向前加载 100 条")).Margin(6).FillWidth().Disabled(a.loading).Clicked() {
			a.loadHistoryPage(-1)
		}
		a.list.Selected = &a.selected
		a.list.Key = func(i int) any { return a.items[i].ID }
		a.list.Label = func(i int) string { return a.items[i].Name }
		a.list.SelectionColor, a.list.SelectionTextColor = t.Accent.Alpha(.12), t.Text
		a.list.NearEnd = 5
		a.list.EndReached = func(int) { a.loadHistoryPage(1) }
		list := ui.List(c.Key("history"), &a.list, len(a.items), func(i int) {
			a.historyRecord(c, i)
		}).Grow(1).MinHeight(0).Padding(6, 18, 6, 6).Gap(2).
			ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 12, ThumbWidth: 4}).KeepScrollbars(true).Children(func() {
			if len(a.items) != 0 {
				return
			}
			message := "复制一段文字或图片\n它会出现在这里"
			if a.query != "" || (a.filter != "" && a.filter != "全部") || (a.collection != "" && a.collection != "全部记录") {
				message = "没有匹配的记录"
			}
			ui.Column(c).FillWidth().Padding(44, 16).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, uikit.CopyIcon).FontSize(28).TextColor(t.TextMuted.Alpha(.5))
				ui.Text(c, l10n.T(message)).FontSize(13).TextColor(t.TextMuted)
			})
		})
		if list.Submitted() && a.selected >= 0 && a.selected < len(a.items) {
			a.copyEntry(a.items[a.selected])
		}
		ui.Divider(c)
		a.historyPagingFooter(c)
	})
}

func (a *Controller) historyRecord(c *ui.Context, i int) {
	t, e := c.Theme(), a.items[i]
	ordinal := strconv.Itoa(a.pageStart + i + 1)
	ui.Row(c.Key(e.ID)).Height(58).Padding(8, 10).Gap(10).FillWidth().Label(l10n.T("历史记录 ") + ordinal).AlignItems(ui.Center).Children(func() {
		categoryBadge(c, e, 30)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(5).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, e.Name).SingleLine().FontSize(13).FontWeight(550).Grow(1).MinWidth(0)
				if e.Favorite {
					ui.Icon(c, uikit.StarFilledIcon).FontSize(11).Tooltip(l10n.T("已收藏")).TextColor(ui.RGB(211, 153, 44))
				}
				if e.Pinned {
					ui.Icon(c, uikit.PinIcon).FontSize(11).Tooltip(l10n.T("已置顶")).TextColor(t.TextMuted)
				}
				if e.Note != "" {
					ui.Icon(c, uikit.NoteIcon).FontSize(11).Tooltip(l10n.T("备注：") + uikit.ShortText(e.Note, 100)).TextColor(t.TextMuted)
				}
			})
			ui.Row(c).Gap(8).FillWidth().AlignItems(ui.Center).Children(func() {
				meta := l10n.T(categoryLabel(e)) + " · " + e.Used.Format("01-02 15:04")
				if e.Kind != history.Files {
					meta += " · " + uikit.FormatBytes(e.Bytes)
				}
				ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).SingleLine().Grow(1).MinWidth(0)
				ui.Text(c, ordinal).FontSize(10).TextColor(t.TextMuted).Shrink(0).Label(l10n.T("记录序号 ") + ordinal)
			})
		})
	})
}

func (a *Controller) historyPreview(c *ui.Context) {
	t := c.Theme()
	historyPane(c, ui.Column(c.Key("history-preview-pane")).Label(l10n.T("内容预览面板")).Grow(1).Basis(0).FillHeight().MinHeight(0).MinWidth(0)).Children(func() {
		if a.selected < 0 || a.selected >= len(a.items) {
			ui.Column(c).Fill().Center().Gap(12).Children(func() {
				ui.Icon(c, historyTextIcon).FontSize(32).TextColor(t.TextMuted.Alpha(.4))
				ui.Text(c, l10n.T("选择一条记录查看内容")).FontSize(13).TextColor(t.TextMuted)
			})
			return
		}
		e := a.items[a.selected]
		if e.ID != a.previewID {
			a.loadPreview(e)
		}
		ui.Row(c).Padding(14, 16).Gap(10).AlignItems(ui.Center).Children(func() {
			categoryBadge(c, e, 28)
			ui.Text(c, l10n.T(categoryLabel(e))).FontSize(13).FontWeight(650).Shrink(0)
			detail := uikit.FormatBytes(e.Bytes)
			if e.Kind == history.Files {
				detail = "读取中…"
				if a.previewFiles != nil {
					detail = fmt.Sprintf("%d 项", len(a.previewFiles))
				}
			}
			ui.Text(c, l10n.T(detail)).FontSize(11).TextColor(t.TextMuted).Shrink(0)
			ui.Spacer(c)
			ui.Text(c, l10n.T("内容预览")).FontSize(11).TextColor(t.TextMuted).SingleLine().Shrink(0)
		})
		ui.Divider(c)
		ui.Column(c).Padding(16, 18, 12, 18).Gap(6).FillWidth().Children(func() {
			if a.previewCode == nil {
				ui.Text(c, e.Name).FontSize(15).FontWeight(600).MaxLines(2)
			}
			ui.Text(c, e.Created.Format("2006-01-02 15:04:05")).FontSize(11).TextColor(t.TextMuted)
		})
		if e.Note != "" {
			ui.Row(c).Gap(8).Padding(10).Margin(0, 16, 10, 16).Radius(8).Background(t.Accent.Alpha(.08)).Children(func() {
				ui.Icon(c, uikit.NoteIcon).FontSize(14).TextColor(t.Accent).Shrink(0)
				ui.Text(c, uikit.ShortText(e.Note, 160)).MaxLines(2).FontSize(12).Grow(1).MinWidth(0)
			})
		}
		if a.previewCode != nil {
			a.codePreviewView(c)
		} else if e.Kind == history.Files && a.previewFiles != nil && !a.previewError {
			a.filesPreviewView(c)
		} else if e.Kind == history.Image && a.previewImage != nil {
			ui.Image(c, a.previewImage).Grow(1).FillWidth().MinHeight(0).Margin(0, 16, 16, 16).Fit(ui.Contain)
		} else {
			preview := a.previewText
			if a.previewLoading || a.previewError {
				preview = l10n.T(preview)
			}
			text := ui.TextArea(c.Key(e.ID), &preview).ReadOnly(true).Label(l10n.T("记录内容预览")).FontSize(historyBodyFontSize).
				Grow(1).FillWidth().MinHeight(0).Padding(4, 18, 18, 18).Background(t.Surface).Border(0, t.Border).Radius(0, 0, 14, 14)
			if e.Category == history.Code {
				text.Font("monospace")
			}
			if a.previewTruncated {
				ui.Text(c, l10n.T("预览已截断，复制会保留完整内容")).FontSize(11).TextColor(t.TextMuted).Padding(8, 18).MaxLines(2)
			}
		}
	})
}

func (a *Controller) historyFooter(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Padding(0, 20, 12, 20).Gap(10).AlignItems(ui.Center).Children(func() {
		state, color := "记录中", t.Success
		if a.config.Paused() {
			state, color = "已暂停", t.Warning
		}
		button := ui.ButtonBase(c.Key("recording-state")).Label(l10n.T(state)).Tooltip(l10n.T("点击切换记录状态")).Height(28).PaddingX(8).Radius(7).Cursor(ui.CursorPointer).Disabled(a.config.Store == nil)
		if button.Hovered() {
			button.Background(t.SurfaceHover)
		}
		button.Row().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(color)
			ui.Text(c, l10n.T(state)).FontSize(11).TextColor(t.TextMuted)
		})
		if button.Clicked() {
			a.config.TogglePause()
		}
		ui.Text(c, l10n.T(a.status)).FontSize(11).MaxLines(2).TextColor(t.TextMuted).Grow(1).MinWidth(0)
		width, _ := c.Size()
		if width >= 960 {
			ui.Text(c, l10n.T("↑ ↓ 选择   ·   双击复制   ·   Esc 关闭")).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		ui.Text(c, uikit.FormatBytes(a.usage)+" / "+uikit.FormatBytes(a.settings().Limit)).FontSize(11).TextColor(t.TextMuted).Shrink(0)
	})
}
