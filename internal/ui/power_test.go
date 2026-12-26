package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"apptray/internal/launcher"
	"apptray/internal/power"
	"apptray/internal/store"
)

// openPower builds the window on the Power tab with two harmless actions
// ("true"): Lock, which runs at once, and Reboot, which asks twice.
func openPower(t *testing.T) (in *searchEntry, closed func() bool, result *Result) {
	v, closed := openPowerView(t)
	return v.input, closed, v.result
}

func openPowerView(t *testing.T) (view, func() bool) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir()) // the launch log goes here, not in your home
	a := test.NewApp()
	t.Cleanup(func() { test.NewApp() })
	w := a.NewWindow("apptray")
	isClosed := false
	w.SetOnClosed(func() { isClosed = true })

	m := demoModel(store.Memory())
	m.Power = []power.Action{
		{Key: "lock", Title: "Lock screen", Command: "true"},
		{Key: "reboot", Title: "Reboot", Command: "true", Confirm: true},
	}
	v := build(w, m, launcher.TabSystem, "")
	return v, func() bool { return isClosed }
}

func TestPowerActionsAskTwiceWhenTheyEndTheSession(t *testing.T) {
	in, closed, result := openPower(t)

	press(in, fyne.KeyDown) // Reboot
	press(in, fyne.KeyReturn)
	if closed() {
		t.Fatal("one Enter on Reboot closed the window: it must ask first")
	}

	// Moving away forgets the first Enter: back on Reboot, it asks again.
	press(in, fyne.KeyUp)
	press(in, fyne.KeyDown)
	press(in, fyne.KeyReturn)
	if closed() {
		t.Fatal("Enter after moving away rebooted: the first Enter should be forgotten")
	}

	press(in, fyne.KeyReturn)
	if !closed() {
		t.Fatal("the second Enter did not run Reboot")
	}
	if result.Here {
		t.Error("a power action marked the launcher as having opened something here")
	}
}

func TestLockRunsAtOnce(t *testing.T) {
	in, closed, _ := openPower(t)
	press(in, fyne.KeyReturn) // Lock screen, the first row
	if !closed() {
		t.Error("Lock asked twice; only what ends the session should")
	}
}

// The question goes when you move away, not just the second Enter it waits for:
// "Enter again to reboot" over the Lock row would be a lie.
func TestMovingAwayClearsTheQuestion(t *testing.T) {
	v, _ := openPowerView(t)
	press(v.input, fyne.KeyDown) // Reboot
	press(v.input, fyne.KeyReturn)
	if got := v.crumb.String(); !strings.Contains(got, "Enter again") {
		t.Fatalf("after one Enter on Reboot the header is %q, want the question", got)
	}
	press(v.input, fyne.KeyUp)
	if got := v.crumb.String(); strings.Contains(got, "Enter again") {
		t.Errorf("after moving to Lock the header still asks: %q", got)
	}
}
