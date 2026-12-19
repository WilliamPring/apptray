package single

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// sockPath is a socket path short enough for macOS, whose limit (104 bytes)
// t.TempDir's long paths can pass.
func sockPath(t *testing.T) string {
	dir, err := os.MkdirTemp("", "st")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "a.sock")
}

func TestSecondClaimSendsItsRequest(t *testing.T) {
	path := sockPath(t)
	first, err := Claim(path, "search")
	if err != nil || first == nil {
		t.Fatalf("first Claim = %v, %v; want an instance", first, err)
	}
	defer first.Release()

	for _, mode := range []string{"windows", "run"} {
		second, err := Claim(path, mode)
		if err != nil || second != nil {
			t.Fatalf("Claim(%q) = %v, %v; want nil, nil", mode, second, err)
		}
		select {
		case got := <-first.Requests:
			if got != mode {
				t.Errorf("first instance got %q, want %q", got, mode)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("first instance never got %q", mode)
		}
	}
}

func TestClaimAfterRelease(t *testing.T) {
	path := sockPath(t)
	first, err := Claim(path, "search")
	if err != nil || first == nil {
		t.Fatalf("Claim = %v, %v", first, err)
	}
	first.Release()

	again, err := Claim(path, "search")
	if err != nil || again == nil {
		t.Fatalf("Claim after Release = %v, %v; want an instance", again, err)
	}
	again.Release()
}

func TestClaimReplacesStaleSocket(t *testing.T) {
	// A crash leaves the file behind with nobody listening.
	path := sockPath(t)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := Claim(path, "search")
	if err != nil || in == nil {
		t.Fatalf("Claim over stale file = %v, %v; want an instance", in, err)
	}
	in.Release()
}
