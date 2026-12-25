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
	ThemeName     string // theme name from [theme] name = ...
	Layout        string // "horizontal" | "vertical"
	Font          string
	FontSize      int
	Width         int
	Height        int
	Position      string // "top" | "bottom" | "left" | "right"
	WindowStyle   string // "popup" | "dock" | "panel"
	CloseOnSelect bool
	SearchMode    string // "fuzzy" | "prefix"
	HistorySize   int
	ClipSize      int
	Plugins       []string
	Commands      map[string]string // custom power actions

	TabsAt         string // TabsBottom (default) or TabsTop
	CloseOnUnfocus bool
	Groups         map[string][]string // group name -> desktop file IDs
	// Power holds the [power] lines: an action's key ("lock", "reboot"...)
	// -> the command that does it, or "off" to hide it. See power.Actions.
	Power map[string]string
	Keys  Keys  // the rebindable shortcuts, from [keys]
	Theme Theme // colours, from [theme]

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
		Layout:         "vertical",
		Font:           "monospace",
		FontSize:       14,
		WindowStyle:    "popup",
		SearchMode:     "fuzzy",
		HistorySize:    50,
		ClipSize:       100,
		Position:       "top",
		TabsAt:         TabsBottom,
		CloseOnSelect:  true,
		CloseOnUnfocus: false,
		Groups:         map[string][]string{},
		Commands:       map[string]string{},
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
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !found && section != "plugins" {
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
			case "layout":
				if v := strings.ToLower(value); v == "horizontal" || v == "vertical" {
					c.Layout = v
				}
			case "font":
				c.Font = value
			case "fontsize":
				if v, err := parsePositiveInt(value); err == nil {
					c.FontSize = v
				}
			case "width":
				if v, err := parsePositiveInt(value); err == nil {
					c.Width = v
				}
			case "height":
				if v, err := parsePositiveInt(value); err == nil {
					c.Height = v
				}
			case "position":
				v := strings.ToLower(value)
				if v == "top" || v == "bottom" || v == "left" || v == "right" {
					c.Position = v
				}
			case "windowstyle":
				v := strings.ToLower(value)
				if v == "popup" || v == "dock" || v == "panel" {
					c.WindowStyle = v
				}
			case "closeonselect":
				switch strings.ToLower(value) {
				case "true", "yes", "on":
					c.CloseOnSelect = true
				case "false", "no", "off":
					c.CloseOnSelect = false
				}
			case "searchmode":
				v := strings.ToLower(value)
				if v == "fuzzy" || v == "prefix" {
					c.SearchMode = v
				}
			case "historysize":
				if v, err := parsePositiveInt(value); err == nil {
					c.HistorySize = v
				}
			case "clipsize":
				if v, err := parsePositiveInt(value); err == nil {
					c.ClipSize = v
				}
			}
		case "plugins":
			// Lines without "=" put the whole line in key
			line := key
			if !found {
				line = key
			}
			for _, plugin := range strings.Split(line, ";") {
				plugin = strings.TrimSpace(plugin)
				if plugin != "" {
					c.Plugins = append(c.Plugins, plugin)
				}
			}
		case "commands":
			if value != "" {
				c.Commands[key] = value
			}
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

// Save writes the config back to path.
func Save(path string, c Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var buf strings.Builder
	writeSection(&buf, "settings")
	if c.ThemeName != "" {
		fmt.Fprintf(&buf, "theme = %s\n", c.ThemeName)
	}
	if c.Layout != "" {
		fmt.Fprintf(&buf, "layout = %s\n", c.Layout)
	}
	if c.Font != "" {
		fmt.Fprintf(&buf, "font = %s\n", c.Font)
	}
	if c.FontSize > 0 {
		fmt.Fprintf(&buf, "fontsize = %d\n", c.FontSize)
	}
	if c.Width > 0 {
		fmt.Fprintf(&buf, "width = %d\n", c.Width)
	}
	if c.Height > 0 {
		fmt.Fprintf(&buf, "height = %d\n", c.Height)
	}
	if c.Position != "" {
		fmt.Fprintf(&buf, "position = %s\n", c.Position)
	}
	if c.WindowStyle != "" {
		fmt.Fprintf(&buf, "windowstyle = %s\n", c.WindowStyle)
	}
	if c.CloseOnSelect {
		fmt.Fprintf(&buf, "closeonselect = true\n")
	} else {
		fmt.Fprintf(&buf, "closeonselect = false\n")
	}
	if c.SearchMode != "" {
		fmt.Fprintf(&buf, "searchmode = %s\n", c.SearchMode)
	}
	if c.HistorySize > 0 {
		fmt.Fprintf(&buf, "historysize = %d\n", c.HistorySize)
	}
	if c.ClipSize > 0 {
		fmt.Fprintf(&buf, "clipsize = %d\n", c.ClipSize)
	}
	if c.TabsAt != "" {
		fmt.Fprintf(&buf, "tabs = %s\n", c.TabsAt)
	}
	if c.CloseOnUnfocus {
		fmt.Fprintf(&buf, "unfocus = close\n")
	} else {
		fmt.Fprintf(&buf, "unfocus = stay\n")
	}
	writeSection(&buf, "groups")
	for name, ids := range c.Groups {
		fmt.Fprintf(&buf, "%s = %s\n", name, strings.Join(ids, "; "))
	}
	writeSection(&buf, "theme")
	fmt.Fprintf(&buf, "name = %s\n", c.ThemeName)
	writeSection(&buf, "keys")
	fmt.Fprintf(&buf, "pin = %s\n", c.Keys.Pin)
	fmt.Fprintf(&buf, "tag = %s\n", c.Keys.Tag)
	writeSection(&buf, "plugins")
	if len(c.Plugins) > 0 {
		fmt.Fprintf(&buf, "%s\n", strings.Join(c.Plugins, "; "))
	}
	writeSection(&buf, "commands")
	for name, cmd := range c.Commands {
		fmt.Fprintf(&buf, "%s = %s\n", name, cmd)
	}
	return os.WriteFile(path, []byte(buf.String()), 0o600)
}

func writeSection(buf *strings.Builder, name string) {
	if buf.Len() > 0 {
		buf.WriteString("\n")
	}
	fmt.Fprintf(buf, "[%s]\n", name)
}

// Validate checks the config and returns any issues as warnings.
func Validate(c Config) []string {
	var warnings []string
	if _, ok := LookupTheme(c.ThemeName); !ok {
		warnings = append(warnings, fmt.Sprintf("unknown theme %q; want one of: %s", c.ThemeName, strings.Join(ThemeNames(), ", ")))
	}
	if c.Layout != "" && c.Layout != "horizontal" && c.Layout != "vertical" {
		warnings = append(warnings, fmt.Sprintf("invalid layout %q; want horizontal or vertical", c.Layout))
	}
	if c.FontSize < 0 {
		warnings = append(warnings, "fontsize must be non-negative")
	}
	if c.Width < 0 {
		warnings = append(warnings, "width must be non-negative")
	}
	if c.Height < 0 {
		warnings = append(warnings, "height must be non-negative")
	}
	if c.Position != "" && c.Position != "top" && c.Position != "bottom" && c.Position != "left" && c.Position != "right" {
		warnings = append(warnings, fmt.Sprintf("invalid position %q; want top, bottom, left, or right", c.Position))
	}
	if c.WindowStyle != "" && c.WindowStyle != "popup" && c.WindowStyle != "dock" && c.WindowStyle != "panel" {
		warnings = append(warnings, fmt.Sprintf("invalid windowstyle %q; want popup, dock, or panel", c.WindowStyle))
	}
	if c.SearchMode != "" && c.SearchMode != "fuzzy" && c.SearchMode != "prefix" {
		warnings = append(warnings, fmt.Sprintf("invalid searchmode %q; want fuzzy or prefix", c.SearchMode))
	}
	if c.HistorySize < 0 {
		warnings = append(warnings, "historysize must be non-negative")
	}
	if c.ClipSize < 0 {
		warnings = append(warnings, "clipsize must be non-negative")
	}
	return warnings
}
