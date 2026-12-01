//go:build windows && integration

package historyui

import (
	"context"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

var waitWindows = testutil.WaitWindows
var testApp *nativeHost

type nativeHost struct {
	*Controller
	ctx context.Context
}

func (a *nativeHost) show() { a.win.Show(); a.win.Focus(); a.Reload() }
func TestMain(m *testing.M) {
	testutil.RunDesktop(m, func(d *testutil.Desktop) {
		_, err := d.Store.Add(d.Context, history.Content{Kind: history.Text, Data: []byte("原生历史操作测试")})
		if err != nil {
			panic(err)
		}
		a := &nativeHost{Controller: New(Config{Context: d.Context, Store: d.Store, Clipboard: d.Clipboard, Task: d.Task, Update: d.Update}), ctx: d.Context}
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "GrabVault history host", Width: 1000, Height: 680, Hidden: true, Content: ui.View(a.View)})
		a.show()
		testApp = a
	})
}
