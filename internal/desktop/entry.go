package desktop

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Entry is the small part of a .desktop file we care about.
type Entry struct {
	ID      string
	Name    string
	Exec    string
	// NameLower is the lowercase version of Name, precomputed for search performance.
	NameLower string
	Comment string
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
	// authors say so: how a window is told apart as this app's (see OwnsWindow).
	StartupWMClass string
	// StartupNotify is "StartupNotify=true": the app tells the window
	// manager when its window appears. Launch uses that to have i3 open it
	// on the workspace you launched it from.
	StartupNotify bool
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
	f, err := os.Open(path)
	if err != nil {
		return Entry{}, err // missing/unreadable file: report it, don't panic
	}
	defer f.Close() // runs when ParseFile returns, however it returns

	e := Entry{ID: strings.TrimSuffix(filepath.Base(path), ".desktop")}
	inEntry := false // are we currently inside the [Desktop Entry] section?

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Skip blank lines and comments.
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// A section header such as [Desktop Entry] or [Desktop Action new-window].
		if strings.HasPrefix(line, "[") {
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

		// "Name[fr]" is a different key than "Name", so translations are skipped.
		switch strings.TrimSpace(key) {
		case "Name":
			e.Name = strings.TrimSpace(value)
			e.NameLower = strings.ToLower(e.Name)
		case "Exec":
			e.Exec = strings.TrimSpace(value)
		case "Comment":
			e.Comment = strings.TrimSpace(value)
		case "GenericName":
			e.GenericName = strings.TrimSpace(value)
		case "Keywords":
			e.Keywords = splitList(value)
		case "StartupWMClass":
			e.StartupWMClass = strings.TrimSpace(value)
		case "Type":
			e.Type = strings.TrimSpace(value)
		case "NoDisplay":
			e.NoDisplay = strings.TrimSpace(value) == "true"
		case "Hidden":
			e.Hidden = strings.TrimSpace(value) == "true"
		case "Terminal":
			e.Terminal = strings.TrimSpace(value) == "true"
		case "StartupNotify":
			e.StartupNotify = strings.TrimSpace(value) == "true"
		case "Categories":
			e.Categories = splitList(value)
		}
	}

	// Scan() returns false on both "end of file" and "read error".
	// scanner.Err() tells them apart (nil means a normal end).
	return e, scanner.Err()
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
