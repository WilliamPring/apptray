package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadMissingFileIsEmpty(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Pinned("firefox") || len(s.Tags("firefox")) != 0 {
		t.Errorf("a missing file should load as an empty store")
	}
}

func TestLoadCorruptFileIsAnError(t *testing.T) {
	// Carrying on with an empty store would overwrite the file at the next
	// save, losing every pin and tag in it.
	path := filepath.Join(t.TempDir(), "state.json")
	os.WriteFile(path, []byte("{not json"), 0o644)
	if _, err := Load(path); err == nil {
		t.Error("expected an error for a corrupt file")
	}
}

func TestPinsAndTagsSurviveAReload(t *testing.T) {
	// The launcher closes after every launch, so a change only counts if it
	// is on disk by the time the method returns.
	path := filepath.Join(t.TempDir(), "sub", "state.json") // dir created on save
	s, _ := Load(path)

	if pinned, err := s.TogglePin("firefox"); err != nil || !pinned {
		t.Fatalf("TogglePin = %v, %v; want true, nil", pinned, err)
	}
	s.ToggleTag("code", "Work")
	s.ToggleTag("slack", "Work")
	s.ToggleTag("slack", "Chat")

	again, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !again.Pinned("firefox") {
		t.Error("pin lost on reload")
	}
	if got, want := again.Tags("slack"), []string{"Chat", "Work"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Tags(slack) = %v, want %v (sorted)", got, want)
	}
}

func TestTogglesUndo(t *testing.T) {
	s := Memory()

	s.TogglePin("firefox")
	if pinned, _ := s.TogglePin("firefox"); pinned || s.Pinned("firefox") {
		t.Error("a second TogglePin should unpin")
	}

	s.ToggleTag("code", "Work")
	if in, _ := s.ToggleTag("code", "Work"); in || s.HasTag("code", "Work") {
		t.Error("a second ToggleTag should untag")
	}
	if _, ok := s.data.Tags["Work"]; ok {
		t.Error("a group left empty should be deleted")
	}
}

func TestRunHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, _ := Load(path)
	s.RecordRun("htop")
	s.RecordRun("git status")
	s.RecordRun("htop") // again: back to the front, not listed twice

	again, _ := Load(path)
	if got, want := again.Runs(), []string{"htop", "git status"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Runs() = %q, want %q", got, want)
	}

	for i := range maxRuns + 10 {
		s.RecordRun(string(rune('a'+i%26)) + string(rune('a'+i/26)))
	}
	if n := len(s.Runs()); n != maxRuns {
		t.Errorf("history holds %d commands, want it capped at %d", n, maxRuns)
	}
}
