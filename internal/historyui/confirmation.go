package historyui

import (
	"github.com/egoist/mygo/ui"

	"grabvault/internal/l10n"
)

// confirmation captures the target when the action is requested, so changing
// list selection while the alert opens cannot redirect a destructive action.
type confirmation struct {
	title, detail, action string
	run                   func()
}

func (a *Controller) ask(title, detail, action string, run func()) {
	if a.confirmOpen {
		return
	}
	a.confirmation = &confirmation{title: title, detail: detail, action: action, run: run}
	a.confirmOpen = true
}

func (a *Controller) confirmationView(c *ui.Context) {
	if a.confirmation == nil {
		return
	}
	request := a.confirmation
	// Cancel is the default; Enter and Escape cannot accidentally delete data.
	choice := ui.AlertDialog(c, &a.confirmOpen, l10n.T(request.title), l10n.T(request.detail), l10n.T(request.action), l10n.T("取消"))
	if choice == 0 {
		a.confirmation = nil
		request.run()
	} else if !a.confirmOpen {
		a.confirmation = nil
	}
}
