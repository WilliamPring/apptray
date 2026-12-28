package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	fynetheme "fyne.io/fyne/v2/theme"

	"apptray/internal/action"
	"apptray/internal/config"
	"apptray/internal/launcher"
	"apptray/internal/power"
	"apptray/internal/store"
)

// openSystem builds the window on the System tab with three actions of
// your own and two power actions:
//
//	Quick settings
//	  Night light   a toggle, kept in the file flag: on while it exists
//	  Broken        a setting whose command fails at once
//	  Screenshot    a plain command
//	Session
//	  Lock screen
//	  Reboot        asks twice
func openSystem(t *testing.T) (v view, closed func() bool, flag string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir()) // the launch log goes here, not in your home
	flag = filepath.Join(t.TempDir(), "night-light-on")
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
	q := "'" + flag + "'"
	m.Actions = []action.Action{
		{Name: "Night light", Command: "if [ -e " + q + " ]; then rm " + q + "; else touch " + q + "; fi", Status: "test -e " + q},
		{Name: "Broken", Command: "echo nope is not installed >&2; exit 1", Status: "false"},
		{Name: "Screenshot", Command: "true"},
	}
	// The checks run in place: see background.
	was := background
	background = func(f func()) { f() }
	t.Cleanup(func() { background = was })
	v = build(w, m, launcher.TabSystem, "")
	return v, func() bool { return isClosed }, flag
}

// holdShift makes every key in the test arrive with Shift down.
func holdShift(t *testing.T) {
	was := shiftHeld
	shiftHeld = func() bool { return true }
	t.Cleanup(func() { shiftHeld = was })
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestSystemStartsOnTheFirstSettingAndEnterRunsIt(t *testing.T) {
	v, closed, flag := openSystem(t)
	press(v.input, fyne.KeyReturn) // not the "Quick settings" header: Night light
	if !exists(flag) {
		t.Error("Enter did not run Night light, the first row under the header")
	}
	if !closed() {
		t.Error("Enter on a setting should close the window, as on anything else")
	}
}

func TestTheSelectionStepsOverHeaders(t *testing.T) {
	v, closed, flag := openSystem(t)
	press(v.input, fyne.KeyUp) // the header is above: stay on Night light
	press(v.input, fyne.KeyDown)
	press(v.input, fyne.KeyDown)
	press(v.input, fyne.KeyDown) // Broken, Screenshot, then over "Session" to Lock screen
	if got := v.hint.String(); !strings.Contains(got, "reboot and shut down ask twice") {
		t.Errorf("hint = %q, want the power actions' one: the selection should be on Lock screen", got)
	}
	press(v.input, fyne.KeyReturn)
	if !closed() {
		t.Fatal("Enter did nothing: the selection is on a header")
	}
	if exists(flag) {
		t.Error("Night light ran: Down went the wrong way")
	}
}

func TestShiftEnterRunsASettingAndStaysOpen(t *testing.T) {
	v, closed, flag := openSystem(t)
	holdShift(t)

	press(v.input, fyne.KeyReturn)
	if closed() {
		t.Fatal("Shift+Enter on a setting closed the window")
	}
	if !exists(flag) {
		t.Fatal("Shift+Enter did not run Night light")
	}
	if got := v.crumb.String(); !strings.Contains(got, "Night light is on") {
		t.Errorf("breadcrumb = %q, want the state it was asked for after running", got)
	}

	press(v.input, fyne.KeyReturn) // still on it: off again
	if exists(flag) {
		t.Fatal("the second Shift+Enter did not run Night light again")
	}
	if got := v.crumb.String(); !strings.Contains(got, "Night light is off") {
		t.Errorf("breadcrumb = %q, want Night light is off", got)
	}
}

func TestASettingThatFailsSaysWhyAndStaysOpen(t *testing.T) {
	v, closed, _ := openSystem(t)
	press(v.input, fyne.KeyDown) // Broken
	press(v.input, fyne.KeyReturn)
	if closed() {
		t.Fatal("a failed setting closed the window: nobody would see why")
	}
	if got := v.crumb.String(); !strings.Contains(got, "Broken failed: nope is not installed") {
		t.Errorf("breadcrumb = %q, want the name and the command's own reason", got)
	}
}

func TestAPlainActionRunsAndCloses(t *testing.T) {
	v, closed, _ := openSystem(t)
	press(v.input, fyne.KeyDown)
	press(v.input, fyne.KeyDown) // Screenshot
	if got := v.hint.String(); !strings.HasSuffix(got, "Enter run · true") || strings.Contains(got, "Shift+Enter") {
		t.Errorf("hint = %q, want Enter and the command; Shift+Enter is for settings", got)
	}
	press(v.input, fyne.KeyReturn)
	if !closed() {
		t.Error("Enter on a plain action did not close the window")
	}
}

func TestTheHintShowsASettingsCommand(t *testing.T) {
	v, _, _ := openSystem(t)
	got := v.hint.String()
	if !strings.Contains(got, "Shift+Enter run and stay open") || !strings.Contains(got, "if [ -e") {
		t.Errorf("hint on Night light = %q, want Shift+Enter and the command it runs", got)
	}
}

// States arrive in the background. Showing them must not move you, nor
// forget a question waiting for its second Enter.
func TestStatesArrivingKeepTheSelectionAndTheQuestion(t *testing.T) {
	v, closed, _ := openSystem(t)
	for range 4 {
		press(v.input, fyne.KeyDown) // Broken, Screenshot, Lock screen, Reboot
	}
	press(v.input, fyne.KeyReturn) // "Enter again to reboot"
	v.setStates(map[string]action.State{"Night light": action.On})
	press(v.input, fyne.KeyReturn)
	if !closed() {
		t.Error("the second Enter on Reboot did nothing: the states arriving reset the question")
	}
}

// -mode power, the power-menu key, opens System on Lock screen: one Enter
// still locks, as it did when the tab was only the power actions.
func TestPowerModeStartsOnLockScreen(t *testing.T) {
	v, closed, flag := openSystem(t)
	v.request("search")
	v.request("power")
	press(v.input, fyne.KeyReturn)
	if !closed() {
		t.Fatal("Enter after -mode power did not run anything")
	}
	if exists(flag) {
		t.Error("-mode power started on Night light, not Lock screen")
	}
}

// Secondary text is still text: every built-in theme's must be readable.
func TestMutedTextIsReadableInEveryTheme(t *testing.T) {
	for _, name := range config.ThemeNames() {
		th, _ := config.LookupTheme(name)
		if th.Muted == nil || th.Background == nil {
			continue // Fyne's own colours
		}
		got := newTheme(th).Color(fynetheme.ColorNamePlaceHolder, fynetheme.VariantDark)
		if r := contrastRatio(got, th.Background); r < minContrast {
			t.Errorf("%s: muted text is %.2f:1 on its background, want at least %.1f:1", name, r, minContrast)
		}
	}
}

func TestReadableLeavesAPassingColourAlone(t *testing.T) {
	grey := rgba(readable(colour(0xaa), colour(0xff), colour(0x00)))
	if grey != rgba(colour(0xaa)) {
		t.Errorf("readable changed #aaaaaa on black, which already passes, to %v", grey)
	}
}

// colour is the grey whose channels are all v.
func colour(v uint8) color.Color { return color.NRGBA{v, v, v, 0xff} }

func TestSettingRunsWithoutFreezingTheWindow(t *testing.T) {
	// A setting's command is waited on for up to two seconds. That wait is
	// off the UI's goroutine: the window says what it is doing meanwhile, and
	// a second Enter does not start another.
	v, closed, _ := openSystem(t)
	var pending []func()
	background = func(f func()) { pending = append(pending, f) } // hold it: still running
	press(v.input, fyne.KeyReturn)                               // Night light
	if got := v.crumb.String(); !strings.Contains(got, "Running Night light…") {
		t.Errorf("while it runs, breadcrumb = %q, want Running Night light…", got)
	}
	press(v.input, fyne.KeyReturn)
	if len(pending) != 1 {
		t.Fatalf("%d commands started, want 1: Enter again while one runs does nothing", len(pending))
	}
	pending[0]() // it finishes
	if !closed() {
		t.Error("the window should close once the setting has run")
	}
}
