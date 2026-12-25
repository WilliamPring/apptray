package config

import (
	"fmt"
	"slices"
	"strings"
)

// Shortcut is a key combination as written in [keys], such as "ctrl+p".
//
// It is plain data, not a Fyne type: config stays free of GUI imports, and
// internal/ui turns a Shortcut into whatever Fyne reports for that key.
type Shortcut struct {
	Ctrl, Alt, Super, Shift bool
	Key                     string // upper case, as Fyne names keys: "P", "F2", "1"
}

// Keys holds the rebindable shortcuts. Tab, the arrows, Enter, Esc and
// Ctrl+N/P/J/K (move the selection) are fixed: they are what make the
// launcher feel like rofi. A binding here wins over Ctrl+N/P/J/K, though.
type Keys struct {
	Pin Shortcut // pin or unpin the selected app
	Tag Shortcut // tag the selected app into a group
}

// DefaultKeys returns the shortcuts used when [keys] does not set them.
func DefaultKeys() Keys {
	return Keys{
		Pin: Shortcut{Ctrl: true, Key: "S"}, // S for star; Ctrl+P moves up, as in rofi
		Tag: Shortcut{Ctrl: true, Key: "T"},
	}
}

// String writes s the way the hint line shows it: "Ctrl+Shift+P".
func (s Shortcut) String() string {
	var parts []string
	for _, m := range []struct {
		on   bool
		name string
	}{{s.Ctrl, "Ctrl"}, {s.Alt, "Alt"}, {s.Super, "Super"}, {s.Shift, "Shift"}} {
		if m.on {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, s.Key), "+")
}

// fyneReserved are the Ctrl+key combinations Fyne handles itself (undo,
// redo, paste, copy, cut, select all). They never reach workflow-orchestrator, so binding
// one would silently do nothing.
var fyneReserved = []string{"Z", "Y", "V", "C", "X", "A"}

// ParseShortcut reads a combination such as "ctrl+p", "alt+shift+t" or
// "super+f2". Case and spaces do not matter.
func ParseShortcut(s string) (Shortcut, error) {
	parts := strings.Split(strings.ToLower(s), "+")
	var sc Shortcut
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if i == len(parts)-1 {
			key, ok := keyName(p)
			if !ok {
				return Shortcut{}, fmt.Errorf("%q: %q is not a key (want a letter, a digit or f1-f12)", s, p)
			}
			sc.Key = key
			break
		}
		switch p {
		case "ctrl", "control":
			sc.Ctrl = true
		case "alt", "mod1":
			sc.Alt = true
		case "super", "mod4", "win":
			sc.Super = true
		case "shift":
			sc.Shift = true
		default:
			return Shortcut{}, fmt.Errorf("%q: unknown modifier %q (want ctrl, alt, super or shift)", s, p)
		}
	}
	// Fyne only reports a key as a shortcut when Ctrl, Alt or Super is held.
	// A plain key, or Shift+key, would just type into the search box.
	if !sc.Ctrl && !sc.Alt && !sc.Super {
		return Shortcut{}, fmt.Errorf("%q needs ctrl, alt or super, or it would type into the search box", s)
	}
	if sc.Ctrl && !sc.Alt && !sc.Super && !sc.Shift && slices.Contains(fyneReserved, sc.Key) {
		return Shortcut{}, fmt.Errorf("%q is taken by the search box (undo, redo, copy, cut, paste or select all)", s)
	}
	return sc, nil
}

// keyName maps "p" to "P" and "f2" to "F2": the names Fyne gives those keys.
func keyName(p string) (string, bool) {
	if len(p) == 1 && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= '0' && p[0] <= '9') {
		return strings.ToUpper(p), true
	}
	var n int
	if _, err := fmt.Sscanf(p, "f%d", &n); err == nil && n >= 1 && n <= 12 && p == fmt.Sprintf("f%d", n) {
		return fmt.Sprintf("F%d", n), true
	}
	return "", false
}
