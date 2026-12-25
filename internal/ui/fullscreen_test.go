package ui

import (
	"testing"

	"workflow-orchestrator/internal/wm"
)

func TestRestoreFullscreen(t *testing.T) {
	game := wm.Window{ID: 94, Workspace: "9", Focused: true, Fullscreen: wm.FullscreenOutput}
	for _, tt := range []struct {
		name string
		res  Result
		want bool
	}{
		{"Esc, or closed some other way", Result{}, true},
		{"Enter on a window on another workspace", Result{Window: 31, Workspace: "3"}, true},
		{"Enter on the game itself", Result{Window: 94, Workspace: "9"}, true},
		{"Enter on a window beside the game", Result{Window: 40, Workspace: "9"}, false},
		{"Ctrl+Enter brought a window here", Result{Here: true}, false},
		{"started an app or a command", Result{Here: true}, false},
	} {
		if got := tt.res.RestoreFullscreen(game); got != tt.want {
			t.Errorf("%s: RestoreFullscreen = %v, want %v", tt.name, got, tt.want)
		}
	}
}
