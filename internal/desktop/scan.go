package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DefaultDirs returns the folders where Linux keeps .desktop files, highest
// priority first: Scan keeps the first entry it sees for a given ID, and a
// user's copy of an app is meant to override the system one.
//
// They are the XDG base directories, each with "applications" appended:
//
//  1. $XDG_DATA_HOME, default ~/.local/share: apps you installed yourself
//  2. every folder in $XDG_DATA_DIRS, default /usr/local/share:/usr/share
//  3. the Flatpak and Snap folders, in case the session never added them to
//     $XDG_DATA_DIRS (a common gap when X is started with startx, which skips
//     the login scripts that do)
//
// A folder listed twice is kept once, at its first, highest-priority place.
// Folders that do not exist are fine: Scan skips them.
func DefaultDirs() []string {
	home, _ := os.UserHomeDir() // "" if unknown: the home-based folders drop out

	var bases []string
	if dataHome := os.Getenv("XDG_DATA_HOME"); dataHome != "" {
		bases = append(bases, dataHome)
	} else if home != "" {
		bases = append(bases, filepath.Join(home, ".local", "share"))
	}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	bases = append(bases, filepath.SplitList(dataDirs)...)
	if home != "" {
		bases = append(bases, filepath.Join(home, ".local", "share", "flatpak", "exports", "share"))
	}
	bases = append(bases, "/var/lib/flatpak/exports/share")

	var dirs []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir = filepath.Clean(dir); !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	for _, base := range bases {
		if base != "" {
			add(filepath.Join(base, "applications"))
		}
	}
	add("/var/lib/snapd/desktop/applications") // Snap's, not under a share/ folder
	return dirs
}

// Scan parses every .desktop file in dirs and returns the entries sorted by name.
// When the same ID appears in several dirs, the first one wins.
func Scan(dirs []string) ([]Entry, error) {
	var entries []Entry
	seen := make(map[string]bool)

	for _, dir := range dirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			// A folder that doesn't exist (e.g. no ~/.local/share/applications) is fine.
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err // anything else (permissions...) is a real problem
		}

		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(file.Name(), ".desktop") {
				continue
			}

			e, err := ParseFile(filepath.Join(dir, file.Name()))
			if err != nil {
				continue // unreadable: skip it, and let a lower dir's copy show
			}
			if seen[e.ID] {
				continue // an earlier (higher priority) dir already decided this ID
			}
			// Claim the ID before deciding whether to show it. A user hides a
			// system app by putting a copy in ~/.local with Hidden=true (often
			// with no Name at all); that copy must still shadow the system one,
			// or the app the user hid comes straight back.
			seen[e.ID] = true
			if e.Name == "" || !e.ShouldShow() {
				continue // nameless or not meant for menus: skip it
			}
			entries = append(entries, e)
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries, nil
}
