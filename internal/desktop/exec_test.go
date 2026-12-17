package desktop

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCommand(t *testing.T) {
	tests := []struct {
		name string
		exec string
		want []string
	}{
		{
			"a field code is dropped, not passed along",
			"firefox %u",
			[]string{"firefox"},
		},
		{
			"flags are kept, the field code is not",
			"code --new-window %F",
			[]string{"code", "--new-window"},
		},
		{
			"a quoted path may contain spaces",
			`"/opt/my app/run" --flag`,
			[]string{"/opt/my app/run", "--flag"},
		},
		{
			"backslash escapes a quote inside quotes",
			`sh -c "echo \"hi\""`,
			[]string{"sh", "-c", `echo "hi"`},
		},
		{
			"a wrapper command is just argv[0]",
			"env GDK_BACKEND=x11 inkscape %F",
			[]string{"env", "GDK_BACKEND=x11", "inkscape"},
		},
		{
			"%% is a literal percent sign",
			"print 100%%",
			[]string{"print", "100%"},
		},
		{
			"runs of spaces do not produce empty arguments",
			"vlc   --fullscreen",
			[]string{"vlc", "--fullscreen"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Command(tt.exec)
			if err != nil {
				t.Fatalf("Command(%q) returned error: %v", tt.exec, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Command(%q) = %q, want %q", tt.exec, got, tt.want)
			}
		})
	}
}

func TestCommandErrors(t *testing.T) {
	tests := []struct {
		name string
		exec string
	}{
		{"empty", ""},
		{"nothing but a field code", "%U"},
		{"unterminated quote", `foo "bar`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Better a logged error than exec'ing something half-parsed.
			if _, err := Command(tt.exec); err == nil {
				t.Errorf("Command(%q) returned no error", tt.exec)
			}
		})
	}
}

func TestLaunchLogsOutput(t *testing.T) {
	// The child's own output has to land in the log, written by the child
	// itself, so it survives apptray exiting right after Launch returns.
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	e := Entry{ID: "echoer", Exec: `sh -c "echo out; echo err >&2"`}
	if err := e.Launch(); err != nil {
		t.Fatalf("Launch: %v", err)
	}

	// Launch does not wait for the app, so give it a moment to write.
	var got string
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		b, _ := os.ReadFile(LaunchLogPath())
		if got = string(b); strings.Contains(got, "out") && strings.Contains(got, "err") {
			break
		}
	}
	for _, want := range []string{"echoer:", "out", "err"} {
		if !strings.Contains(got, want) {
			t.Errorf("launch log missing %q; got:\n%s", want, got)
		}
	}
}
