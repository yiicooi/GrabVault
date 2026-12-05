package historyui

import (
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

func (a *Controller) editNote(e history.Entry) {
	a.noteEntry = e
	a.noteDraft = e.Note
	a.noteOpen = true
}

func (a *Controller) noteView(c *ui.Context) {
	ui.Modal(c, &a.noteOpen, func() {
		ui.Column(c).Width(440).MaxWidthPercent(100).Gap(12).Children(func() {
			ui.Text(c, l10n.T("内容备注")).FontSize(20).Bold()
			ui.Text(c, uikit.ShortText(a.noteEntry.Name, 70)).MaxLines(2).TextColor(c.Theme().TextMuted)
			ui.TextArea(c.Key("note-editor"), &a.noteDraft).Label(l10n.T("备注内容")).Placeholder(l10n.T("添加用途、来源或提醒…")).MaxLength(4000).Height(140).FillWidth().AutoFocus().Disabled(a.noteSaving)
			ui.Text(c, l10n.T("有备注的记录不会被批量清理；清空备注可解除这项保护。")).FontSize(12).MaxLines(2).TextColor(c.Theme().TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, l10n.T("取消备注")).Disabled(a.noteSaving).Clicked() {
					a.noteOpen = false
				}
				if ui.PrimaryButton(c, l10n.T("保存备注")).Disabled(a.noteSaving).Clicked() {
					a.saveNote()
				}
			})
		})
	})
}

func (a *Controller) saveNote() {
	if a.noteSaving {
		return
	}
	a.noteSaving = true
	id, note := a.noteEntry.ID, a.noteDraft
	a.task(func() {
		err := a.config.Store.SetNote(a.config.Context, id, note)
		a.update(func() {
			a.noteSaving = false
			if err != nil {
				a.report(err)
				return
			}
			a.noteOpen = false
			a.notice("备注已保存", false)
			a.reload(true)
		})
	})
}
