package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"workflow-orchestrator/internal/launcher"
	"workflow-orchestrator/internal/store"
)

// openView is open, but hands back the whole view, for view.request.
func openView(t *testing.T, tab launcher.Tab, query string) (view, func() bool) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(func() { test.NewApp() })
	w := a.NewWindow("workflow-orchestrator")
	closed := false
	w.SetOnClosed(func() { closed = true })
	return build(w, demoModel(store.Memory()), tab, query), func() bool { return closed }
}

func TestRequestSwitchesOrCloses(t *testing.T) {
	for _, tt := range []struct {
		name       string
		tab        launcher.Tab
		query      string
		mode       string
		wantClosed bool
		wantText   string
	}{
		{"same mode closes", launcher.TabSearch, "", "search", true, ""},
		{"windows over search switches", launcher.TabSearch, "", "windows", false, ""},
		{"search over windows switches", launcher.TabWindows, "", "search", false, ""},
		{"run over search switches and types >", launcher.TabSearch, "", "run", false, ">"},
		{"run over run closes", launcher.TabSearch, ">", "run", true, ""},
		{"search over run switches and clears >", launcher.TabSearch, ">", "search", false, ""},
		{"no mode closes", launcher.TabWindows, "", "", true, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			v, closed := openView(t, tt.tab, tt.query)
			v.request(tt.mode)
			if closed() != tt.wantClosed {
				t.Fatalf("closed = %v, want %v", closed(), tt.wantClosed)
			}
			if !tt.wantClosed && v.input.Text != tt.wantText {
				t.Errorf("search box = %q, want %q", v.input.Text, tt.wantText)
			}
		})
	}
}

func TestRequestedWindowsModeTabMovesDown(t *testing.T) {
	// Switched to by $mod+Tab, Windows should behave as if opened with
	// -mode windows: Tab moves down the list rather than to the next tab.
	v, _ := openView(t, launcher.TabSearch, "")
	v.request("windows")
	press(v.input, fyne.KeyTab)
	if got := v.list.Length(); got == 0 {
		t.Fatal("Windows tab is empty")
	}
	// Still on Windows: Tab didn't switch tabs, so the placeholder is unchanged.
	if v.input.PlaceHolder != placeholder(launcher.TabWindows, "") {
		t.Errorf("after Tab: placeholder %q, want the Windows one", v.input.PlaceHolder)
	}
}
