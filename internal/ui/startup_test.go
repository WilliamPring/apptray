package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"apptray/internal/launcher"
	"apptray/internal/store"
)

func TestStartupWarningsShowInTheWindow(t *testing.T) {
	// Started from an i3 key, stderr goes nowhere: a problem met at startup
	// must be on screen, in every mode, -mode run (which types ">") included.
	for _, query := range []string{"", ">"} {
		a := test.NewApp()
		w := a.NewWindow("apptray")
		m := demoModel(store.Memory())
		m.Warnings = []string{"Saved pins and tags were damaged: moved to state.json.bad-1, starting afresh"}
		m.Config.Warnings = []string{"apptray.conf:3: no theme called \"nrod\""}
		v := build(w, m, launcher.TabSearch, query)
		got := v.crumb.String()
		if !strings.Contains(got, "moved to state.json.bad-1") || !strings.Contains(got, "1 problem(s) in apptray.conf") {
			t.Errorf("query %q: breadcrumb = %q, want the startup warning and the config count", query, got)
		}
		// Typing moves on: the message was about opening.
		v.input.SetText("x")
		if got := v.crumb.String(); strings.Contains(got, "damaged") {
			t.Errorf("after typing, breadcrumb still says %q", got)
		}
	}
	test.NewApp()
}
