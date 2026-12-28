package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Entry is the small part of a .desktop file we care about.
type Entry struct {
	ID   string
	Name string
	Exec string
	// NameLower is the lowercase version of Name, precomputed for search performance.
	NameLower string
	Comment   string
	// GenericName says what kind of app it is: "Web Browser" for Firefox,
	// "PipeWire Graph" for qpwgraph. Searched, so you can find an app by
	// what it does when you don't remember what it's called.
	GenericName string
	Type        string // "Application", "Link" or "Directory"
	NoDisplay   bool   // true = app exists but must not appear in menus
	Hidden      bool   // true = entry was "deleted" by the user/distro
	Terminal    bool   // true = runs in a terminal (htop, nvim): Launch opens one

	// Categories comes from "Categories=Network;WebBrowser;" in the file.
	Categories []string
	// Keywords comes from "Keywords=Audio;Patchbay;": extra search terms the
	// app's authors chose. This is how rofi finds qpwgraph when you type "patch".
	Keywords []string
	// StartupWMClass is the window class the app's windows carry, when the
	// authors say so: how a window is told apart as this app's (see WindowMatch).
	StartupWMClass string
	// StartupNotify is "StartupNotify=true": the app tells the window
	// manager when its window appears. Launch uses that to have i3 open it
	// on the workspace you launched it from.
	StartupNotify bool
	// Program is the program Exec runs, without its folder: "code" for
	// "/usr/bin/code --new-window %F". Worked out once, when the file is
	// read, because search and window matching ask for it at every key.
	Program string
}

// ProgramName is Program, worked out from Exec for an Entry built by hand.
func (e *Entry) ProgramName() string {
	if e.Program == "" && e.Exec != "" {
		return programOf(e.Exec)
	}
	return e.Program
}

// programOf is the name of the program an Exec= line runs, without its
// folder, or "" if there is none.
func programOf(execLine string) string {
	argv, err := Command(execLine)
	if err != nil {
		return ""
	}
	return filepath.Base(argv[0])
}

// ShouldShow reports whether this entry belongs in a launcher.
func (e Entry) ShouldShow() bool {
	if e.Type != "Application" || e.NoDisplay || e.Hidden {
		return false
	}
	// Settings panels (Xfce Appearance, Display, Accessibility...) are not "apps".
	return !slices.Contains(e.Categories, "Settings")
}

// ParseFile reads one .desktop file and returns its [Desktop Entry] fields.
func ParseFile(path string) (Entry, error) {
	// One read for the whole file: a .desktop file is a few KB (tens with
	// translations), and apptray reads a few hundred of them at every start.
	b, err := os.ReadFile(path)
	if err != nil {
		return Entry{}, err // missing/unreadable file: report it, don't panic
	}
	e := Parse(string(b))
	e.ID = strings.TrimSuffix(filepath.Base(path), ".desktop")
	return e, nil
}

// Parse reads the [Desktop Entry] section of a .desktop file's contents.
func Parse(data string) Entry {
	var e Entry
	inEntry := false // are we currently inside the [Desktop Entry] section?

	for len(data) > 0 {
		line, rest, _ := strings.Cut(data, "\n")
		data = rest

		line = strings.TrimSpace(line)

		// Skip blank lines and comments.
		if line == "" || line[0] == '#' {
			continue
		}
		// Translations ("Name[fr]=...") are most of a big file's lines and
		// never wanted: skip them before any other work.
		if eq := strings.IndexByte(line, '='); eq > 0 && line[0] != '[' && strings.IndexByte(line[:eq], '[') >= 0 {
			continue
		}

		// A section header such as [Desktop Entry] or [Desktop Action new-window].
		if line[0] == '[' {
			if inEntry {
				break // the spec puts [Desktop Entry] first; nothing after it is ours
			}
			inEntry = line == "[Desktop Entry]"
			continue
		}

		if !inEntry {
			continue
		}

		// Split on the FIRST "=" only: Exec values may contain more of them.
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)

		switch strings.TrimSpace(key) {
		case "Name":
			e.Name = value
			e.NameLower = strings.ToLower(e.Name)
		case "Exec":
			e.Exec = value
		case "Comment":
			e.Comment = value
		case "GenericName":
			e.GenericName = value
		case "Keywords":
			e.Keywords = splitList(value)
		case "StartupWMClass":
			e.StartupWMClass = value
		case "Type":
			e.Type = value
		case "NoDisplay":
			e.NoDisplay = value == "true"
		case "Hidden":
			e.Hidden = value == "true"
		case "Terminal":
			e.Terminal = value == "true"
		case "StartupNotify":
			e.StartupNotify = value == "true"
		case "Categories":
			e.Categories = splitList(value)
		}
	}
	e.Program = programOf(e.Exec)
	return e
}

// splitList turns a desktop-file list such as "A;B;" into ["A" "B"]. The
// trailing ";" the spec asks for would otherwise leave an empty last piece.
func splitList(value string) []string {
	var out []string
	for _, v := range strings.Split(value, ";") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
