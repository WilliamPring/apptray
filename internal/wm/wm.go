// Package wm talks to the window manager: which windows are open, and
// focusing one. It speaks to i3 (and sway, which shares i3's protocol)
// through i3-msg / swaymsg, which ship with them.
package wm

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Window is one open window, as the Windows tab shows it.
type Window struct {
	ID        int64  // i3's container id: what Focus takes
	Title     string // "README.md - Code"
	Class     string // the app: X11 WM_CLASS ("Code"), or a Wayland app_id under sway
	Workspace string // "1", "web", or "scratchpad"
	Focused   bool   // the window that had focus when workflow-orchestrator asked
	Urgent    bool   // it wants your attention: a message, a finished download
	// Fullscreen is NotFullscreen, or how the window is fullscreen: over its
	// own monitor (the usual $mod+f), or over every monitor.
	Fullscreen Fullscreen
}

// Fullscreen is i3's fullscreen_mode: 0, 1 or 2.
type Fullscreen int

const (
	NotFullscreen    Fullscreen = iota
	FullscreenOutput            // over its own monitor: what $mod+f does
	FullscreenGlobal            // over every monitor: "fullscreen enable global"
)

// FocusedFullscreen is the window you were in, if it is fullscreen. i3
// draws nothing over a fullscreen window except its own dialogs, so
// workflow-orchestrator's window would open hidden behind it.
func FocusedFullscreen(windows []Window) (Window, bool) {
	for _, w := range windows {
		if w.Focused && w.Fullscreen != NotFullscreen {
			return w, true
		}
	}
	return Window{}, false
}

// SetFullscreen puts the window with i3 container id into fullscreen mode
// mode, or takes it out with NotFullscreen. Turning it on also focuses it
// if it is on the workspace you are on; on another workspace, you stay
// where you are.
func SetFullscreen(id int64, mode Fullscreen) error {
	out, err := exec.Command(msgCommand(), fullscreenCommand(id, mode)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("setting fullscreen: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func fullscreenCommand(id int64, mode Fullscreen) string {
	arg := "disable"
	switch mode {
	case FullscreenOutput:
		arg = "enable"
	case FullscreenGlobal:
		arg = "enable global"
	}
	return fmt.Sprintf("[con_id=%d] fullscreen %s", id, arg)
}

// Self is workflow-orchestrator's X11 window class, which the i3 rule matches on and
// which List leaves out. Fyne sets no class of its own, so GLFW copies the
// window's title into it: the title ui.Run gives the window must stay Self.
// Unlike a title, a class is fixed by the program: a terminal whose title
// happens to be "workflow-orchestrator" still has class Alacritty.
const Self = "workflow-orchestrator"

// msgCommand is i3-msg, or swaymsg under sway: sway sets $SWAYSOCK, and its
// i3-msg, if installed at all, would talk to the wrong socket.
func msgCommand() string {
	if os.Getenv("SWAYSOCK") != "" {
		return "swaymsg"
	}
	return "i3-msg"
}

// List returns the open windows, most recently used first, except for the
// focused window, which comes last: it is the one you were just in, so the
// one you least likely want to switch to. The first window is therefore the
// one before it, as with Alt-Tab. workflow-orchestrator's own windows (class Self) are
// left out, so the launcher never lists itself.
//
// It returns an error when no i3 or sway is running to ask.
func List() ([]Window, error) {
	out, err := exec.Command(msgCommand(), "-t", "get_tree").Output()
	if err != nil {
		return nil, fmt.Errorf("asking the window manager for its windows: %w", err)
	}
	windows, err := parseTree(out)
	if err != nil {
		return nil, err
	}
	return focusedLast(windows), nil
}

// Focus switches to the window with i3 container id, changing workspace if
// it has to.
func Focus(id int64) error {
	out, err := exec.Command(msgCommand(), fmt.Sprintf("[con_id=%d] focus", id)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("focusing window: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// BringHere moves the window with i3 container id onto the workspace you
// are on, and focuses it there: the opposite of Focus, which takes you to
// the window. "current" is the workspace of whatever has focus, which is
// workflow-orchestrator's own window, floating over the workspace you opened it on.
// A scratchpad window comes out of hiding, still floating.
func BringHere(id int64) error {
	out, err := exec.Command(msgCommand(), bringHereCommand(id)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("moving window here: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// bringHereCommand is BringHere's i3 command. Criteria before a comma-joined
// list apply to every command in it, so both act on the same window.
func bringHereCommand(id int64) string {
	return fmt.Sprintf("[con_id=%d] move container to workspace current, focus", id)
}

// Exec has i3 run line through /bin/sh, as an i3 config's exec does,
// startup notification included: i3 notes the workspace you are on, and
// when the program's window appears announcing that launch, i3 puts it
// there, wherever you have gone since. Only under i3: sway quotes exec's
// argument differently, so there it returns an error and callers start the
// program themselves.
func Exec(line string) error {
	if msgCommand() != "i3-msg" {
		return errors.New("exec through the window manager: i3 only")
	}
	out, err := exec.Command("i3-msg", execCommand(line)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("exec through i3: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// execCommand quotes line for i3's command parser. Unquoted, exec's
// argument ends at the first ";" or ","; quoted, it runs to the closing
// quote, and i3 unescapes \" and \\ inside, nothing else.
func execCommand(line string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `exec "` + r.Replace(line) + `"`
}

// Close asks the window with i3 container id to close, as clicking its close
// button would: the app may still ask to save first.
func Close(id int64) error {
	out, err := exec.Command(msgCommand(), fmt.Sprintf("[con_id=%d] kill", id)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("closing window: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// node is the part of i3's layout tree we read. Everything is a node: the
// root, outputs (monitors), workspaces, split containers and windows.
type node struct {
	ID         int64  `json:"id"`
	Type       string `json:"type"` // "root", "output", "workspace", "con", "floating_con", "dockarea"
	Name       string `json:"name"` // a window's title, a workspace's name
	Focused    bool   `json:"focused"`
	Urgent     bool   `json:"urgent"`
	Fullscreen int    `json:"fullscreen_mode"` // 0 no, 1 its output, 2 global
	Window     *int64 `json:"window"`          // the X11 window id; null for containers
	AppID      string `json:"app_id"`          // sway's Wayland windows have this instead
	Properties struct {
		Class string `json:"class"`
	} `json:"window_properties"`
	Nodes         []node  `json:"nodes"`
	FloatingNodes []node  `json:"floating_nodes"`
	Focus         []int64 `json:"focus"` // child ids, most recently focused first
}

// isWindow reports whether n is an application window rather than a
// container that holds them.
func (n node) isWindow() bool {
	return (n.Window != nil && *n.Window != 0) || n.AppID != ""
}

// parseTree reads i3's get_tree reply and returns the windows in it, most
// recently used first.
//
// i3 keeps no global history, but every container lists its children in the
// order they last had focus. Walking the tree in that order gives the windows
// of the workspace you are on, most recent first, then those of the
// workspace you were on before it, and so on: close to true recency, and
// exactly right for the common case of hopping between two workspaces.
func parseTree(data []byte) ([]Window, error) {
	var root node
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("reading the window manager's reply: %w", err)
	}
	var windows []Window
	var walk func(n node, workspace string)
	walk = func(n node, workspace string) {
		switch n.Type {
		case "dockarea":
			return // i3bar and other docks: not windows you switch to
		case "workspace":
			workspace = n.Name
			if workspace == "__i3_scratch" {
				workspace = "scratchpad"
			}
		}
		if n.isWindow() {
			class := n.Properties.Class
			if class == "" {
				class = n.AppID
			}
			if class != Self {
				windows = append(windows, Window{n.ID, n.Name, class, workspace, n.Focused, n.Urgent, Fullscreen(n.Fullscreen)})
			}
			return
		}
		for _, child := range byFocus(n) {
			walk(child, workspace)
		}
	}
	walk(root, "")
	if root.Type == "" {
		return nil, errors.New("reading the window manager's reply: not a layout tree")
	}
	return windows, nil
}

// byFocus returns n's children, tiled and floating alike, most recently
// focused first. Children missing from n.Focus keep their tree order after
// the rest.
func byFocus(n node) []node {
	children := append(slices.Clone(n.Nodes), n.FloatingNodes...)
	rank := func(c node) int {
		if i := slices.Index(n.Focus, c.ID); i >= 0 {
			return i
		}
		return len(n.Focus)
	}
	slices.SortStableFunc(children, func(a, b node) int { return rank(a) - rank(b) })
	return children
}

// focusedLast moves the focused window to the end, keeping the others in order.
func focusedLast(windows []Window) []Window {
	out := make([]Window, 0, len(windows))
	var focused []Window
	for _, w := range windows {
		if w.Focused {
			focused = append(focused, w)
		} else {
			out = append(out, w)
		}
	}
	return append(out, focused...)
}
