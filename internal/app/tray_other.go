//go:build !windows

package app

func nativeTrayRegistered() (bool, error) { return true, nil }
func (a *App) watchTray()                 {}
