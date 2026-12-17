// Package store keeps what apptray learns on screen: the apps you pin, the
// tags you add from the window and the commands you run.
//
// It is deliberately separate from internal/config. apptray.conf is yours: you
// write it by hand, and apptray never rewrites it, so your comments and order
// survive. This file is apptray's: it is machine-written, saved after every
// change, and lives under $XDG_STATE_HOME, the XDG home for exactly this kind
// of data.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Store holds the pins and tags, and the file they are saved to.
//
// Every method that changes something saves straight away, so nothing is lost
// when the launcher closes, which it does after every launch.
type Store struct {
	path string // "" means in memory only: nothing is ever written
	data data
}

// data is the on-disk shape. Tags maps group -> app IDs, the same shape as
// [groups] in apptray.conf, so the two read alike.
type data struct {
	Pins []string            `json:"pins,omitempty"`
	Tags map[string][]string `json:"tags,omitempty"`
	Runs []string            `json:"runs,omitempty"` // commands run, most recent first
}

// maxRuns is how many commands the run history keeps. Old ones drop off the
// end, so the file and the Run tab stay short.
const maxRuns = 50

// DefaultPath returns $XDG_STATE_HOME/apptray/state.json, falling back to
// ~/.local/state/apptray/state.json, or "" if neither can be determined.
func DefaultPath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "apptray", "state.json")
}

// Memory returns an empty store that never touches the disk. Tests use it.
func Memory() *Store {
	return &Store{data: data{Tags: map[string][]string{}}}
}

// Load reads path. Like config.Load, a file that does not exist is not an
// error: nothing has been pinned or tagged yet. A file that exists but cannot
// be read or parsed is an error; carrying on would overwrite it at the next
// save and lose every pin and tag in it.
func Load(path string) (*Store, error) {
	s := Memory()
	s.path = path
	if path == "" {
		return s, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if s.data.Tags == nil {
		s.data.Tags = map[string][]string{} // a file with no "tags" key
	}
	return s, nil
}

// Pinned reports whether id is pinned.
func (s *Store) Pinned(id string) bool {
	return slices.Contains(s.data.Pins, id)
}

// TogglePin pins id, or unpins it if it was pinned, and saves. It reports
// whether id is pinned afterwards.
func (s *Store) TogglePin(id string) (bool, error) {
	if i := slices.Index(s.data.Pins, id); i >= 0 {
		s.data.Pins = slices.Delete(s.data.Pins, i, i+1)
		return false, s.save()
	}
	s.data.Pins = append(s.data.Pins, id)
	return true, s.save()
}

// Tags returns the groups id was tagged with on screen, sorted.
func (s *Store) Tags(id string) []string {
	var groups []string
	for group, ids := range s.data.Tags {
		if slices.Contains(ids, id) {
			groups = append(groups, group)
		}
	}
	slices.Sort(groups) // map order is random
	return groups
}

// HasTag reports whether id was tagged with group on screen.
func (s *Store) HasTag(id, group string) bool {
	return slices.Contains(s.data.Tags[group], id)
}

// ToggleTag adds id to group, or removes it if it was there, and saves. It
// reports whether id is in group afterwards. A group left empty is deleted,
// so it disappears from the Categories tab.
func (s *Store) ToggleTag(id, group string) (bool, error) {
	ids := s.data.Tags[group]
	if i := slices.Index(ids, id); i >= 0 {
		ids = slices.Delete(ids, i, i+1)
		if len(ids) == 0 {
			delete(s.data.Tags, group)
		} else {
			s.data.Tags[group] = ids
		}
		return false, s.save()
	}
	s.data.Tags[group] = append(ids, id)
	return true, s.save()
}

// Runs returns the commands run from the window, most recent first.
func (s *Store) Runs() []string {
	return slices.Clone(s.data.Runs) // a copy: callers must not edit the store
}

// RecordRun puts line at the front of the run history and saves. Running a
// command again moves it back to the front rather than listing it twice.
func (s *Store) RecordRun(line string) error {
	if i := slices.Index(s.data.Runs, line); i >= 0 {
		s.data.Runs = slices.Delete(s.data.Runs, i, i+1)
	}
	s.data.Runs = slices.Insert(s.data.Runs, 0, line)
	if len(s.data.Runs) > maxRuns {
		s.data.Runs = s.data.Runs[:maxRuns]
	}
	return s.save()
}

// save writes the whole file, atomically: into a temporary file next to it,
// then renamed over it. A rename within one directory either happens or does
// not, so a crash mid-write leaves the old file intact, never half a file.
func (s *Store) save() error {
	if s.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once the rename has happened
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
