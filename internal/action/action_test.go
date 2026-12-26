package action

import (
	"testing"
	"time"
)

func TestBadge(t *testing.T) {
	toggle := Action{Name: "Night light", Command: "x", Status: "true"}
	choice := Action{Name: "Monitors: desk", Command: "x", Active: "true"}
	plain := Action{Name: "Screenshot", Command: "flameshot gui"}
	tests := []struct {
		a    Action
		s    State
		want string
	}{
		{toggle, On, "On"},
		{toggle, Off, "Off"},
		{toggle, Unknown, ""}, // never guess
		{choice, On, "Active"},
		{choice, Off, ""}, // the other choices just aren't marked
		{choice, Unknown, ""},
		{plain, Unknown, ""},
	}
	for _, tt := range tests {
		if got := tt.a.Badge(tt.s); got != tt.want {
			t.Errorf("%s.Badge(%v) = %q, want %q", tt.a.Name, tt.s, got, tt.want)
		}
	}
}

func TestSetting(t *testing.T) {
	if (Action{Command: "x"}).Setting() {
		t.Error("an action with no check is a plain command, not a setting")
	}
	if !(Action{Command: "x", Status: "true"}).Setting() || !(Action{Command: "x", Active: "true"}).Setting() {
		t.Error("an action with .status or .active is a setting")
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name string
		a    Action
		want State
	}{
		{"exit 0 is on", Action{Status: "true"}, On},
		{"non-zero is off", Action{Status: "exit 1"}, Off},
		{"a pipeline counts as a whole", Action{Active: "echo desk | grep -qx desk"}, On},
		{"no check is unknown", Action{Command: "x"}, Unknown},
		{"too slow is unknown", Action{Status: "sleep 5"}, Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := time.Now()
			if got := Check(tt.a, 200*time.Millisecond); got != tt.want {
				t.Errorf("Check = %v, want %v", got, tt.want)
			}
			if took := time.Since(start); took > 2*time.Second {
				t.Errorf("Check took %v; the timeout is 200ms", took)
			}
		})
	}
}

func TestCheckAllSkipsPlainCommandsAndRunsInParallel(t *testing.T) {
	actions := []Action{
		{Name: "A", Command: "x", Status: "sleep 0.3; true"},
		{Name: "B", Command: "x", Status: "sleep 0.3; false"},
		{Name: "C", Command: "x"},
	}
	start := time.Now()
	got := CheckAll(actions, time.Second)
	if took := time.Since(start); took > 900*time.Millisecond {
		t.Errorf("CheckAll took %v: the checks should run side by side", took)
	}
	if got["A"] != On || got["B"] != Off {
		t.Errorf("CheckAll = %v, want A on and B off", got)
	}
	if _, ok := got["C"]; ok {
		t.Error("a plain command has no state to check")
	}
}
