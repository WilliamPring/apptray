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

	"apptray/internal/desktop"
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
	TabsAt string // TabsBottom (default) or TabsTop
	// CloseOnUnfocus closes the window when you click or switch away from
	// it, as rofi does (the default). "unfocus = stay" in [settings] turns
	// it off.
	CloseOnUnfocus bool
	Groups         map[string][]string // group name -> desktop file IDs
	Keys           Keys                // the rebindable shortcuts, from [keys]
	Theme          Theme               // colours, from [theme]

	// Warnings are problems Load worked around, such as a key binding it
	// could not read. Not errors: a typo should never stop apptray opening.
	// But silently ignoring a binding leaves you wondering why the key does
	// nothing, so main prints them.
	Warnings []string
}

// Default returns the config used when there is no file.
func Default() Config {
	return Config{TabsAt: TabsBottom, CloseOnUnfocus: false, Groups: map[string][]string{}, Keys: DefaultKeys()}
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
	themeName, themeOver := "default", Theme{}
	n := 0 // line number, for warnings
	warn := func(format string, args ...any) {
		c.Warnings = append(c.Warnings, fmt.Sprintf("%s:%d: ", path, n)+fmt.Sprintf(format, args...))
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
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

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
	base, _ := LookupTheme(themeName)
	c.Theme = base.over(themeOver)

	if c.Keys.Pin == c.Keys.Tag {
		c.Warnings = append(c.Warnings, fmt.Sprintf("%s: pin and tag are both %s; that key will only pin", path, c.Keys.Pin))
	}
	return c, nil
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
