package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	fynedesktop "fyne.io/fyne/v2/driver/desktop"

	"workflow-orchestrator/internal/config"
)

func TestPressed(t *testing.T) {
	ctrlP := config.Shortcut{Ctrl: true, Key: "P"}
	altF2 := config.Shortcut{Alt: true, Key: "F2"}

	tests := []struct {
		name string
		got  fynedesktop.CustomShortcut
		k    config.Shortcut
		want bool
	}{
		{"exact", fynedesktop.CustomShortcut{KeyName: fyne.KeyP, Modifier: fyne.KeyModifierControl}, ctrlP, true},
		{"extra modifier is a different shortcut", fynedesktop.CustomShortcut{KeyName: fyne.KeyP, Modifier: fyne.KeyModifierControl | fyne.KeyModifierShift}, ctrlP, false},
		{"other key", fynedesktop.CustomShortcut{KeyName: fyne.KeyT, Modifier: fyne.KeyModifierControl}, ctrlP, false},
		{"function key, as Fyne names it", fynedesktop.CustomShortcut{KeyName: fyne.KeyF2, Modifier: fyne.KeyModifierAlt}, altF2, true},
	}
	for _, tt := range tests {
		if got := pressed(&tt.got, tt.k); got != tt.want {
			t.Errorf("%s: pressed = %v, want %v", tt.name, got, tt.want)
		}
	}
}
