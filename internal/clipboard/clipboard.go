package clipboard

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ClipEntry is one clipboard snapshot.
type ClipEntry struct {
	Text      string `json:"text"`
	Timestamp int64  `json:"timestamp"`
}

// ClipboardHistory manages the clipboard history file.
type ClipboardHistory struct {
	path    string
	Entries []ClipEntry `json:"entries"`
}

// NewClipboardHistory opens or creates the clipboard history file.
func NewClipboardHistory(path string) *ClipboardHistory {
	h := &ClipboardHistory{path: path, Entries: []ClipEntry{}}
	if err := h.load(); err != nil && !os.IsNotExist(err) {
		return h
	}
	return h
}

func (h *ClipboardHistory) load() error {
	if h.path == "" {
		return nil
	}
	data, err := os.ReadFile(h.path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		h.Entries = []ClipEntry{}
		return nil
	}
	return json.Unmarshal(data, &h.Entries)
}

// Save writes the current entries to disk.
func (h *ClipboardHistory) Save() error {
	if h.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(h.Entries, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(h.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".clip-history-*.json")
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

// Append adds a clipboard entry if it differs from the last.
func (h *ClipboardHistory) Append(text string) error {
	if len(h.Entries) > 0 && h.Entries[len(h.Entries)-1].Text == text {
		return nil
	}
	h.Entries = append(h.Entries, ClipEntry{Text: text, Timestamp: time.Now().Unix()})
	return h.save()
}

// Trim limits the history to n entries, keeping most recent.
func (h *ClipboardHistory) Trim(n int) {
	if n <= 0 || len(h.Entries) <= n {
		return
	}
	h.Entries = h.Entries[len(h.Entries)-n:]
}

func (h *ClipboardHistory) save() error {
	return h.Save()
}

// History returns the n most recent entries.
func (h *ClipboardHistory) History(n int) []ClipEntry {
	if n <= 0 {
		return []ClipEntry{}
	}
	if n > len(h.Entries) {
		n = len(h.Entries)
	}
	result := make([]ClipEntry, n)
	copy(result, h.Entries[len(h.Entries)-n:])
	return result
}

// GetClipboard reads the current X11 clipboard via xclip or xsel.
func GetClipboard() (string, error) {
	for _, cmd := range []string{"xclip", "xsel"} {
		if _, err := exec.LookPath(cmd); err != nil {
			continue
		}
		args := []string{"-selection", "clipboard", "-o"}
		if cmd == "xsel" {
			args = []string{"-o"}
		}
		out, err := exec.Command(cmd, args...).Output()
		if err == nil {
			return strings.TrimSpace(string(out)), nil
		}
	}
	return "", nil
}

// SetClipboard writes text to the X11 clipboard via xclip or xsel.
func SetClipboard(text string) error {
	for _, cmd := range []string{"xclip", "xsel"} {
		if _, err := exec.LookPath(cmd); err != nil {
			continue
		}
		args := []string{"-selection", "clipboard", "-i"}
		if cmd == "xsel" {
			args = []string{"-i"}
		}
		c := exec.Command(cmd, args...)
		c.Stdin = strings.NewReader(text)
		return c.Run()
	}
	return nil
}
