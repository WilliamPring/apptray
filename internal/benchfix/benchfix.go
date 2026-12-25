// Package benchfix builds the world apptray's benchmarks run in: an Arch
// desktop's worth of .desktop files (two in five heavy with translations, as
// GNOME, KDE and Firefox ship them), a $PATH of 4000 programs, and a fake
// i3 that answers on an IPC socket with 32 windows on 8 workspaces.
//
// Benchmarks only: it writes files and sets environment variables.
package benchfix

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Fixture is where Setup put things.
type Fixture struct {
	AppDirs []string // the applications folders, highest priority first
	Path    string   // a $PATH holding only the fixture's programs (spawn.Programs this)
	Tree    []byte   // the fake i3's get_tree reply
}

// Setup writes the fixture into a temporary folder and points apptray at
// it: $XDG_DATA_HOME and $XDG_DATA_DIRS at its apps, $PATH at its programs first,
// $I3SOCK at the fake i3, and $HOME, $XDG_CONFIG_HOME and $XDG_STATE_HOME at
// empty folders, so nothing of yours is read or written.
func Setup(tb testing.TB) Fixture {
	tb.Helper()
	root := tb.TempDir()
	home := filepath.Join(root, "home")
	fx := Fixture{
		AppDirs: []string{filepath.Join(home, ".local/share/applications"), filepath.Join(root, "usr/share/applications")},
		Path:    filepath.Join(root, "bin1") + string(os.PathListSeparator) + filepath.Join(root, "bin2"),
		Tree:    tree(),
	}
	writeApps(tb, fx.AppDirs[0], fx.AppDirs[1])
	writePrograms(tb, filepath.Join(root, "bin1"), 3500)
	writePrograms(tb, filepath.Join(root, "bin2"), 500)

	tb.Setenv("HOME", home)
	tb.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	tb.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	tb.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	tb.Setenv("XDG_DATA_DIRS", filepath.Join(root, "usr/share"))
	// The fixture's programs first; the system's after, for the tools the
	// GUI toolkit itself looks up (the locale, on macOS).
	tb.Setenv("PATH", fx.Path+string(os.PathListSeparator)+os.Getenv("PATH"))
	tb.Setenv("SWAYSOCK", "")
	tb.Setenv("I3SOCK", fakeI3(tb, fx.Tree))
	return fx
}

var locales = strings.Fields("af ar ast be bg bn br bs ca cs cy da de el en_CA en_GB eo es et eu fa fi fr ga gd gl gu he hi hr hu hy id is it ja ka kk km kn ko lt lv mk ml mr ms nb nl nn oc pa pl pt pt_BR ro ru si sk sl sq sr sv ta te th tr uk ur uz vi zh_CN zh_TW")

var categories = []string{"Network;WebBrowser;", "AudioVideo;Audio;Player;", "Development;IDE;", "Graphics;2DGraphics;RasterGraphics;", "Office;WordProcessor;", "System;TerminalEmulator;", "Utility;TextEditor;", "Game;", "Settings;DesktopSettings;", "Education;Science;"}

// writeApps writes 250 apps into sys, and a user's copy of every twelfth
// into user.
func writeApps(tb testing.TB, user, sys string) {
	for _, d := range []string{user, sys} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			tb.Fatal(err)
		}
	}
	names := []string{"Firefox", "Steam", "Visual Studio Code", "Thunderbird", "GIMP", "Inkscape", "LibreOffice Writer", "LibreOffice Calc", "VLC media player", "Spotify", "Discord", "Slack", "Alacritty", "htop", "qpwgraph", "Brave", "Chromium", "Obsidian", "Signal", "Zoom"}
	for i := range 250 {
		name := fmt.Sprintf("App%03d %s", i, []string{"Viewer", "Editor", "Manager", "Player", "Tool", "Monitor"}[i%6])
		if i < len(names) {
			name = names[i]
		}
		id := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
		if i%7 == 0 {
			id = "org.example." + id
		}
		var b strings.Builder
		b.WriteString("[Desktop Entry]\nVersion=1.0\nType=Application\n")
		fmt.Fprintf(&b, "Name=%s\nGenericName=%s thing\nComment=Do things with %s\n", name, name, name)
		heavy := i%5 < 2
		if heavy {
			for _, l := range locales {
				fmt.Fprintf(&b, "Name[%s]=%s (%s)\nGenericName[%s]=Translated generic name %s\nComment[%s]=A translated comment, long enough to look real, for %s in %s\nKeywords[%s]=word;another;third;fourth;\n", l, name, l, l, l, l, name, l, l)
			}
		}
		fmt.Fprintf(&b, "Exec=/usr/bin/%s %%U\nIcon=%s\nTerminal=false\nStartupNotify=%v\nCategories=%s\nKeywords=foo;bar;%s;\n",
			strings.ToLower(strings.Fields(name)[0]), id, i%2 == 0, categories[i%len(categories)], strings.ToLower(name))
		if i%10 == 9 {
			b.WriteString("NoDisplay=true\n")
		}
		for a := range i % 3 {
			fmt.Fprintf(&b, "\n[Desktop Action act%d]\nName=Action %d\nExec=/usr/bin/x --act%d\n", a, a, a)
			if heavy {
				for _, l := range locales {
					fmt.Fprintf(&b, "Name[%s]=Action %d (%s)\n", l, a, l)
				}
			}
		}
		write(tb, filepath.Join(sys, id+".desktop"), b.String(), 0o644)
		if i%12 == 0 {
			write(tb, filepath.Join(user, id+".desktop"), b.String(), 0o644)
		}
	}
}

// writePrograms writes n programs into dir: mostly executables, every tenth
// a symlink to the one before, every 25th not executable.
func writePrograms(tb testing.TB, dir string, n int) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		tb.Fatal(err)
	}
	base := filepath.Base(dir)
	for i := range n {
		p := filepath.Join(dir, fmt.Sprintf("%s-prog%04d", base, i))
		switch {
		case i%10 == 0 && i > 0:
			if err := os.Symlink(fmt.Sprintf("%s-prog%04d", base, i-1), p); err != nil {
				tb.Fatal(err)
			}
		case i%25 == 0:
			write(tb, p, "data", 0o644)
		default:
			write(tb, p, "#!/bin/sh\n", 0o755)
		}
	}
}

func write(tb testing.TB, path, content string, mode os.FileMode) {
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		tb.Fatal(err)
	}
}

// tree is a get_tree reply: 2 outputs, 4 workspaces each, 4 windows each,
// with the fields real i3 sends, so it is as long to read.
func tree() []byte {
	id := int64(1000)
	node := func(typ, name string) map[string]any {
		id++
		zero := map[string]int{"x": 0, "y": 0, "width": 0, "height": 0}
		return map[string]any{"id": id, "type": typ, "name": name, "orientation": "horizontal", "scratchpad_state": "none",
			"percent": 0.5, "urgent": false, "marks": []string{}, "focused": false, "layout": "splith",
			"workspace_layout": "default", "last_split_layout": "splith", "border": "normal", "current_border_width": 2,
			"rect": map[string]int{"x": 0, "y": 0, "width": 1920, "height": 1080}, "deco_rect": zero, "window_rect": zero,
			"geometry": zero, "window": nil, "window_type": nil, "sticky": false, "floating": "auto_off", "swallows": []any{},
			"fullscreen_mode": 0, "nodes": []any{}, "floating_nodes": []any{}, "focus": []int64{}}
	}
	classes := []string{"firefox", "Code", "Alacritty", "Slack", "discord", "Spotify", "steam", "thunderbird", "Gimp", "obsidian"}
	var outputs []any
	w := 0
	for o := range 2 {
		out := node("output", fmt.Sprintf("DP-%d", o))
		var workspaces []any
		for ws := range 4 {
			wsNode := node("workspace", fmt.Sprint(o*4+ws+1))
			var windows []any
			var focus []int64
			for range 4 {
				win := node("con", fmt.Sprintf("Window %d title - something long here", w))
				win["window"] = int64(0x400000 + w)
				win["window_properties"] = map[string]string{"class": classes[w%len(classes)], "instance": "x", "title": "t", "window_role": "browser"}
				w++
				windows = append(windows, win)
				focus = append(focus, win["id"].(int64))
			}
			wsNode["nodes"], wsNode["focus"] = windows, focus
			workspaces = append(workspaces, wsNode)
		}
		content := node("con", "content")
		content["nodes"] = workspaces
		out["nodes"] = []any{node("dockarea", "topdock"), content, node("dockarea", "bottomdock")}
		outputs = append(outputs, out)
	}
	root := node("root", "root")
	root["nodes"] = outputs
	b, err := json.Marshal(root)
	if err != nil {
		panic(err)
	}
	return b
}

// fakeI3 answers i3 IPC messages on a socket of its own: get_tree with
// tree, any command with success. It returns the socket's path.
func fakeI3(tb testing.TB, tree []byte) string {
	dir, err := os.MkdirTemp("", "i3") // short: socket paths have a length limit
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "ipc")
	ln, err := net.Listen("unix", path)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				header := make([]byte, 14) // "i3-ipc", length, type
				if _, err := io.ReadFull(conn, header); err != nil {
					return
				}
				if _, err := io.ReadFull(conn, make([]byte, binary.NativeEndian.Uint32(header[6:]))); err != nil {
					return
				}
				typ := binary.NativeEndian.Uint32(header[10:])
				answer := []byte(`[{"success":true}]`)
				if typ == 4 { // GET_TREE
					answer = tree
				}
				out := binary.NativeEndian.AppendUint32([]byte("i3-ipc"), uint32(len(answer)))
				out = binary.NativeEndian.AppendUint32(out, typ)
				conn.Write(append(out, answer...))
			}()
		}
	}()
	return path
}
