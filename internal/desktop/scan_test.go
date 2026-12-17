package desktop

import (
	"slices"
	"testing"
)

func TestScan(t *testing.T) {
	// "testdata/nope" doesn't exist: Scan must skip it, not fail.
	// testdata/hidden.desktop has NoDisplay=true, and testdata/settings.desktop
	// is in the Settings category: both must be filtered out.
	got, err := Scan([]string{"testdata", "testdata/nope"})
	if err != nil {
		t.Fatalf("Scan returned error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1: %+v", len(got), got)
	}
	if got[0].Name != "Sample App" {
		t.Errorf("got name %q, want %q", got[0].Name, "Sample App")
	}
}

func TestScanUserCopyHidesSystemApp(t *testing.T) {
	// testdata/user/sample.desktop is the freedesktop way to hide an app: a
	// copy in a higher-priority dir holding nothing but Hidden=true. It has no
	// Name, so it is never shown itself, but it must still shadow
	// testdata/sample.desktop rather than let the system copy through.
	got, err := Scan([]string{"testdata/user", "testdata"})
	if err != nil {
		t.Fatalf("Scan returned error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %d entries, want 0: the user's Hidden copy should hide Sample App: %+v", len(got), got)
	}
}

func TestDefaultDirs(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_DATA_DIRS", "/usr/share:/opt/extra/share:/usr/share/")

	want := []string{
		"/home/me/.local/share/applications", // the user's own come first
		"/usr/share/applications",
		"/opt/extra/share/applications",
		// "/usr/share/" again is dropped: already listed
		"/home/me/.local/share/flatpak/exports/share/applications",
		"/var/lib/flatpak/exports/share/applications",
		"/var/lib/snapd/desktop/applications",
	}
	if got := DefaultDirs(); !slices.Equal(got, want) {
		t.Errorf("DefaultDirs() =\n%q\nwant\n%q", got, want)
	}

	// Unset XDG_DATA_DIRS means the spec's default; XDG_DATA_HOME overrides ~/.local/share.
	t.Setenv("XDG_DATA_DIRS", "")
	t.Setenv("XDG_DATA_HOME", "/data")
	got := DefaultDirs()
	if got[0] != "/data/applications" || got[1] != "/usr/local/share/applications" || got[2] != "/usr/share/applications" {
		t.Errorf("DefaultDirs() with defaults = %q", got)
	}
}
