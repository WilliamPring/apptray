package spawn

import (
	"strings"
	"testing"
	"time"
)

func TestRunSucceeds(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := Run("ok", Shell("true"), time.Second); err != nil {
		t.Errorf("Run(true) = %v, want nil", err)
	}
}

func TestRunReportsTheLastStderrLine(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	err := Run("fails", Shell("echo first >&2; echo \"gammastep isn't running\" >&2; exit 1"), time.Second)
	if err == nil || err.Error() != "gammastep isn't running" {
		t.Errorf("Run = %v, want the last stderr line", err)
	}
}

func TestRunFallsBackToTheExitStatus(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	err := Run("silent", Shell("exit 3"), time.Second)
	if err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("Run = %v, want exit status 3", err)
	}
}

func TestRunLeavesALongCommandRunning(t *testing.T) {
	// Something that lasts (flameshot gui, a daemon started by a toggle) is
	// not a failure: Run stops waiting and says nothing went wrong.
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	start := time.Now()
	if err := Run("slow", Shell("sleep 5"), 100*time.Millisecond); err != nil {
		t.Errorf("Run = %v, want nil once the wait is up", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("Run waited %v, want about the 100ms given", took)
	}
}

func TestRunReportsAMissingProgram(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := Run("nope", []string{"apptray-no-such-program"}, time.Second); err == nil {
		t.Error("expected an error for a program that does not exist")
	}
	if err := Run("empty", nil, time.Second); err == nil {
		t.Error("expected an error for an empty command")
	}
}
