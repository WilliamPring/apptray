package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	fynedesktop "fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"

	"workflow-orchestrator/internal/launcher"
	"workflow-orchestrator/internal/store"
)

// open builds the window on tab, and reports whether it has been closed.
func open(t *testing.T, tab launcher.Tab, query string) (*searchEntry, func() bool) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(func() { test.NewApp() })
	w := a.NewWindow("workflow-orchestrator")
	closed := false
	w.SetOnClosed(func() { closed = true })
	v := build(w, demoModel(store.Memory()), tab, query)
	return v.input, func() bool { return closed }
}

func press(in *searchEntry, name fyne.KeyName) { in.TypedKey(&fyne.KeyEvent{Name: name}) }

func ctrl(in *searchEntry, name fyne.KeyName) {
	in.TypedShortcut(&fynedesktop.CustomShortcut{KeyName: name, Modifier: fyne.KeyModifierControl})
}

func TestEscapeClosesInOnePress(t *testing.T) {
	for _, tt := range []struct {
		name  string
		tab   launcher.Tab
		query string
		typed string
	}{
		{"empty search", launcher.TabSearch, "", ""},
		{"after typing", launcher.TabSearch, "", "fire"},
		{"opened with -mode run", launcher.TabSearch, ">", "htop"},
		{"opened with -mode windows", launcher.TabWindows, "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in, closed := open(t, tt.tab, tt.query)
			for _, r := range tt.typed {
				in.TypedRune(r)
			}
			press(in, fyne.KeyEscape)
			if !closed() {
				t.Error("one Esc did not close the window")
			}
		})
	}
}

func TestEscapeCancelsTagging(t *testing.T) {
	in, closed := open(t, launcher.TabSearch, "")
	ctrl(in, fyne.KeyT) // tag the first app
	press(in, fyne.KeyEscape)
	if closed() {
		t.Fatal("Esc while tagging closed the window; it should only stop tagging")
	}
	press(in, fyne.KeyEscape)
	if !closed() {
		t.Error("the next Esc did not close the window")
	}
}

func TestCtrlUClearsTheSearch(t *testing.T) {
	in, closed := open(t, launcher.TabSearch, "")
	for _, r := range "fire" {
		in.TypedRune(r)
	}
	ctrl(in, fyne.KeyU)
	if in.Text != "" || closed() {
		t.Errorf("after Ctrl+U: text %q, closed %v; want empty and open", in.Text, closed())
	}
}
