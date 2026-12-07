package historyui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

func (a *Controller) editNote(e history.Entry) {
	defer a.state.Refresh()
	a.noteEntry = e
	a.noteDraft = e.Note
	a.noteOpen = true
}

func (a *Controller) noteView() {
	ui.Dialog(uikit.Bind(&a.state, &a.noteOpen), func(panel ui.Element) {
		panel.Style(s.Padding(20), s.Background(s.Palette.Surface), s.Radius(12)).Children(func() {
			ui.Column().Style(s.Width(440), s.MaxWidth(s.Percent(100)), s.Gap(12)).Children(func() {
				ui.Text(l10n.T("内容备注")).Style(s.FontSize(20), s.FontWeight(s.Bold))
				ui.Text(uikit.ShortText(a.noteEntry.Name, 70)).Style(s.MaxLines(2), s.TextColor(s.Palette.TextMuted))
				uikit.TextArea(&a.state, &a.noteDraft).Placeholder(l10n.T("添加用途、来源或提醒…")).MaxLength(4000).Key("note-editor").Label(l10n.T("备注内容")).Style(s.Height(140), s.Width(s.Fill)).AutoFocus().Disabled(func() bool {
					a.state.Track()
					return a.noteSaving
				})
				ui.Text(l10n.T("有备注的记录不会被批量清理；清空备注可解除这项保护。")).Style(s.FontSize(12), s.MaxLines(2), s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
					ui.Button(l10n.T("取消备注")).Disabled(func() bool {
						a.state.Track()
						return a.noteSaving
					}).OnClick(func() {
						defer a.state.Refresh()
						a.noteOpen = false
					})
					ui.PrimaryButton(l10n.T("保存备注")).Disabled(func() bool {
						a.state.Track()
						return a.noteSaving
					}).OnClick(func() {
						defer a.state.Refresh()
						a.saveNote()
					})
				})
			})
		})
	})
}

func (a *Controller) saveNote() {
	defer a.state.Refresh()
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
