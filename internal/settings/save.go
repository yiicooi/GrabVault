package settings

import (
	"errors"
	"strconv"
	"strings"
)

func (a *Controller) save() {
	defer a.state.Refresh()
	if a.Busy() || a.recording != "" {
		return
	}
	n, err := strconv.ParseInt(strings.TrimSpace(a.limitInput), 10, 64)
	if err != nil || n < 1 || n > 50000 {
		a.notice("容量请输入 1 到 50000 MB", false)
		a.invalidate()
		return
	}
	next := a.draft
	months, monthsErr := strconv.Atoi(strings.TrimSpace(a.settingsMonths))
	if monthsErr != nil || months < 1 || months > 120 {
		a.notice("保留月份请输入 1 到 120", false)
		a.invalidate()
		return
	}
	next.KeepMonths = months
	next.HistoryShortcut = strings.TrimSpace(next.HistoryShortcut)
	next.CaptureShortcut = strings.TrimSpace(next.CaptureShortcut)
	next.Limit = n * 1_000_000
	old := a.config.Current()
	if err = a.config.RegisterShortcuts(next); err != nil {
		restore := a.config.RegisterShortcuts(old)
		a.report(errors.Join(err, restore))
		a.invalidate()
		return
	}
	a.saving = true
	a.config.Task(func() {
		err := a.config.Store.SaveSettings(a.config.Context, next)
		a.config.Update(func() {
			defer a.state.Refresh()
			a.saving = false
			if err != nil {
				a.report(errors.Join(err, a.config.RegisterShortcuts(old)))
			} else {
				a.config.Changed(next)
				a.notice("设置已保存", false)
			}
			if a.win != nil && !a.win.IsDestroyed() {
				a.invalidate()
			}
		})
	})
}
