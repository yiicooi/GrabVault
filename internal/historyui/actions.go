package historyui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

func (a *Controller) copyEntry(e history.Entry) {
	a.task(func() {
		c, err := a.config.Store.Read(a.config.Context, e.ID)
		if err == nil {
			err = a.config.Clipboard.Write(a.config.Context, c)
		}
		if err == nil {
			err = a.config.Store.Touch(a.config.Context, e.ID)
		}
		a.update(func() {
			if err != nil {
				a.report(err)
				return
			}
			a.notice("已复制，按 Ctrl+V 粘贴", false)
			if a.win != nil && !a.win.IsDestroyed() {
				a.win.Hide()
			}
			a.copiedEntry(e.ID)
		})
	})
}

func (a *Controller) pinEntry(e history.Entry) {
	a.task(func() {
		err := a.config.Store.Pin(a.config.Context, e.ID, !e.Pinned)
		a.update(func() { a.report(err); a.reload(true) })
	})
}

func (a *Controller) deleteEntry(e history.Entry) {
	defer a.state.Refresh()
	detail := l10n.T("删除后无法恢复。") + "\n“" + uikit.ShortText(e.Name, 70) + "”"
	if e.Pinned || e.Favorite || e.Note != "" {
		detail += "\n" + l10n.T("这条记录含有置顶、收藏或备注标记，仍要删除吗？")
	}
	a.ask("删除这条记录？", detail, "确认删除", func() {
		a.task(func() {
			err := a.config.Store.Delete(a.config.Context, e.ID)
			a.update(func() {
				if err != nil {
					a.report(err)
					return
				}
				a.previewID = 0
				a.capacityBlocked = false
				a.notice("记录已删除", false)
				a.reload(true)
			})
		})
	})
}

func (a *Controller) favoriteEntry(e history.Entry) {
	a.task(func() {
		err := a.config.Store.Favorite(a.config.Context, e.ID, !e.Favorite)
		a.update(func() { a.report(err); a.reload(true) })
	})
}

func (a *Controller) entryActions() {
	ui.Dynamic(func() {
		a.state.Track()
		eValid := a.selected >= 0 && a.selected < len(a.items)
		var eIndex = a.selected
		ui.Column().Style(s.Width(62), s.Height(s.Fill), s.Padding(14, 12), s.Gap(10), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).FocusGroup(ui.Vertical).Children(func() {

			uikit.IconAction(uikit.CopyIcon, "复制内容", false, true).Disabled(func() bool {
				a.state.Track()
				return !eValid
			}).OnClick(func() {
				defer a.state.Refresh()
				a.copyEntry(a.items[eIndex])
			})

			var favorite, pinned, noted bool
			if eValid {
				e := a.items[eIndex]
				favorite, pinned, noted = e.Favorite, e.Pinned, e.Note != ""
			}
			star, label := uikit.StarIcon, "收藏"
			if favorite {
				star, label = uikit.StarFilledIcon, "取消收藏"
			}

			uikit.IconAction(star, label, favorite, false).Disabled(func() bool {
				a.state.Track()
				return !eValid
			}).OnClick(func() {
				defer a.state.Refresh()
				a.favoriteEntry(a.items[eIndex])
			})

			label = "置顶"
			if pinned {
				label = "取消置顶"
			}

			uikit.IconAction(uikit.PinIcon, label, pinned, false).Disabled(func() bool {
				a.state.Track()
				return !eValid
			}).OnClick(func() {
				defer a.state.Refresh()
				a.pinEntry(a.items[eIndex])
			})

			label = "添加备注"
			if noted {
				label = "编辑备注"
			}

			uikit.IconAction(uikit.NoteIcon, label, noted, false).Disabled(func() bool {
				a.state.Track()
				return !eValid
			}).OnClick(func() {
				defer a.state.Refresh()
				a.editNote(a.items[eIndex])
			})

			ui.Spacer()

			uikit.IconAction(uikit.TrashIcon, "删除记录", false, false).Style(s.TextColor(s.Palette.Danger)).Disabled(func() bool {
				a.state.Track()
				return !eValid
			}).OnClick(func() {
				defer a.state.Refresh()
				a.deleteEntry(a.items[eIndex])
			})

		})

	})
}
