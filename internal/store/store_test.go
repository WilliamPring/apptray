package store

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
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

func TestOpenMovesADamagedFileAside(t *testing.T) {
	// apptray must start whatever the file holds. A file it cannot parse
	// (here, the empty file a crash mid-save can leave) is kept under
	// another name, and a fresh store takes its place and saves as usual.
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 15, 30, 0, 0, time.Local)
	s, err := Open(path, now)
	bad := path + ".bad-20261227-153000"
	if err == nil || !strings.Contains(err.Error(), bad) {
		t.Errorf("Open error = %v, want a warning naming %s", err, bad)
	}
	if _, statErr := os.Stat(bad); statErr != nil {
		t.Errorf("the damaged file was not kept: %v", statErr)
	}
	if _, err := s.TogglePin("firefox"); err != nil {
		t.Fatalf("the fresh store cannot save: %v", err)
	}
	if again, err := Load(path); err != nil || !again.Pinned("firefox") {
		t.Errorf("after a pin, Load = %v; want the pin saved in a new %s", err, path)
	}
}

func TestOpenFallsBackToMemoryWhenUnreadable(t *testing.T) {
	// A file that cannot be read is left alone, and nothing overwrites it.
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.Mkdir(path, 0o755); err != nil { // a folder where the file should be
		t.Fatal(err)
	}
	s, err := Open(path, time.Now())
	if err == nil {
		t.Error("want a warning that nothing is saved this time")
	}
	if _, err := s.TogglePin("firefox"); err != nil || !s.Pinned("firefox") {
		t.Errorf("the in-memory store should still work: %v", err)
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Error("what was at the path was replaced")
	}
}

func TestOpenGoodFileHasNoWarning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, _ := Load(path)
	s.TogglePin("firefox")
	again, err := Open(path, time.Now())
	if err != nil || !again.Pinned("firefox") {
		t.Errorf("Open = %v, pinned %v; want the saved pin and no warning", err, again.Pinned("firefox"))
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

func TestFrecency(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, _ := Load(path)
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	ago := func(days int) time.Time { return now.Add(-time.Duration(days) * 24 * time.Hour) }

	// Opened every morning this week...
	for d := range 5 {
		s.RecordLaunch("firefox", ago(d))
	}
	// ...versus often, but last spring.
	for range 8 {
		s.RecordLaunch("gimp", ago(200))
	}

	again, _ := Load(path) // launches are saved as they happen
	if f, g := again.Frecency("firefox", now), again.Frecency("gimp", now); f <= g {
		t.Errorf("firefox %f should outscore gimp %f: recent use beats old use", f, g)
	}
	if got := again.Frecency("firefox", now); got <= 0 {
		t.Errorf("Frecency(firefox) = %f, want positive (five launches within four days)", got)
	}
	if got := again.Frecency("never", now); got != 0 {
		t.Errorf("an app never launched scores %f, want 0", got)
	}

	for range maxLaunches + 5 {
		s.RecordLaunch("vlc", now)
	}
	// VLC was launched many times just now, so its frecency should be higher than firefox
	if vlc := s.Frecency("vlc", now); vlc <= 0 {
		t.Errorf("Frecency(vlc) = %f, want positive (many recent launches)", vlc)
	}
}
