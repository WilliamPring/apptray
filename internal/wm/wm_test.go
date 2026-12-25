package wm

import (
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

// tree is a trimmed i3 get_tree reply: two workspaces with a split
// container and a floating window, i3bar in a dock, apptray's own window,
// a terminal titled "apptray", and the scratchpad.
const tree = `{
  "id": 1, "type": "root", "name": "root",
  "nodes": [
    {"id": 2, "type": "output", "name": "eDP-1", "nodes": [
      {"id": 3, "type": "dockarea", "name": "topdock", "nodes": [
        {"id": 4, "type": "con", "name": "i3bar for output eDP-1", "window": 100,
         "window_properties": {"class": "i3bar"}}
      ]},
      {"id": 5, "type": "con", "name": "content", "nodes": [
        {"id": 6, "type": "workspace", "name": "1", "nodes": [
          {"id": 7, "type": "con", "name": "", "window": null, "nodes": [
            {"id": 8, "type": "con", "name": "README.md - Code", "window": 200, "focused": true, "fullscreen_mode": 1,
             "window_properties": {"class": "Code"}},
            {"id": 9, "type": "con", "name": "~ - Alacritty", "window": 201,
             "window_properties": {"class": "Alacritty"}},
            {"id": 19, "type": "con", "name": "apptray", "window": 203,
             "window_properties": {"class": "Alacritty"}}
          ]}
        ], "floating_nodes": [
          {"id": 10, "type": "floating_con", "name": "", "nodes": [
            {"id": 11, "type": "con", "name": "apptray", "window": 202,
             "window_properties": {"class": "apptray"}}
          ]}
        ]},
        {"id": 12, "type": "workspace", "name": "web", "nodes": [
          {"id": 13, "type": "con", "name": "Mozilla Firefox", "window": 300, "urgent": true,
           "window_properties": {"class": "firefox"}}
        ]}
      ]}
    ]},
    {"id": 14, "type": "output", "name": "__i3", "nodes": [
      {"id": 15, "type": "con", "name": "content", "nodes": [
        {"id": 16, "type": "workspace", "name": "__i3_scratch", "floating_nodes": [
          {"id": 17, "type": "floating_con", "nodes": [
            {"id": 18, "type": "con", "name": "Spotify", "window": 400,
             "window_properties": {"class": "Spotify"}}
          ]}
        ]}
      ]}
    ]}
  ]
}`

func TestParseTree(t *testing.T) {
	got, err := parseTree([]byte(tree))
	if err != nil {
		t.Fatalf("parseTree: %v", err)
	}
	want := []Window{
		{8, "README.md - Code", "Code", "1", true, false, FullscreenOutput},
		{9, "~ - Alacritty", "Alacritty", "1", false, false, NotFullscreen},
		// A terminal titled "apptray" is listed: it is not apptray.
		{19, "apptray", "Alacritty", "1", false, false, NotFullscreen},
		// apptray's own window (class apptray) and i3bar are left out.
		{13, "Mozilla Firefox", "firefox", "web", false, true, NotFullscreen},
		{18, "Spotify", "Spotify", "scratchpad", false, false, NotFullscreen},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseTree =\n%+v\nwant\n%+v", got, want)
	}

	// The window you were in goes last, the rest keep their order.
	last := focusedLast(got)
	if last[len(last)-1].ID != 8 || last[0].ID != 9 {
		t.Errorf("focusedLast order = %+v", last)
	}
}

func TestParseTreeSway(t *testing.T) {
	// Native Wayland windows under sway have an app_id and no X11 window.
	got, err := parseTree([]byte(`{"id":1,"type":"root","nodes":[
		{"id":2,"type":"workspace","name":"2","nodes":[
			{"id":3,"type":"con","name":"foot","app_id":"foot","window":null}]}]}`))
	if err != nil {
		t.Fatalf("parseTree: %v", err)
	}
	if want := []Window{{3, "foot", "foot", "2", false, false, NotFullscreen}}; !reflect.DeepEqual(got, want) {
		t.Errorf("parseTree = %+v, want %+v", got, want)
	}
}

func TestFullscreenCommand(t *testing.T) {
	for mode, want := range map[Fullscreen]string{
		NotFullscreen:    "[con_id=7] fullscreen disable",
		FullscreenOutput: "[con_id=7] fullscreen enable",
		FullscreenGlobal: "[con_id=7] fullscreen enable global",
	} {
		if got := fullscreenCommand(7, mode); got != want {
			t.Errorf("fullscreenCommand(7, %d) = %q, want %q", mode, got, want)
		}
	}
}

func TestFocusedFullscreen(t *testing.T) {
	game := Window{ID: 5, Workspace: "9", Focused: true, Fullscreen: FullscreenOutput}
	if got, ok := FocusedFullscreen([]Window{{ID: 1}, game}); !ok || got.ID != 5 {
		t.Errorf("FocusedFullscreen = %+v, %v; want the game", got, ok)
	}
	// Fullscreen elsewhere, but not where you are: nothing to get out of the way.
	if _, ok := FocusedFullscreen([]Window{{ID: 1, Focused: true}, {ID: 2, Fullscreen: FullscreenOutput}}); ok {
		t.Error("FocusedFullscreen found a window that is not focused")
	}
}

func TestExecCommand(t *testing.T) {
	for _, tt := range []struct{ line, want string }{
		{`'firefox'`, `exec "'firefox'"`},
		// ; and , would end an unquoted exec; inside quotes they are kept.
		{`'a' 'b;c,d'`, `exec "'a' 'b;c,d'"`},
		// i3 unescapes \" and \\ in a quoted string.
		{`'say "hi"' 'C:\x'`, `exec "'say \"hi\"' 'C:\\x'"`},
	} {
		if got := execCommand(tt.line); got != tt.want {
			t.Errorf("execCommand(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestBringHereCommand(t *testing.T) {
	if got, want := bringHereCommand(42), "[con_id=42] move container to workspace current, focus"; got != want {
		t.Errorf("bringHereCommand(42) = %q, want %q", got, want)
	}
}

func TestParseTreeRejectsJunk(t *testing.T) {
	for _, junk := range []string{"", "not json", "[]", "{}"} {
		if _, err := parseTree([]byte(junk)); err == nil {
			t.Errorf("parseTree(%q) returned no error", junk)
		}
	}
}

func TestParseTreeFollowsFocusOrder(t *testing.T) {
	// Tree order and focus order disagree: "web" comes first in the tree,
	// but workspace 1 was focused more recently; inside it, Alacritty sits
	// left of Code, but Code had focus last, and the floating mpv before both.
	got, err := parseTree([]byte(`{"id":1,"type":"root","nodes":[
		{"id":2,"type":"output","name":"eDP-1","nodes":[
			{"id":5,"type":"con","name":"content","focus":[6,12],"nodes":[
				{"id":12,"type":"workspace","name":"web","nodes":[
					{"id":13,"type":"con","name":"Mozilla Firefox","window":300}]},
				{"id":6,"type":"workspace","name":"1","focus":[10,7],"nodes":[
					{"id":7,"type":"con","focus":[8,9],"nodes":[
						{"id":9,"type":"con","name":"~ - Alacritty","window":201},
						{"id":8,"type":"con","name":"README.md - Code","window":200}]}],
				 "floating_nodes":[
					{"id":10,"type":"floating_con","focus":[11],"nodes":[
						{"id":11,"type":"con","name":"mpv","window":202}]}]}]}]}]}`))
	if err != nil {
		t.Fatalf("parseTree: %v", err)
	}
	var ids []int64
	for _, w := range got {
		ids = append(ids, w.ID)
	}
	if want := []int64{11, 8, 9, 13}; !reflect.DeepEqual(ids, want) {
		t.Errorf("parseTree order = %v, want %v", ids, want)
	}
}

// fakeI3 listens like i3 on a socket of its own, answers GET_TREE with
// tree and RUN_COMMAND with reply, and returns the commands it was sent so far.
func fakeI3(t *testing.T, tree, reply string) func() []string {
	t.Helper()
	dir, err := os.MkdirTemp("", "i3") // short: a socket path has a length limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "ipc.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	t.Setenv("SWAYSOCK", "")
	t.Setenv("I3SOCK", path)
	t.Setenv("PATH", "") // no i3-msg to fall back on: the socket must work

	var mu sync.Mutex
	var commands []string
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			header := make([]byte, 14)
			if _, err := io.ReadFull(conn, header); err != nil || string(header[:6]) != "i3-ipc" {
				conn.Close()
				continue
			}
			payload := make([]byte, binary.NativeEndian.Uint32(header[6:]))
			io.ReadFull(conn, payload)
			typ := binary.NativeEndian.Uint32(header[10:])
			answer := reply
			if typ == msgGetTree {
				answer = tree
			} else {
				mu.Lock()
				commands = append(commands, string(payload))
				mu.Unlock()
			}
			out := append([]byte("i3-ipc"), binary.NativeEndian.AppendUint32(nil, uint32(len(answer)))...)
			out = binary.NativeEndian.AppendUint32(out, typ)
			conn.Write(append(out, answer...))
			conn.Close()
		}
	}()
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(commands)
	}
}

func TestListOverTheSocket(t *testing.T) {
	fakeI3(t, tree, "")
	got, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 5 || got[len(got)-1].ID != 8 {
		t.Errorf("List = %+v, want five windows, the focused one (8) last", got)
	}
}

func TestCommandsOverTheSocket(t *testing.T) {
	sent := fakeI3(t, tree, `[{"success":true}]`)
	if err := Focus(8); err != nil {
		t.Fatalf("Focus: %v", err)
	}
	if err := BringHere(9); err != nil {
		t.Fatalf("BringHere: %v", err)
	}
	want := []string{"[con_id=8] focus", "[con_id=9] move container to workspace current, focus"}
	if got := sent(); !reflect.DeepEqual(got, want) {
		t.Errorf("sent %q, want %q", got, want)
	}
}

func TestCommandFailureIsReported(t *testing.T) {
	fakeI3(t, tree, `[{"success":false,"error":"No window matches"}]`)
	err := Close(99)
	if err == nil || !strings.Contains(err.Error(), "No window matches") {
		t.Errorf("Close = %v, want i3's own error", err)
	}
}
