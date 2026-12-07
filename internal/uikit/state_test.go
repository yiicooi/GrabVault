package uikit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestControllerRefreshPreservesInputCaret(t *testing.T) {
	var state State
	draft, status := "", "waiting"
	builds := 0
	tt := ui.NewTester(func() {
		state.Mount()
		ui.Column().Children(func() {
			builds++
			TextInput(&state, &draft).Label("draft").OnChange(func() {
				if draft == "" {
					t.Fatal("OnChange ran before the controller received the edit")
				}
			})
			ui.Text(func() string { state.Track(); return status })
		})
	}, 400, 200)
	if err := tt.Click("draft"); err != nil {
		t.Fatal(err)
	}
	tt.Type("ab")
	tt.Key(0, ui.KeyLeft)
	// Simulate an asynchronous result posted back to the UI thread.
	status = "finished"
	state.Refresh()
	tt.Frame()
	tt.Type("X")
	if draft != "aXb" || !tt.Focused("draft") || !tt.HasText("finished") || builds != 1 {
		t.Fatalf("refresh lost retained input state: draft=%q focused=%t builds=%d", draft, tt.Focused("draft"), builds)
	}
	// An application write also reaches the mounted control.
	draft = "server"
	state.Refresh()
	tt.Frame()
	tt.Key(0, ui.KeyEnd)
	tt.Type("!")
	if draft != "server!" {
		t.Fatalf("application write did not reach the input: %q", draft)
	}
	if writes := tt.OwnedWrites(); len(writes) > 0 {
		t.Fatalf("signal writes during view evaluation: %v", writes)
	}
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Fatalf("untracked input bindings: %v", reads)
	}
}
