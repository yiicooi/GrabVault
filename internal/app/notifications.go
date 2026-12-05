package app

import (
	"errors"
	"time"

	"github.com/egoist/mygo"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
)

func (a *App) report(err error) {
	if err != nil {
		if errors.Is(err, history.ErrCapacity) {
			a.historyView.SetCapacityBlocked(true)
		}
		a.notice(err.Error(), true)
	}
}

func (a *App) notice(message string, warn bool) {
	a.historyView.SetStatus(message)
	if warn && a.win != nil && time.Since(a.lastWarning) > 10*time.Second {
		a.lastWarning = time.Now()
		_ = mygo.NewNotification(mygo.NotificationOptions{Title: "GrabVault", Body: l10n.T(message)}).Show()
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}
