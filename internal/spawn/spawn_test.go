package spawn

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStartLogsOutput(t *testing.T) {
	// The child's own output has to land in the log, written by the child
	// itself, so it survives workflow-orchestrator exiting right after Start returns.
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := Start("echoer", Shell("echo out; echo err >&2")); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Start does not wait for the program, so give it a moment to write.
	var got string
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		b, _ := os.ReadFile(LogPath())
		if got = string(b); strings.Contains(got, "out") && strings.Contains(got, "err") {
			break
		}
	}
	for _, want := range []string{"echoer:", "out", "err"} {
		if !strings.Contains(got, want) {
			t.Errorf("log missing %q; got:\n%s", want, got)
		}
	}
}

func TestStartReportsAMissingProgram(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := Start("nope", []string{"workflow-orchestrator-no-such-program"}); err == nil {
		t.Error("expected an error for a program that does not exist")
	}
	if err := Start("empty", nil); err == nil {
		t.Error("expected an error for an empty command")
	}
}

func TestInTerminal(t *testing.T) {
	// Pretend exactly these terminals are installed.
	installed := func(names ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			if slices.Contains(names, name) {
				return "/usr/bin/" + name, nil
			}
			return "", errors.New("not found")
		}
	}
	defer func(orig func(string) (string, error)) { lookPath = orig }(lookPath)

	tests := []struct {
		name      string
		env       string
		installed []string
		want      []string // nil: an error is expected
	}{
		{"$TERMINAL wins", "alacritty", []string{"xterm"}, []string{"alacritty", "-e", "htop"}},
		{"$TERMINAL may carry flags", "kitty --single-instance", nil, []string{"kitty", "--single-instance", "htop"}},
		{"$TERMINAL as a path", "/usr/bin/xfce4-terminal", nil, []string{"/usr/bin/xfce4-terminal", "-x", "htop"}},
		{"an unknown terminal gets -e", "myterm", nil, []string{"myterm", "-e", "htop"}},
		{"else the first one installed", "", []string{"xterm", "foot"}, []string{"foot", "htop"}},
		{"none at all", "", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TERMINAL", tt.env)
			lookPath = installed(tt.installed...)
			got, err := InTerminal([]string{"htop"})
			if tt.want == nil {
				if err == nil {
					t.Errorf("got %q, want an error", got)
				}
				return
			}
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestPrograms(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	write := func(dir, name string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(first, "htop", 0o755)
	write(first, "notes.txt", 0o644) // not executable
	write(second, "git", 0o755)
	write(second, "htop", 0o755) // shadowed by the first dir's htop
	os.Mkdir(filepath.Join(second, "subdir"), 0o755)
	os.Symlink(filepath.Join(second, "git"), filepath.Join(first, "g")) // links count

	path := strings.Join([]string{first, "/workflow-orchestrator/no/such/dir", "", second}, string(os.PathListSeparator))
	got := Programs(path)
	if want := []string{"g", "git", "htop"}; !slices.Equal(got, want) {
		t.Errorf("Programs = %q, want %q", got, want)
	}
}

func TestShellQuoteSurvivesSh(t *testing.T) {
	// Whatever the arguments hold, sh must hand them back unchanged: no
	// expansion, no splitting, quotes kept.
	argv := []string{"printf", `%s\n`, "it's", `say "hi"`, "$HOME", "a b", "~", `back\slash`, "semi;colon"}
	out, err := exec.Command("sh", "-c", shellQuote(argv)).Output()
	if err != nil {
		t.Fatalf("sh: %v", err)
	}
	if got, want := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n"), argv[2:]; !slices.Equal(got, want) {
		t.Errorf("sh printed %q, want %q", got, want)
	}
}

func TestStartHereGoesThroughI3(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var sent string
	wmExec = func(line string) error { sent = line; return nil }
	t.Cleanup(func() { wmExec = wmExecReal })

	if err := StartHere("firefox", []string{"firefox", "--new-window"}); err != nil {
		t.Fatalf("StartHere: %v", err)
	}
	want := "exec 'firefox' '--new-window' >>'" + LogPath() + "' 2>&1"
	if sent != want {
		t.Errorf("sent i3 %q, want %q", sent, want)
	}
}

func TestStartHereFallsBackWithoutI3(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	wmExec = func(string) error { return errors.New("no i3") }
	t.Cleanup(func() { wmExec = wmExecReal })

	// Started by workflow-orchestrator itself instead, so a missing program is an error.
	if err := StartHere("nope", []string{"workflow-orchestrator-no-such-program"}); err == nil {
		t.Error("expected Start's error for a program that does not exist")
	}
}

var wmExecReal = wmExec
