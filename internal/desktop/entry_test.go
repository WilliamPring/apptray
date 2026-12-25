package desktop

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseFile(t *testing.T) {
	got, err := ParseFile("testdata/sample.desktop")
	if err != nil {
		t.Fatalf("ParseFile returned error: %v", err)
	}

	want := Entry{
		ID:        "sample",     // basename of the path, minus ".desktop"
		Name:      "Sample App", // not "Application Exemple", not "New Window"
		Exec:      "sample --flag %U",
		NameLower: "sample app",
		Comment:   "Just a sample",
		// Translations (GenericName[fr]) are skipped, like Name[fr].
		GenericName: "Sample Viewer",
		Keywords:    []string{"Demo", "Patchbay"},
		Type:        "Application",

		Categories: []string{"Utility", "Network"},
		Program:    "sample", // what Exec runs, for search and window matching
	}
	// `got != want` no longer compiles: Entry now holds a slice, and slices
	// can't be compared with ==. reflect.DeepEqual compares contents instead.
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseFileMissing(t *testing.T) {
	_, err := ParseFile("testdata/does-not-exist.desktop")
	if err == nil {
		t.Fatal("expected an error for a missing file, got nil")
	}
}

func TestParseFileStartupNotify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "firefox.desktop")
	body := "[Desktop Entry]\nType=Application\nName=Firefox\nExec=firefox %u\nStartupNotify=true\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := ParseFile(path)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if !e.StartupNotify {
		t.Error("StartupNotify=true was not read")
	}
}

func TestParseStopsAtTheNextSection(t *testing.T) {
	// An action's Name and Exec must never overwrite the app's own, even
	// when the action's header has an "=" in it, which once looked like a
	// translated key to the fast path that skips those.
	got := Parse(`[Desktop Entry]
Name=Editor
Name[de]=Bearbeiter
Exec=/usr/bin/editor %F
[Desktop Action x=y]
Name=New Window
Exec=/usr/bin/editor --new
`)
	if got.Name != "Editor" || got.Exec != "/usr/bin/editor %F" || got.Program != "editor" {
		t.Errorf("got Name %q, Exec %q, Program %q; want Editor, its own Exec, editor", got.Name, got.Exec, got.Program)
	}
}

func TestParseIgnoresWhatComesBeforeTheEntry(t *testing.T) {
	got := Parse("Name=Stray\n[Desktop Entry]\r\nName = Spaced \r\nType=Application\r\n")
	if got.Name != "Spaced" || got.Type != "Application" {
		t.Errorf("got Name %q, Type %q; want Spaced, Application", got.Name, got.Type)
	}
}
