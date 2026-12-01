package app

import (
	"errors"

	"grabvault/internal/history"
)

func (a *App) clipboardChanged(entry history.Entry, err error) {
	a.update(func() {
		if errors.Is(err, history.ErrCapacity) {
			a.historyView.SetCapacityBlocked(true)
		} else if err == nil {
			a.historyView.SetCapacityBlocked(false)
		}
		if err != nil && !errors.Is(err, history.ErrEmpty) {
			a.report(err)
		}
		if err == nil {
			a.historyView.Copied(entry.ID)
		} else {
			a.historyView.Reload()
		}
	})
}
