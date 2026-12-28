package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
//
// A folder that does not exist is skipped quietly. One that exists but cannot
// be read (no permission, a file where a folder should be) is skipped too,
// and named in the error, which is a warning: the entries from every other
// folder are still returned. One bad entry in $XDG_DATA_DIRS must never leave
// you without a launcher.
//
// The files are read in parallel: a few hundred of them, read at every
// start, before the window can show anything. Which copy of an ID wins is
// still decided in dir order, afterwards, exactly as a one-by-one scan would.
func Scan(dirs []string) ([]Entry, error) {
	var paths []string
	var skipped []error
	for _, dir := range dirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			// A folder that doesn't exist (e.g. no ~/.local/share/applications) is fine.
			if !errors.Is(err, fs.ErrNotExist) {
				skipped = append(skipped, err) // "open /x: permission denied"
			}
			continue
		}
		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(file.Name(), ".desktop") {
				continue
			}
			paths = append(paths, filepath.Join(dir, file.Name()))
		}
	}

	parsed := make([]Entry, len(paths))
	failed := make([]bool, len(paths))
	var next atomic.Int64 // the next path to parse, shared by the workers
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), max(len(paths)/16, 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := int(next.Add(1) - 1); i < len(paths); i = int(next.Add(1) - 1) {
				e, err := ParseFile(paths[i])
				parsed[i], failed[i] = e, err != nil
			}
		}()
	}
	wg.Wait()

	var entries []Entry
	seen := make(map[string]bool, len(paths))
	for i, e := range parsed {
		if failed[i] {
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

	// Stable, so two apps with the same name keep dir order between runs.
	slices.SortStableFunc(entries, func(a, b Entry) int { return strings.Compare(a.NameLower, b.NameLower) })
	return entries, errors.Join(skipped...)
}
