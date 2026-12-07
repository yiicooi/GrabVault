package settings

// changeAppearance updates every window before starting disk I/O. Writes are
// serialized; choices made during a write are coalesced into the latest pair.
func (a *Controller) changeAppearance() {
	defer a.state.Refresh()
	a.appearanceRevision++
	a.status = ""
	a.config.PreviewAppearance(a.draft)
	if !a.appearanceSaving {
		a.persistAppearance()
	}
}

func (a *Controller) persistAppearance() {
	defer a.state.Refresh()
	if a.config.Store == nil {
		return
	}
	current := a.config.Current()
	next := current
	next.Theme, next.Language = a.draft.Theme, a.draft.Language
	if next.Theme == current.Theme && next.Language == current.Language {
		return
	}
	revision := a.appearanceRevision
	a.appearanceSaving = true
	a.config.Task(func() {
		err := a.config.Store.SaveSettings(a.config.Context, next)
		a.config.Update(func() {
			defer a.state.Refresh()
			a.appearanceSaving = false
			if err == nil {
				a.config.AppearanceSaved(next)
			}
			if revision != a.appearanceRevision {
				// A completed write must never replace a newer live preview.
				a.persistAppearance()
			} else if err != nil {
				saved := a.config.Current()
				a.draft.Theme, a.draft.Language = saved.Theme, saved.Language
				a.config.PreviewAppearance(saved)
				a.report(err)
			} else {
				a.draft.Theme, a.draft.Language = next.Theme, next.Language
				a.status = "外观设置已保存"
			}
			a.invalidate()
		})
	})
}
