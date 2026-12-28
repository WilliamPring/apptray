// Package store keeps what apptray learns as you use it: the apps you pin,
// the tags you add from the window, the commands you run and when you last
// launched each app.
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
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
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

	// Launches holds, per app ID, when it was last launched (Unix seconds,
	// oldest first, at most maxLaunches). It is what Frecency scores.
	Launches map[string][]int64 `json:"launches,omitempty"`
}

// maxLaunches is how many launch times are kept per app: enough to tell a
// daily app from one opened once, few enough that the file stays small.
const maxLaunches = 10

// maxRuns is how many commands the run history keeps. Old ones drop off the
// end, so the file and the command list stay short.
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
	return &Store{data: data{Tags: map[string][]string{}, Launches: map[string][]int64{}}}
}

// Load reads path. Like config.Load, a file that does not exist is not an
// error: nothing has been pinned or tagged yet. A file that exists but cannot
// be read or parsed is an error; carrying on would overwrite it at the next
// save and lose every pin and tag in it. Open is what apptray starts with: it
// deals with those errors rather than stopping.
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
		return nil, fmt.Errorf("%s: %w: %w", path, errDamaged, err)
	}
	if s.data.Tags == nil {
		s.data.Tags = map[string][]string{} // a file with no "tags" key
	}
	if s.data.Launches == nil {
		s.data.Launches = map[string][]int64{} // a file from before launches were kept
	}
	return s, nil
}

// errDamaged marks a state file that was read but could not be parsed.
var errDamaged = errors.New("not a state file apptray can read")

// Open is Load for starting apptray, which must open whatever shape the file
// is in: a launcher that will not start over a bad file is worse than one that
// forgets your pins. The error it returns is a warning, for the window to
// show; the store is always usable.
//
//   - A file that cannot be parsed (a hand edit gone wrong, a crash halfway
//     through a save) is moved aside to state.json.bad-<when>, so nothing in
//     it is lost, and apptray starts afresh in its place.
//   - A file that cannot be read at all, or moved aside, is left alone, and
//     the store lives in memory only: this session's pins and launches are
//     not saved, rather than overwriting a file that may still be good.
func Open(path string, now time.Time) (*Store, error) {
	s, err := Load(path)
	switch {
	case err == nil:
		return s, nil
	case errors.Is(err, errDamaged):
		bad := path + ".bad-" + now.Format("20060102-150405")
		if rerr := os.Rename(path, bad); rerr != nil {
			return Memory(), fmt.Errorf("saved pins and tags are damaged, and could not be moved aside (%v): nothing is saved this time", rerr)
		}
		fresh, _ := Load(path) // nothing there now: an empty store that saves to path
		return fresh, fmt.Errorf("saved pins and tags were damaged: moved to %s, starting afresh", bad)
	default:
		return Memory(), fmt.Errorf("could not read saved pins and tags (%v): nothing is saved this time", err)
	}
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

// RecordLaunch notes that id was launched at now, and saves.
func (s *Store) RecordLaunch(id string, now time.Time) error {
	times := append(s.data.Launches[id], now.Unix())
	if len(times) > maxLaunches {
		times = times[len(times)-maxLaunches:] // drop the oldest
	}
	s.data.Launches[id] = times
	return s.save()
}

// Frecency scores how much id is used using the formula:
// log(launch_count + 1) * exp(-days_since_last / 7)
// This gives higher scores to apps that are both frequently used and recently used.
// 0 means never launched from apptray.
func (s *Store) Frecency(id string, now time.Time) float64 {
	times := s.data.Launches[id]
	if len(times) == 0 {
		return 0
	}

	// Count launches (up to maxLaunches stored)
	launchCount := float64(len(times))

	// Find most recent launch time
	var lastLaunch int64
	for _, t := range times {
		if t > lastLaunch {
			lastLaunch = t
		}
	}

	// Calculate days since last launch
	daysSinceLast := now.Sub(time.Unix(lastLaunch, 0)).Hours() / 24

	// Apply formula: log(launch_count + 1) * exp(-days_since_last / 7)
	return math.Log(launchCount+1) * math.Exp(-daysSinceLast/7)
}

// Frecencies computes the frecency score for every id in one pass. This is
// faster than calling Frecency repeatedly when many apps need scores (e.g.
// when ranking the entire app list). The result is indexed by id; apps not in
// ids get score 0.
func (s *Store) Frecencies(ids []string, now time.Time) map[string]float64 {
	scores := make(map[string]float64, len(ids))
	for _, id := range ids {
		scores[id] = s.Frecency(id, now)
	}
	return scores
}

// MostUsedApps returns the top n app IDs sorted by frecency, most used first.
// Apps never launched get score 0 and are sorted alphabetically among themselves.
func (s *Store) MostUsedApps(n int, now time.Time) []string {
	// Collect all app IDs with their frecency scores
	type appScore struct {
		id       string
		frecency float64
	}
	var apps []appScore
	for id, times := range s.data.Launches {
		if len(times) > 0 {
			apps = append(apps, appScore{id, s.Frecency(id, now)})
		}
	}

	// Sort by frecency (descending), then alphabetically for ties
	slices.SortStableFunc(apps, func(a, b appScore) int {
		if a.frecency != b.frecency {
			if a.frecency > b.frecency {
				return -1
			}
			return 1
		}
		return strings.Compare(a.id, b.id)
	})

	// Take top n
	result := make([]string, 0, n)
	for i := 0; i < len(apps) && i < n; i++ {
		result = append(result, apps[i].id)
	}
	return result
}

const day = 24 * time.Hour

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
	// On disk before the rename makes it the state file: otherwise a crash
	// soon after can leave the new name pointing at an empty file.
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
