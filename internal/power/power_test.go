package power

import (
	"slices"
	"testing"
)

func has(programs ...string) func(string) bool {
	return func(p string) bool { return slices.Contains(programs, p) }
}

func commands(actions []Action) map[string]string {
	out := map[string]string{}
	for _, a := range actions {
		out[a.Key] = a.Command
	}
	return out
}

func TestActionsOnI3WithSystemd(t *testing.T) {
	sys := System{WM: "i3", Has: has("systemctl", "loginctl", "i3lock"), SleepStates: "freeze mem disk", Swap: true}
	got := Actions(sys, nil)

	var keys []string
	for _, a := range got {
		keys = append(keys, a.Key)
	}
	if !slices.Equal(keys, Keys) {
		t.Fatalf("keys = %v, want every action, in order %v", keys, Keys)
	}
	want := map[string]string{
		"lock": "i3lock", "suspend": "systemctl suspend", "hibernate": "systemctl hibernate",
		"logout": "i3-msg exit", "reboot": "systemctl reboot", "shutdown": "systemctl poweroff",
	}
	for k, cmd := range want {
		if commands(got)[k] != cmd {
			t.Errorf("%s = %q, want %q", k, commands(got)[k], cmd)
		}
	}
	for _, a := range got {
		if a.Confirm != (a.Key == "logout" || a.Key == "reboot" || a.Key == "shutdown") {
			t.Errorf("%s Confirm = %v: only what ends the session asks twice", a.Key, a.Confirm)
		}
	}
}

func TestActionsFitTheSystem(t *testing.T) {
	// sway, elogind instead of systemd, swaylock, no swap (zram only).
	sys := System{WM: "sway", Has: has("loginctl", "swaylock"), SleepStates: "freeze mem disk"}
	got := commands(Actions(sys, nil))
	if got["lock"] != "swaylock -f" || got["logout"] != "swaymsg exit" || got["reboot"] != "loginctl reboot" {
		t.Errorf("got %v, want swaylock, swaymsg exit, loginctl reboot", got)
	}
	if _, ok := got["hibernate"]; ok {
		t.Error("hibernate offered with nowhere on disk to hibernate to")
	}

	// No window manager we know, no locker but loginctl.
	sys = System{SessionID: "c2", Has: has("systemctl", "loginctl")}
	got = commands(Actions(sys, nil))
	if got["lock"] != "loginctl lock-session" || got["logout"] != "loginctl terminate-session 'c2'" {
		t.Errorf("got %v, want loginctl for lock and logout", got)
	}

	// Nothing installed at all: nothing to offer, rather than rows that fail.
	if got := Actions(System{}, nil); len(got) != 0 {
		t.Errorf("got %v with no tools, want none", got)
	}
}

func TestActionsFromConfig(t *testing.T) {
	sys := System{WM: "i3", Has: has("systemctl", "i3lock"), SleepStates: "mem disk", Swap: true}
	got := commands(Actions(sys, map[string]string{
		"lock":      "i3lock -c 000000",
		"hibernate": "off",
		"logout":    "Hide",
	}))
	if got["lock"] != "i3lock -c 000000" {
		t.Errorf("lock = %q, want the configured command", got["lock"])
	}
	for _, k := range []string{"hibernate", "logout"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s offered, but the config hides it", k)
		}
	}
	if got["reboot"] != "systemctl reboot" {
		t.Errorf("reboot = %q: what the config leaves alone keeps its default", got["reboot"])
	}
}

func TestCanonical(t *testing.T) {
	for in, want := range map[string]string{"Reboot": "reboot", "poweroff": "shutdown", " sleep ": "suspend", "exit": "logout"} {
		if got, ok := Canonical(in); !ok || got != want {
			t.Errorf("Canonical(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := Canonical("explode"); ok {
		t.Error("Canonical accepted an action that does not exist")
	}
}

func TestHasDiskSwap(t *testing.T) {
	head := "Filename\t\t\t\tType\t\tSize\t\tUsed\t\tPriority\n"
	for swaps, want := range map[string]bool{
		head: false,
		head + "/dev/zram0  partition  8G  0  100\n": false,
		head + "/swapfile   file       16G 0  -2\n":  true,
		head + "/dev/nvme0n1p3 partition 16G 0 -2\n": true,
		"": false,
	} {
		if got := hasDiskSwap(swaps); got != want {
			t.Errorf("hasDiskSwap(%q) = %v, want %v", swaps, got, want)
		}
	}
}
