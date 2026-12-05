package app

import (
	"fmt"

	"github.com/egoist/mygo"

	"grabvault/internal/history"
	"grabvault/internal/shortcut"
)

func (a *App) registerShortcuts(s history.Settings) error {
	historyKey, err := shortcut.Parse(s.HistoryShortcut)
	if err != nil {
		return err
	}
	captureKey, err := shortcut.Parse(s.CaptureShortcut)
	if err != nil {
		return err
	}
	if historyKey == captureKey {
		return fmt.Errorf("请设置两个不同的快捷键")
	}
	mygo.GlobalShortcut.UnregisterAll()
	var mouse []shortcut.MouseBinding
	for _, entry := range []struct {
		key shortcut.Binding
		run func()
	}{{historyKey, a.show}, {captureKey, func() { a.capturer.Start(false, nil) }}} {
		run := entry.run
		callback := func() {
			if !a.shortcutRecording && !a.quitting {
				run()
			}
		}
		if entry.key.Mouse() {
			mouse = append(mouse, shortcut.MouseBinding{Binding: entry.key, Run: callback})
		} else if err := mygo.GlobalShortcut.Register(entry.key.String(), callback); err != nil {
			mygo.GlobalShortcut.UnregisterAll()
			return err
		}
	}
	a.mouseShortcuts.Post = func(run func()) { a.update(run) }
	return a.mouseShortcuts.Configure(mouse)
}
func (a *App) setShortcutRecording(active bool) {
	a.shortcutRecording = active
	if active || a.quitting {
		mygo.GlobalShortcut.UnregisterAll()
		a.mouseShortcuts.Close()
		return
	}
	if err := a.registerShortcuts(a.settings); err != nil {
		a.notice(err.Error(), true)
	}
}
