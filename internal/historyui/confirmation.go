package historyui

import (
	"github.com/egoist/mygo/ui"
	"grabvault/internal/uikit"

	"grabvault/internal/l10n"
)

// confirmation captures the target when the action is requested, so changing
// list selection while the alert opens cannot redirect a destructive action.
type confirmation struct {
	title, detail, action string
	run                   func()
}

func (a *Controller) ask(title, detail, action string, run func()) {
	defer a.state.Refresh()
	if a.confirmOpen {
		return
	}
	a.confirmation = &confirmation{title: title, detail: detail, action: action, run: run}
	a.confirmOpen = true
}

func (a *Controller) confirmationView() {
	uikit.Dynamic(&a.state, func() *confirmation { return a.confirmation }, func() {
		if a.confirmation == nil {
			return
		}
		request := a.confirmation
		ui.AlertDialog(uikit.Bind(&a.state, &a.confirmOpen), l10n.T(request.title), l10n.T(request.detail),
			ui.AlertButton{Label: l10n.T(request.action), Destructive: true, OnClick: func() { a.confirmOpen = false; a.confirmation = nil; request.run(); a.state.Refresh() }},
			ui.AlertButton{Label: l10n.T("取消"), OnClick: func() { a.confirmOpen = false; a.confirmation = nil; a.state.Refresh() }})
	})
}
