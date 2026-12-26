// Package config reads ~/.config/apptray/apptray.conf and answers the only
// question the rest of the program asks of it: what groups does this app
// belong to?
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"apptray/internal/action"
	"apptray/internal/desktop"
	"apptray/internal/power"
)

// Accepted values of the "tabs" setting: which edge the tab strip sits on.
const (
	TabsBottom = "bottom"
	TabsTop    = "top"
)

// FallbackGroup holds apps we have no better name for.
const FallbackGroup = "Other"

// friendly maps freedesktop category names to the group names we show.
// Keys are the spec's "main categories" plus the few extras that show up a lot.
var friendly = map[string]string{
	"Audio":            "Media",
	"AudioVideo":       "Media",
	"Video":            "Media",
	"Development":      "Development",
	"IDE":              "Development",
	"TextEditor":       "Development",
	"Education":        "Education",
	"Game":             "Games",
	"Graphics":         "Graphics",
	"Email":            "Internet",
	"Network":          "Internet",
	"WebBrowser":       "Internet",
	"Office":           "Office",
	"Science":          "Science",
	"System":           "System",
	"TerminalEmulator": "System",
	"Utility":          "Utilities",
}

// Config is the parsed contents of apptray.conf.
type Config struct {
	ThemeName  string // theme name from [theme] name = ..., or [settings] theme
	SearchMode string // "fuzzy" | "prefix"
	ClipSize   int    // how many entries >clipboard lists

	TabsAt         string // TabsBottom (default) or TabsTop
	CloseOnUnfocus bool
	Groups         map[string][]string // group name -> desktop file IDs
	// Power holds the [power] lines: an action's key ("lock", "reboot"...)
	// -> the command that does it, or "off" to hide it. See power.Actions.
	Power map[string]string
	// Actions are the [actions] lines, in the order they were written:
	// commands of your own, found in Search and listed under Quick settings
	// on the System tab. See package action.
	Actions []action.Action
	Keys    Keys  // the rebindable shortcuts, from [keys]
	Theme   Theme // colours, from [theme]

	// Warnings are problems Load worked around, such as a key binding it
	// could not read. Not errors: a typo should never stop apptray opening.
	// But silently ignoring a binding leaves you wondering why the key does
	// nothing, so main prints them.
	Warnings []string
}

// Default returns the config used when there is no file.
func Default() Config {
	return Config{
		ThemeName:      "dark",
		SearchMode:     "fuzzy",
		ClipSize:       100,
		TabsAt:         TabsBottom,
		CloseOnUnfocus: false,
		Groups:         map[string][]string{},
		Power:          map[string]string{},
		Keys:           DefaultKeys(),
	}
}

// DefaultPath returns $XDG_CONFIG_HOME/apptray/apptray.conf, falling back to
// ~/.config/apptray/apptray.conf. It returns "" if neither can be determined,
// which Load treats the same as a missing file.
func DefaultPath() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "apptray", "apptray.conf")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "apptray", "apptray.conf")
}

// Load reads path. A file that does not exist is not an error: a fresh install
// has no config, and that is the normal case, so we return Default() and nil.
// A file that exists but cannot be read is a real error and is reported.
func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Default(), nil
		}
		return Config{}, err // permissions, a directory in the way, ...
	}
	defer f.Close()

	c := Default()
	section := "" // which [section] we are inside
	// [theme]: the named theme, and the colours set on top of it. Kept apart
	// and combined at the end, so "accent = ..." above "name = nord" still
	// wins, whatever order the lines are in.
	// themeName "" means no [theme] name: keep [settings] theme, or the default.
	themeName, themeOver := "", Theme{}
	n := 0 // line number, for warnings
	warnAt := func(line int, format string, args ...any) {
		c.Warnings = append(c.Warnings, fmt.Sprintf("%s:%d: ", path, line)+fmt.Sprintf(format, args...))
	}
	warn := func(format string, args ...any) { warnAt(n, format, args...) }
	// [actions]: an action's lines ("Night light", "Night light.status"...)
	// can come in any order, so each is gathered here by name and checked
	// once the whole file is read.
	var acts []*actionLines
	actionNamed := func(name string) *actionLines {
		for _, a := range acts {
			if strings.EqualFold(a.Name, name) {
				return a
			}
		}
		a := &actionLines{Action: action.Action{Name: name}, line: n}
		acts = append(acts, a)
		return a
	}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		n++
		line := strings.TrimSpace(scanner.Text())
		line = stripComment(line)

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(strings.Trim(line, "[]"))
			continue
		}

		// Split on the FIRST "=": group names may not contain one, but let's
		// not make that a rule we enforce by accident.
		key, value, found := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !found {
			if section == "actions" || section == "commands" {
				warn("[%s] %q has no =; write it as  Name = command", section, line)
			}
			continue
		}

		switch section {
		case "settings":
			// Unknown keys, and unknown values for known keys, are ignored
			// rather than fatal: a typo should never stop apptray opening.
			switch strings.ToLower(key) {
			case "tabs":
				if v := strings.ToLower(value); v == TabsTop || v == TabsBottom {
					c.TabsAt = v
				}
			case "unfocus":
				switch strings.ToLower(value) {
				case "close":
					c.CloseOnUnfocus = true
				case "stay":
					c.CloseOnUnfocus = false
				}
			case "theme":
				if _, ok := LookupTheme(value); !ok {
					warn("no theme called %q; built in: %s", value, strings.Join(ThemeNames(), ", "))
				} else {
					c.ThemeName = strings.ToLower(strings.TrimSpace(value))
				}
			case "searchmode":
				v := strings.ToLower(value)
				if v == "fuzzy" || v == "prefix" {
					c.SearchMode = v
				}
			case "clipsize":
				if v, err := parsePositiveInt(value); err == nil {
					c.ClipSize = v
				}
			}
		case "actions", "commands": // [commands] is its old name
			name, field := splitActionKey(key)
			if name == "" {
				warn("[%s] line has no name before the =", section)
				continue
			}
			if value == "" {
				warn("[%s] %s is empty", section, key)
				continue
			}
			a := actionNamed(name)
			var target *string
			switch field {
			case "":
				target = &a.Command
			case "status":
				target = &a.Status
			case "active":
				target = &a.Active
			case "words":
				a.Words = append(a.Words, splitIDs(value)...)
				continue
			}
			if *target != "" {
				warn("[%s] %s is set twice; keeping the first", section, key)
				continue
			}
			*target = value
		case "power":
			k, ok := power.Canonical(key)
			switch {
			case !ok:
				warn("[power] has no action %q (want %s)", key, strings.Join(power.Keys, ", "))
			case value == "":
				warn("[power] %s is empty: give it a command, or off to hide it", key)
			default:
				c.Power[k] = value
			}
		case "groups":
			if ids := splitIDs(value); key != "" && len(ids) > 0 {
				c.Groups[key] = append(c.Groups[key], ids...)
			}
		case "theme":
			if strings.EqualFold(key, "name") {
				if _, ok := LookupTheme(value); !ok {
					warn("no theme called %q; built in: %s", value, strings.Join(ThemeNames(), ", "))
					continue
				}
				themeName = value
				continue
			}
			if err := themeOver.set(key, value); err != nil {
				warn("%v", err)
			}
		case "keys":
			var target *Shortcut
			switch strings.ToLower(key) {
			case "pin":
				target = &c.Keys.Pin
			case "tag":
				target = &c.Keys.Tag
			default:
				warn("[keys] has no action %q (want pin or tag)", key)
				continue
			}
			sc, err := ParseShortcut(value)
			if err != nil {
				warn("%s = %v; keeping %s", key, err, *target)
				continue
			}
			*target = sc
		}
	}

	// Scan() stops on both end-of-file and read errors; Err() tells them apart.
	if err := scanner.Err(); err != nil {
		return Config{}, err
	}
	// [theme] name wins over [settings] theme. "default" is a real choice
	// (Fyne's look, following the desktop), so "" is what means "not set".
	if themeName != "" {
		c.ThemeName = themeName
	}
	base, _ := LookupTheme(c.ThemeName)
	c.Theme = base.over(themeOver)

	for _, a := range acts {
		switch {
		case a.Command == "":
			warnAt(a.line, "[actions] %s has no command: add a line  %s = <command>", a.Name, a.Name)
			continue
		case a.Status != "" && a.Active != "":
			warnAt(a.line, "[actions] %s has both .status and .active; using .status", a.Name)
			a.Active = ""
		}
		c.Actions = append(c.Actions, a.Action)
	}

	if c.Keys.Pin == c.Keys.Tag {
		c.Warnings = append(c.Warnings, fmt.Sprintf("%s: pin and tag are both %s; that key will only pin", path, c.Keys.Pin))
	}
	return c, nil
}

// actionLines is one [actions] entry while Load gathers its lines.
type actionLines struct {
	action.Action
	line int // where its first line is, for warnings
}

// splitActionKey splits an [actions] key into the action's name and which
// of its lines this is: "Night light.status" gives ("Night light",
// "status"), and a plain "Night light", the command, gives ("Night
// light", ""). Only the three suffixes are special, so a name may still
// have a dot in it: "Scale 1.5x".
func splitActionKey(key string) (name, field string) {
	for _, f := range []string{"status", "active", "words"} {
		suffix := "." + f
		if len(key) > len(suffix) && strings.EqualFold(key[len(key)-len(suffix):], suffix) {
			return strings.TrimSpace(key[:len(key)-len(suffix)]), f
		}
	}
	return key, ""
}

// splitIDs turns "slack; zoom; code" into ["slack" "zoom" "code"].
func splitIDs(value string) []string {
	var ids []string
	for _, id := range strings.Split(value, ";") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// GroupsFor returns every group e belongs to, in display order: its own
// category first, then the groups from [groups] that list e.ID, sorted.
//
// [groups] adds to the category and never replaces it, the same as a tag
// added in the window: put Discord in "Gaming" and it is still in Internet,
// where you would also look for a chat app.
//
// The category is the friendly name of the first category we recognise, or
// FallbackGroup. So the result is never empty and callers need no nil check.
func (c Config) GroupsFor(e desktop.Entry) []string {
	groups := []string{category(e)}
	var mine []string
	for name, ids := range c.Groups {
		if slices.Contains(ids, e.ID) && name != groups[0] {
			mine = append(mine, name)
		}
	}
	// Map iteration order is random in Go, so sort or the UI reshuffles.
	slices.Sort(mine)
	return append(groups, mine...)
}

// category is e's own group: the friendly name of the first category we
// recognise, else FallbackGroup. Not every category is a "main" one: VS Code
// ships "TextEditor;Development;IDE;", so take the first we actually know.
func category(e desktop.Entry) string {
	for _, cat := range e.Categories {
		if name, ok := friendly[cat]; ok {
			return name
		}
	}
	return FallbackGroup
}

// stripComment removes a comment from the end of a line: "tabs = top  # or
// bottom" gives "tabs = top". A comment is a "#" with whitespace on both
// sides, so a value can still start with one: "background = #000000".
func stripComment(line string) string {
	for i := 1; i < len(line); i++ {
		if line[i] == '#' && isSpace(line[i-1]) && (i+1 == len(line) || isSpace(line[i+1])) {
			return strings.TrimSpace(line[:i])
		}
	}
	return line
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' }

func parsePositiveInt(s string) (int, error) {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, fmt.Errorf("want positive integer")
	}
	return n, nil
}
