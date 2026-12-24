package history

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppendAndRecent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	h, err := NewLaunchHistory(path)
	if err != nil {
		t.Fatalf("NewLaunchHistory: %v", err)
	}
	defer os.Remove(path)

	if err := h.Append("firefox", "/usr/bin/firefox"); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if err := h.Append("terminal", "/usr/bin/xterm"); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if err := h.Append("firefox", "/usr/bin/firefox"); err != nil {
		t.Fatalf("Append: %v", err)
	}

	recent := h.Recent(2)
	if len(recent) != 2 {
		t.Fatalf("Recent(2): got %d records, want 2", len(recent))
	}
	// Most recent first
	if recent[0].App != "firefox" {
		t.Errorf("Recent[0].App = %q, want firefox", recent[0].App)
	}
	if recent[1].App != "terminal" {
		t.Errorf("Recent[1].App = %q, want terminal", recent[1].App)
	}
}

func TestTopUsed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	h, err := NewLaunchHistory(path)
	if err != nil {
		t.Fatalf("NewLaunchHistory: %v", err)
	}
	defer os.Remove(path)

	// firefox 3 times, terminal 2 times, code 1 time
	for i := 0; i < 3; i++ {
		if err := h.Append("firefox", "/usr/bin/firefox"); err != nil {
			t.Fatalf("Append firefox: %v", err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := h.Append("terminal", "/usr/bin/xterm"); err != nil {
			t.Fatalf("Append terminal: %v", err)
		}
	}
	if err := h.Append("code", "/usr/bin/code"); err != nil {
		t.Fatalf("Append code: %v", err)
	}

	top := h.TopUsed(2)
	if len(top) != 2 {
		t.Fatalf("TopUsed(2): got %d records, want 2", len(top))
	}
	// firefox most used
	if top[0].App != "firefox" {
		t.Errorf("TopUsed[0].App = %q, want firefox", top[0].App)
	}
	if top[1].App != "terminal" {
		t.Errorf("TopUsed[1].App = %q, want terminal", top[1].App)
	}
}

func TestSaveLoadRoundtrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")

	// Create and save
	h1, err := NewLaunchHistory(path)
	if err != nil {
		t.Fatalf("NewLaunchHistory: %v", err)
	}
	if err := h1.Append("firefox", "/usr/bin/firefox"); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if err := h1.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Load back
	h2, err := NewLaunchHistory(path)
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if len(h2.Records) != 1 {
		t.Errorf("Reload: got %d records, want 1", len(h2.Records))
	}
	if h2.Records[0].App != "firefox" {
		t.Errorf("Reload: App = %q, want firefox", h2.Records[0].App)
	}
}

func TestEmptyHistory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	h, err := NewLaunchHistory(path)
	if err != nil {
		t.Fatalf("NewLaunchHistory: %v", err)
	}

	recent := h.Recent(5)
	if len(recent) != 0 {
		t.Errorf("Recent on empty: got %d records, want 0", len(recent))
	}
	top := h.TopUsed(5)
	if len(top) != 0 {
		t.Errorf("TopUsed on empty: got %d records, want 0", len(top))
	}
}