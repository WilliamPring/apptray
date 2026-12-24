// Package history tracks recent app launches.
package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// LaunchRecord represents a single app launch.
type LaunchRecord struct {
	App     string `json:"app"`     // app ID
	Exec    string `json:"exec"`    // command/executable path
	Timestamp int64 `json:"timestamp"` // Unix timestamp
}

// LaunchHistory manages the launch history file.
type LaunchHistory struct {
	path   string
	Records []LaunchRecord `json:"records"`
}

const maxHistory = 50 // default max entries; trimmed to config.HistorySize

// NewLaunchHistory opens or creates the launch history file at path.
// If the file doesn't exist, it returns a new empty LaunchHistory.
func NewLaunchHistory(path string) (*LaunchHistory, error) {
	h := &LaunchHistory{path: path, Records: []LaunchRecord{}}

	if err := h.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return h, nil
}

// load reads the history file into Records.
func (h *LaunchHistory) load() error {
	if h.path == "" {
		return nil
	}
	data, err := os.ReadFile(h.path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		h.Records = []LaunchRecord{}
		return nil
	}
	return json.Unmarshal(data, &h.Records)
}

// Save writes the current Records to disk.
func (h *LaunchHistory) Save() error {
	if h.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(h.Records, "", "  ")
	if err != nil {
		return err
	}
	dir := h.dirname()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".launch-history-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), h.path)
}

// dirname returns the directory for the history file.
func (h *LaunchHistory) dirname() string {
	return filepath.Dir(h.path)
}

// Append records a new launch.
func (h *LaunchHistory) Append(app, exec string) error {
	now := time.Now().Unix()
	h.Records = append(h.Records, LaunchRecord{
		App:     app,
		Exec:    exec,
		Timestamp: now,
	})
	h.trim()
	return h.save()
}

// trim reduces history to maxHistory entries, keeping most recent.
func (h *LaunchHistory) trim() {
	if len(h.Records) > maxHistory {
		h.Records = h.Records[len(h.Records)-maxHistory:]
	}
}

// save writes the current records to disk.
func (h *LaunchHistory) save() error {
	if h.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(h.Records, "", "  ")
	if err != nil {
		return err
	}
	dir := h.dirname()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".launch-history-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), h.path)
}

// Recent returns the n most recent launch records.
func (h *LaunchHistory) Recent(n int) []LaunchRecord {
	if n <= 0 {
		return []LaunchRecord{}
	}
	if n > len(h.Records) {
		n = len(h.Records)
	}
	// Return most recent first
	result := make([]LaunchRecord, n)
	copy(result, h.Records[len(h.Records)-n:])
	slices.Reverse(result)
	return result
}

// TopUsed returns the n most frequently launched apps.
func (h *LaunchHistory) TopUsed(n int) []LaunchRecord {
	if n <= 0 {
		return []LaunchRecord{}
	}
	if len(h.Records) == 0 {
		return []LaunchRecord{}
	}

	// Count occurrences
	counts := make(map[string]int)
	for _, r := range h.Records {
		counts[r.App]++
	}

	// Sort by count (descending)
	type entry struct {
		app  string
		count int
	}
	entries := make([]entry, 0, len(counts))
	for app, count := range counts {
		entries = append(entries, entry{app, count})
	}
	slices.SortFunc(entries, func(a, b entry) int {
		if a.count == b.count {
			return 0
		}
		if a.count > b.count {
			return 1
		}
		return -1
	})

	// Take top n and convert to LaunchRecords (using most recent timestamp for each)
	result := make([]LaunchRecord, 0, min(n, len(entries)))
	seen := make(map[string]bool)
	for i := len(entries) - 1; i >= 0 && len(result) < n; i-- {
		app := entries[i].app
		if seen[app] {
			continue
		}
		seen[app] = true
		// Find most recent record for this app
		for j := len(h.Records) - 1; j >= 0; j-- {
			if h.Records[j].App == app {
				result = append(result, h.Records[j])
				break
			}
		}
	}
	return result
}

// Count returns the number of records in history.
func (h *LaunchHistory) Count() int {
	return len(h.Records)
}
