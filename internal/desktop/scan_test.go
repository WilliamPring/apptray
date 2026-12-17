package desktop

import "testing"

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
