package historyui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

const historyBodyFontSize = 14

func (a *Controller) view() {
	a.state.Mount()
	c0 := ui.Current()
	uikit.Dynamic(&a.state, func() string { return strconv.FormatBool(c0.Theme().Dark) + "|" + l10n.Language() }, func() {
		c := ui.Current()
		if a.win != nil && a.win.IsDestroyed() {
			return
		}
		t := historyLightTheme
		if c.Theme().Dark {
			t = historyDarkTheme
		}
		ui.Themed(t).Style(s.Direction(s.Vertical), s.Width(s.Fill), s.Height(s.Fill), s.Background(t.Background)).Children(func() {
			a.historyHeader()
			ui.Show(func() bool { a.state.Track(); return a.capacityBlocked }, func() {
				ui.Row().Style(s.Padding(10, 20), s.Gap(10), s.Align(s.Center), s.Background(t.Selection)).Children(func() {
					ui.Text(l10n.T("空间不足，新增历史已暂停。收藏、备注和置顶内容会保留。")).Style(s.FontSize(12), s.MaxLines(2), s.Grow(1))
					ui.Button(l10n.T("清理空间")).OnClick(func() {
						defer a.state.Refresh()
						a.openCleanup()
					})
				})
			})
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Row().Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.MinWidth(0), s.Padding(12, 14, 14, 20), s.Gap(14)).Children(func() {
					a.historyList()
					a.historyPreview()
				})
				a.entryActions()
			})
			a.historyFooter()
			a.noteView()
			a.cleanupView()
			a.confirmationView()
		})
		ui.Shortcut(0, ui.KeyEscape, func() {
			if !a.noteOpen && !a.cleanupOpen && !a.confirmOpen && a.win != nil {
				a.win.Hide()
			}
		})
		ui.Shortcut(0, ui.KeyDelete, func() {
			if !c.FocusTakesText() && a.selected >= 0 && a.selected < len(a.items) {
				a.deleteEntry(a.items[a.selected])
				a.state.Refresh()
			}
		})

	})
}

func (a *Controller) historyHeader() {
	c0 := ui.Current()
	ui.DynamicOn(func() bool { return c0.Size().Get().Width < 960 }, func(_ bool) {
		c := ui.Current()
		size := c.Size().Peek()
		width, _ := size.Width, size.Height
		stackCollections := width < 960 && strings.HasPrefix(l10n.Language(), "en")
		ui.Row().Style(s.Padding(16, 20, 12, 20), s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(9), s.NoShrink(true), s.Align(s.Center)).Children(func() {
				uikit.BrandIcon(28)
				ui.Text("GrabVault").Style(s.FontSize(18), s.FontWeight(700), s.LetterSpacing(-.3))
			})
			if !stackCollections {
				a.historyCollections()
			}
			ui.Spacer()
			ui.Row().Style(s.Gap(6), s.NoShrink(true), s.Align(s.Center)).Children(func() {
				ui.Button(l10n.T("区域截图")).Style(s.Height(30), s.Padding(0, 10, 0, 10), s.FontSize(12)).Disabled(func() bool {
					a.state.Track()
					return a.config.Store == nil || a.config.CaptureActive()
				}).OnClick(func() {
					defer a.state.Refresh()
					a.config.Capture(false)
				})
				ui.Button(l10n.T("全屏截图")).Style(s.Height(30), s.Padding(0, 10, 0, 10), s.FontSize(12)).Disabled(func() bool {
					a.state.Track()
					return a.config.Store == nil || a.config.CaptureActive()
				}).OnClick(func() {
					defer a.state.Refresh()
					a.config.Capture(true)
				})
				ui.Button(l10n.T("设置")).Style(s.Height(30), s.Padding(0, 10, 0, 10), s.FontSize(12)).Disabled(func() bool {
					a.state.Track()
					return a.config.Store == nil
				}).OnClick(func() {
					defer a.state.Refresh()
					a.config.ShowSettings()
				})

				uikit.IconAction(uikit.CleanIcon, "按月份清理", false, false).Style(s.Width(30), s.Height(30)).Style(s.Padding(6)).Disabled(func() bool {
					a.state.Track()
					return a.config.Store == nil
				}).OnClick(func() {
					defer a.state.Refresh()
					a.openCleanup()
				})

			})
		})
		if stackCollections {
			ui.Row().Style(s.Padding(0, 20, 8, 20)).Children(func() { a.historyCollections() })
		}
		ui.Row().Style(s.Padding(0, 20), s.Gap(12), s.Align(s.Center)).Children(func() {
			search := uikit.SearchField(&a.state, &a.query).Placeholder(l10n.T("搜索内容、备注或日期…")).Key("search").Label(l10n.T("搜索历史")).
				Style(s.Height(36), s.Grow(1), s.Basis(0), s.MinWidth(180), s.Radius(10), s.Background(s.Palette.Surface)).Ref(&a.search)

			search.OnChange(func() {
				defer a.state.Refresh()
				a.reload(true)
			})

			a.historyFilters()
		})

	})
}

func (a *Controller) historyList() {
	c := ui.Current()
	historyPane(ui.Column().Key("history-list-pane").Label(l10n.T("历史列表面板")).Style(s.Width(func() s.Length { return s.Px(min(float32(340), max(float32(260), c.Size().Get().Width*.34))) }), s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0))).Children(func() {
		ui.Show(func() bool { a.state.Track(); return a.pageStart > 0 }, func() {
			ui.Button(l10n.T("向前加载 100 条")).Style(s.Margin(6), s.Width(s.Fill)).Disabled(func() bool { a.state.Track(); return a.loading }).OnClick(func() { defer a.state.Refresh(); a.loadHistoryPage(-1); a.state.Refresh() })
		})
		chosen := ui.NewSignal(int64(0))
		ui.Watch(func() int64 {
			a.state.Track()
			if entry, ok := a.SelectedEntry(); ok {
				return entry.ID
			}
			return 0
		}, func(id, _ int64) { chosen.Set(id) })
		ui.Watch(chosen.Get, func(id, _ int64) {
			for i, item := range a.items {
				if item.ID == id {
					changed := a.selected != i
					a.selected = i
					if a.previewID != id && a.config.Store != nil {
						a.loadPreview(item)
					}
					if changed {
						a.state.Refresh()
					}
					break
				}
			}
		})
		a.list = ui.List(func() []history.Entry { a.state.Track(); return a.items }, func(e history.Entry) int64 { return e.ID }, func(e history.Entry, row ui.ListRow) {
			ui.DynamicOn(func() int { a.state.Track(); return a.pageStart + row.Index() }, func(ordinal int) { a.historyRecord(e, ordinal) })
		}).Select(chosen).RowLabel(func(e history.Entry) string { return e.Name }).RowHeight(60).NearEnd(5).EndReached(func(int) { a.loadHistoryPage(1); a.state.Refresh() }).OnActivate(func(e history.Entry) { a.copyEntry(e) }).SelectionColor(c.Theme().Accent.Alpha(.12)).SelectionTextColor(c.Theme().Text)
		if a.selected >= 0 {
			a.list.ScrollTo(a.selected, s.Start)
		}
		a.list.Key("history").Style(s.Grow(1), s.MinHeight(0), s.Padding(6, 18, 6, 6), s.Gap(2)).ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 12, ThumbWidth: 4}).KeepScrollbars(true)
		ui.Show(func() bool { a.state.Track(); return len(a.items) == 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(44, 16), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Icon(uikit.CopyIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted.Alpha(.5)))
				ui.Text(func() string {
					a.state.Track()
					if a.query != "" || a.filter != "" && a.filter != "全部" || a.collection != "" && a.collection != "全部记录" {
						return l10n.T("没有匹配的记录")
					}
					return l10n.T("复制一段文字或图片\n它会出现在这里")
				}).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			})
		})
		ui.Divider()
		a.historyPagingFooter()
	})
}

func (a *Controller) historyRecord(e history.Entry, i int) {
	ordinal := strconv.Itoa(i + 1)
	ui.Row().Key(e.ID).Style(s.Height(58), s.Padding(8, 10), s.Gap(10), s.Width(s.Fill), s.Align(s.Center)).Label(l10n.T("历史记录 ") + ordinal).Children(func() {
		categoryBadge(e, 30)
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Gap(5), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(e.Name).Style(s.SingleLine(true), s.FontSize(13), s.FontWeight(550), s.Grow(1), s.MinWidth(0))
				if e.Favorite {
					ui.Icon(uikit.StarFilledIcon).Style(s.FontSize(11), s.TextColor(s.RGB(211, 153, 44))).Tooltip(l10n.T("已收藏"))
				}
				if e.Pinned {
					ui.Icon(uikit.PinIcon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Tooltip(l10n.T("已置顶"))
				}
				if e.Note != "" {
					ui.Icon(uikit.NoteIcon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Tooltip(l10n.T("备注：") + uikit.ShortText(e.Note, 100))
				}
			})
			ui.Row().Style(s.Gap(8), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				meta := l10n.T(categoryLabel(e)) + " · " + e.Used.Format("01-02 15:04")
				if e.Kind != history.Files {
					meta += " · " + uikit.FormatBytes(e.Bytes)
				}
				ui.Text(meta).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				ui.Text(ordinal).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)).Label(l10n.T("记录序号 ") + ordinal)
			})
		})
	})
}

type previewViewState struct {
	entry                            history.Entry
	selected                         int
	version                          uint64
	id                               int64
	text                             string
	image                            *ui.Bitmap
	code                             *codePreview
	loading, failed, truncated, wrap bool
}

func (a *Controller) historyPreview() {
	uikit.Dynamic(&a.state, func() previewViewState {
		entry, _ := a.SelectedEntry()
		return previewViewState{entry: entry, selected: a.selected, version: a.previewVersion, id: a.previewID, text: a.previewText, image: a.previewImage, code: a.previewCode, loading: a.previewLoading, failed: a.previewError, truncated: a.previewTruncated, wrap: a.codeWrap}
	}, func() {
		historyPane(ui.Column().Key("history-preview-pane").Label(l10n.T("内容预览面板")).Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0))).Children(func() {
			if a.selected < 0 || a.selected >= len(a.items) {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
					ui.Icon(historyTextIcon).Style(s.FontSize(32), s.TextColor(s.Palette.TextMuted.Alpha(.4)))
					ui.Text(l10n.T("选择一条记录查看内容")).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			e := a.items[a.selected]

			ui.Row().Style(s.Padding(14, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
				categoryBadge(e, 28)
				ui.Text(l10n.T(categoryLabel(e))).Style(s.FontSize(13), s.FontWeight(650), s.NoShrink(true))
				detail := uikit.FormatBytes(e.Bytes)
				if e.Kind == history.Files {
					detail = "读取中…"
					if a.previewFiles != nil {
						detail = fmt.Sprintf("%d 项", len(a.previewFiles))
					}
				}
				ui.Text(l10n.T(detail)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Spacer()
				ui.Text(l10n.T("内容预览")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
			})
			ui.Divider()
			ui.Column().Style(s.Padding(16, 18, 12, 18), s.Gap(6), s.Width(s.Fill)).Children(func() {
				if a.previewCode == nil {
					ui.Text(e.Name).Style(s.FontSize(15), s.FontWeight(600), s.MaxLines(2))
				}
				ui.Text(e.Created.Format("2006-01-02 15:04:05")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
			if e.Note != "" {
				ui.Row().Style(s.Gap(8), s.Padding(10), s.Margin(0, 16, 10, 16), s.Radius(8), s.Background(s.Palette.Accent.Alpha(.08))).Children(func() {
					ui.Icon(uikit.NoteIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
					ui.Text(uikit.ShortText(e.Note, 160)).Style(s.MaxLines(2), s.FontSize(12), s.Grow(1), s.MinWidth(0))
				})
			}
			if a.previewCode != nil {
				a.codePreviewView()
			} else if e.Kind == history.Files && a.previewFiles != nil && !a.previewError {
				a.filesPreviewView()
			} else if e.Kind == history.Image && a.previewImage != nil {
				ui.Image(a.previewImage).Fit(ui.Contain).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Margin(0, 16, 16, 16))
			} else {
				preview := a.previewText
				if a.previewLoading || a.previewError {
					preview = l10n.T(preview)
				}
				text := uikit.TextArea(&a.state, &preview).Key(e.ID).ReadOnly(true).Label(l10n.T("记录内容预览")).Style(s.FontSize(historyBodyFontSize), s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(4, 18, 18, 18), s.Background(s.Palette.
					Surface), s.BorderWidth(0), s.BorderColor(s.Palette.
					Border), s.Radius(0, 0, 14, 14))
				if e.Category == history.Code {
					text.Style(s.Font("monospace"))
				}
				if a.previewTruncated {
					ui.Text(l10n.T("预览已截断，复制会保留完整内容")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(8, 18), s.MaxLines(2))
				}
			}
		})

	})
}

func (a *Controller) historyFooter() {
	ui.Dynamic(func() {
		a.state.Track()
		c := ui.Current()
		ui.Row().Style(s.Padding(0, 20, 12, 20), s.Gap(10), s.Align(s.Center)).Children(func() {
			state, color := "记录中", s.Palette.Success
			if a.config.Paused() {
				state, color = "已暂停", s.Palette.Warning
			}
			button := ui.ButtonBase().Key("recording-state").Label(l10n.T(state)).Tooltip(l10n.T("点击切换记录状态")).Style(s.Height(28), s.Padding(0, 8, 0, 8), s.Radius(7), s.Cursor(s.CursorPointer)).Disabled(func() bool {
				a.state.Track()
				return a.config.Store == nil
			})
			button.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
			button.Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6)).Style(s.Radius(3), s.Background(color))
				ui.Text(l10n.T(state)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
			button.OnClick(func() {
				defer a.state.Refresh()
				a.config.TogglePause()
			})
			ui.Text(l10n.T(a.status)).Style(s.FontSize(11), s.MaxLines(2), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
			size := c.Size().Peek()
			width, _ := size.Width, size.Height
			if width >= 960 {
				ui.Text(l10n.T("↑ ↓ 选择   ·   双击复制   ·   Esc 关闭")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			}
			ui.Text(uikit.FormatBytes(a.usage)+" / "+uikit.FormatBytes(a.settings().Limit)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		})

	})
}
