// Package action is the [actions] section of apptray.conf: commands of
// your own, found by name in Search and listed under Quick settings on the
// System tab. "Night light = nightlight toggle" makes a row called Night
// light that runs that command.
//
// An action can also say how to tell its state, which makes its row a
// setting rather than a plain command:
//
//	Night light.status = nightlight status         # a toggle: On or Off
//	Monitors: desk.active = autorandr --current | grep -qx desk
//	                                               # a choice: Active when in use
//
// Exit status 0 means on (or active). apptray asks after its window is up,
// in the background, so a slow check never delays opening it; until the
// answer comes, and if it never does, the row shows no state at all, as a
// guess would be worse than nothing.
package action

import (
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Action is one line of [actions], with any .status, .active and .words
// lines that go with it.
type Action struct {
	Name    string   // "Night light": the row's title, and its key in [actions]
	Command string   // what Enter runs, through sh
	Status  string   // a toggle's check: exit 0 means on
	Active  string   // a choice's check: exit 0 means it is the one in use
	Words   []string // other words it is found by in Search: "warm", "blue light"
}

// Setting reports whether a has a state to show: a toggle or a choice. A
// setting's command is waited for, so a failure can be shown, and
// Shift+Enter runs it without closing apptray. Anything else is a plain
// command, started and left to run.
func (a Action) Setting() bool { return a.Status != "" || a.Active != "" }

// State is what a setting's check said.
type State int

const (
	Unknown State = iota // not asked yet, no check, or the check failed to answer
	On                   // exit status 0
	Off                  // any other exit status
)

// Badge is what a's row shows on the right in state s: "On" or "Off" for
// a toggle, "Active" or nothing for a choice, and nothing while unknown.
func (a Action) Badge(s State) string {
	switch {
	case s == Unknown:
		return ""
	case a.Status != "" && s == On:
		return "On"
	case a.Status != "":
		return "Off"
	case s == On:
		return "Active"
	}
	return ""
}

// check is the command that tells a's state.
func (a Action) check() string {
	if a.Status != "" {
		return a.Status
	}
	return a.Active
}

// Check runs a's status (or active) command and reports what it says. One
// that cannot start, or is still running after timeout, leaves the state
// Unknown, and is stopped along with anything it started.
func Check(a Action, timeout time.Duration) State {
	line := a.check()
	if strings.TrimSpace(line) == "" {
		return Unknown
	}
	cmd := exec.Command("sh", "-c", line)
	// Its own process group, so a pipeline ("autorandr --current | grep")
	// is stopped whole if it overruns, not just the shell.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return Unknown
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			return On
		}
		if _, ok := err.(*exec.ExitError); ok {
			return Off
		}
		return Unknown
	case <-time.After(timeout):
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return Unknown
	}
}

// CheckAll checks every setting in actions at once, in parallel, and
// returns their states by name. Plain commands are left out.
func CheckAll(actions []Action, timeout time.Duration) map[string]State {
	states := map[string]State{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, a := range actions {
		if !a.Setting() {
			continue
		}
		wg.Add(1)
		go func(a Action) {
			defer wg.Done()
			s := Check(a, timeout)
			mu.Lock()
			states[a.Name] = s
			mu.Unlock()
		}(a)
	}
	wg.Wait()
	return states
}

// AnySetting reports whether any of actions has a state to check.
func AnySetting(actions []Action) bool {
	for _, a := range actions {
		if a.Setting() {
			return true
		}
	}
	return false
}
