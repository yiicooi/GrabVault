package shortcut

import "testing"

func TestParseAndNormalize(t *testing.T) {
	for _, tc := range []struct {
		input, want string
		mouse       bool
	}{
		{" shift + control + v ", "Ctrl+Shift+V", false},
		{"Win+Alt+F12", "Alt+Super+F12", false},
		{"F24", "F24", false}, {"PrintScreen", "PrintScreen", false},
		{"MouseMiddle", "MouseMiddle", true}, {"Alt+MouseBack", "Alt+MouseBack", true},
		{"Ctrl+MouseForward", "Ctrl+MouseForward", true}, {"Shift+MouseRight", "Shift+MouseRight", true},
		{"Ctrl+Alt+MouseLeft", "Ctrl+Alt+MouseLeft", true}, {"Ctrl+Plus", "Ctrl+Plus", false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := Parse(tc.input)
			if err != nil || got.String() != tc.want || got.Mouse() != tc.mouse {
				t.Fatalf("Parse(%q) = %+v, %v", tc.input, got, err)
			}
			again, err := Parse(got.String())
			if err != nil || again != got {
				t.Fatal("canonical binding did not round-trip")
			}
		})
	}
}
func TestRejectIncompleteOrAmbiguousBindings(t *testing.T) {
	for _, input := range []string{"", "Ctrl", "Ctrl+", "Ctrl+Alt", "A", "1", "Space", "MouseLeft", "MouseRight", "Fn+K", "Ctrl+MouseUnknown", "Ctrl+F25", "Ctrl+A+B"} {
		if _, err := Parse(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}
func TestAliasesDetectSameBinding(t *testing.T) {
	a, _ := Parse("Ctrl+Shift+K")
	b, _ := Parse("shift+Control+k")
	if a != b {
		t.Fatal("equivalent bindings were different")
	}
}
