//go:build !windows

package shortcut

import "errors"

const MouseSupported = false

type Mouse struct{ Post func(func()) }

func (*Mouse) Configure(bindings []MouseBinding) error {
	if len(bindings) > 0 {
		return errors.New("鼠标全局快捷键当前仅支持 Windows")
	}
	return nil
}
func (*Mouse) Close() {}
