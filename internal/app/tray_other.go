//go:build !windows

package app

func nativeTrayRegistered() (bool, error) { return true, nil }
func (a *App) watchTray()                 {}
func (a *App) registerNativeTray() error  { return nil }
func (a *App) releaseNativeTrayIcon()     {}
