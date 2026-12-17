package spawn

import (
	"os"
	"path/filepath"
	"slices"
)

// Programs lists the executables in the directories of path (a $PATH
// value), by name, sorted, each once: what dmenu_run offers. When a name is
// in several directories the first wins, as it does for the shell.
//
// Directories that are missing or unreadable are skipped: a stale $PATH
// entry is common and never worth failing over.
func Programs(path string) []string {
	seen := map[string]bool{}
	var names []string
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			name := f.Name()
			if seen[name] || !executable(filepath.Join(dir, name)) {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// executable reports whether path is a regular file someone may execute.
// os.Stat follows symlinks, which matters: much of /usr/bin is links.
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
