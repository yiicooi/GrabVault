package uikit

import "github.com/egoist/mygo/ui"

// Input helpers commit user edits before application OnChange handlers run.
func TextInput(state *State, value *string) *ui.TextInputElement {
	signal := Bind(state, value)
	return ui.TextInput(signal).OnChange(func() { *value = signal.Peek(); state.Refresh() })
}
func SearchField(state *State, value *string) *ui.TextInputElement {
	signal := Bind(state, value)
	return ui.SearchField(signal).OnChange(func() { *value = signal.Peek(); state.Refresh() })
}
func TextArea(state *State, value *string) *ui.TextAreaElement {
	signal := Bind(state, value)
	return ui.TextArea(signal).OnChange(func() { *value = signal.Peek(); state.Refresh() })
}
func TextAreaBase(state *State, value *string) *ui.TextAreaElement {
	signal := Bind(state, value)
	return ui.TextAreaBase(signal).OnChange(func() { *value = signal.Peek(); state.Refresh() })
}
func Checkbox(state *State, value *bool, label string) ui.Element {
	signal := Bind(state, value)
	return ui.Checkbox(signal, label).OnChange(func() { *value = signal.Peek(); state.Refresh() })
}
func Select(state *State, value *string, options []string) ui.Element {
	signal := Bind(state, value)
	return ui.Select(signal, options).OnChange(func() { *value = signal.Peek(); state.Refresh() })
}
