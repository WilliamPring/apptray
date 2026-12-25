// Package power is the system's power and session actions: lock the
// screen, suspend, hibernate, log out, reboot and shut down. It works out a
// command for each that fits the machine apptray runs on (i3 or sway,
// systemd or elogind, which screen locker is installed), and lets the
// [power] section of apptray.conf replace or hide any of them.
//
// It runs nothing itself: the launcher turns each Action into a row, and
// Enter runs its Command through the shell.
package power

import (
	"os"
	"os/exec"
	"strings"
)

// Action is one power action.
type Action struct {
	Key     string   // its name in [power]: "lock", "reboot"...
	Title   string   // what the row says: "Lock screen"
	Words   []string // other words it is found by: "restart" for Reboot
	Command string   // the shell command line that does it
	// Confirm is true for the actions that end your session and every
	// program in it, losing unsaved work: they take a second Enter.
	Confirm bool
}

// Keys are the actions in the order they are listed: least disruptive first,
// so the one you reach with a single Down is never the one that turns the
// computer off.
var Keys = []string{"lock", "suspend", "hibernate", "logout", "reboot", "shutdown"}

// aliases are other names [power] accepts for a key, so that "poweroff = ..."
// or "sleep = off" does what was meant.
var aliases = map[string]string{
	"poweroff": "shutdown", "halt": "shutdown", "shut-down": "shutdown",
	"restart": "reboot",
	"exit":    "logout", "log-out": "logout", "logoff": "logout",
	"sleep":       "suspend",
	"lock-screen": "lock", "lockscreen": "lock",
}

// Canonical is the key that name stands for in [power], case and aliases
// aside, and false when it is no action.
func Canonical(name string) (string, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if k, ok := aliases[name]; ok {
		return k, true
	}
	for _, k := range Keys {
		if k == name {
			return k, true
		}
	}
	return "", false
}

// Hidden reports whether a [power] value hides its action rather than
// giving it a command: "off", "no", "none", "hide" or "false".
func Hidden(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "off", "no", "none", "hide", "false":
		return true
	}
	return false
}

// System is what the default commands depend on. Detect fills it in for the
// machine apptray runs on; tests build their own.
type System struct {
	WM          string            // "i3", "sway" or "": who to ask to log out
	SessionID   string            // $XDG_SESSION_ID, for logging out elsewhere
	Has         func(string) bool // whether a program is on $PATH
	SleepStates string            // /sys/power/state: "freeze mem disk"; "" if unknown
	Swap        bool              // a swap area hibernation could write to
}

// Detect looks at the running system: environment variables and two files
// under /sys and /proc, nothing slow.
func Detect() System {
	s := System{SessionID: os.Getenv("XDG_SESSION_ID"), Has: func(p string) bool {
		_, err := exec.LookPath(p)
		return err == nil
	}}
	switch {
	case os.Getenv("SWAYSOCK") != "":
		s.WM = "sway"
	case os.Getenv("I3SOCK") != "":
		s.WM = "i3"
	}
	if b, err := os.ReadFile("/sys/power/state"); err == nil {
		s.SleepStates = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile("/proc/swaps"); err == nil {
		s.Swap = hasDiskSwap(string(b))
	}
	return s
}

// hasDiskSwap reports whether /proc/swaps lists a swap area on disk. zram
// lives in memory, so it cannot hold a hibernated system.
func hasDiskSwap(swaps string) bool {
	lines := strings.Split(strings.TrimSpace(swaps), "\n")
	for _, line := range lines[1:] { // the first line is the column headings
		if f := strings.Fields(line); len(f) > 0 && !strings.HasPrefix(f[0], "/dev/zram") {
			return true
		}
	}
	return false
}

// Actions returns the actions to offer, in Keys order: each with the
// command from config (a [power] line) when there is one, else a default
// that suits sys. An action is left out when config hides it, or when there
// is no default that would work here (no way to hibernate without swap, no
// way to log out of an unknown window manager).
func Actions(sys System, config map[string]string) []Action {
	has := sys.Has
	if has == nil {
		has = func(string) bool { return false }
	}
	// systemd's systemctl, or elogind's loginctl on systemd-free distros.
	systemd := func(verb string) string {
		switch {
		case has("systemctl"):
			return "systemctl " + verb
		case has("loginctl"):
			return "loginctl " + verb
		}
		return ""
	}
	can := func(state string) bool {
		return sys.SleepStates == "" || strings.Contains(" "+sys.SleepStates+" ", " "+state+" ")
	}

	defaults := map[string]string{
		"reboot":   systemd("reboot"),
		"shutdown": systemd("poweroff"),
	}
	if can("mem") || can("freeze") {
		defaults["suspend"] = systemd("suspend")
	}
	if sys.Swap && can("disk") {
		defaults["hibernate"] = systemd("hibernate")
	}
	switch {
	case sys.WM == "sway" && has("swaylock"):
		defaults["lock"] = "swaylock -f"
	case sys.WM != "sway" && has("i3lock"):
		defaults["lock"] = "i3lock"
	case has("loginctl"):
		// Locks through whatever listens for it, such as xss-lock, which
		// i3's default config starts.
		defaults["lock"] = "loginctl lock-session"
	}
	switch {
	case sys.WM == "i3":
		defaults["logout"] = "i3-msg exit"
	case sys.WM == "sway":
		defaults["logout"] = "swaymsg exit"
	case sys.SessionID != "" && has("loginctl"):
		defaults["logout"] = "loginctl terminate-session '" + strings.ReplaceAll(sys.SessionID, "'", "") + "'"
	}

	var out []Action
	for _, key := range Keys {
		command := defaults[key]
		if v, ok := config[key]; ok {
			if Hidden(v) {
				continue
			}
			command = v
		}
		if command == "" {
			continue // nothing here knows how
		}
		a := about[key]
		a.Key, a.Command = key, command
		out = append(out, a)
	}
	return out
}

// about is what each action says and is found by. Every one is found by
// "power", so that word lists them all.
var about = map[string]Action{
	"lock":      {Title: "Lock screen", Words: []string{"lock", "power", "screensaver"}},
	"suspend":   {Title: "Suspend", Words: []string{"sleep", "power", "standby"}},
	"hibernate": {Title: "Hibernate", Words: []string{"power", "sleep to disk"}},
	"logout":    {Title: "Log out", Words: []string{"logout", "log off", "sign out", "exit", "quit", "power"}, Confirm: true},
	"reboot":    {Title: "Reboot", Words: []string{"restart", "power"}, Confirm: true},
	"shutdown":  {Title: "Shut down", Words: []string{"shutdown", "power off", "poweroff", "turn off", "halt"}, Confirm: true},
}
