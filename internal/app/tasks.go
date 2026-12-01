package app

func (a *App) task(fn func()) {
	if a.ctx.Err() != nil {
		return
	}
	if a.runTask != nil {
		a.runTask(fn)
		return
	}
	a.wg.Add(1)
	go func() { defer a.wg.Done(); fn() }()
}

func (a *App) update(fn func()) {
	if a.dispatch == nil && a.runTask != nil {
		if a.ctx.Err() == nil {
			fn()
		}
		return
	}
	a.dispatch.Update(func() {
		if a.ctx.Err() == nil {
			fn()
			// The dispatcher may belong to a released surface. Resolve the
			// current history window only on the UI thread, after the update.
			if a.win != nil {
				a.win.Invalidate()
			}
		}
	})
}
