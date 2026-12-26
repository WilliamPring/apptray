package ui

import (
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	fynedesktop "fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"

	"apptray/internal/action"
	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/launcher"
	"apptray/internal/power"
	"apptray/internal/store"
	"apptray/internal/wm"
)

// TestDocs records the README's pictures: a GIF of each feature, a demo GIF
// of them all, and a screenshot of every built-in theme. It drives the real
// window, built by the same build() that Run uses, through Fyne's headless
// test driver, so no display or screen recorder is needed and the pictures
// can never drift from the code. It is skipped unless asked for:
//
//	APPTRAY_DOCS=docs go test ./internal/ui -run TestDocs
//
// It writes docs/*.gif and docs/themes/<name>.png. A relative path is taken
// from the repository root.
func TestDocs(t *testing.T) {
	dir := os.Getenv("APPTRAY_DOCS")
	if dir == "" {
		t.Skip("set APPTRAY_DOCS=docs to record the README's demo and theme screenshots")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join("..", "..", dir) // tests run in internal/ui
	}

	a := test.NewApp()
	defer test.NewApp() // leave a fresh app behind for any later test
	a.Settings().SetTheme(newTheme(config.Theme{Mode: config.ModeDark}))

	record(t, a, filepath.Join(dir, "windows.gif"), launcher.TabWindows, windowsScript)
	record(t, a, filepath.Join(dir, "search.gif"), launcher.TabSearch, searchScript)
	record(t, a, filepath.Join(dir, "pins-tags.gif"), launcher.TabSearch, pinsTagsScript)
	sys := demoModel(store.Memory())
	sys.Actions, sys.States = demoActions()
	recordModel(t, a, filepath.Join(dir, "system.gif"), sys, launcher.TabSystem, systemScript)
	record(t, a, filepath.Join(dir, "demo.gif"), launcher.TabSearch, func(s *session) {
		searchScript(s)
		s.typing("fire", 150) // Firefox is open: switch to it, or open another
		s.clear(30)
		s.key(fyne.KeyTab, 170) // the Windows tab
		s.key(fyne.KeyTab, 20)  // Browse
		s.key(fyne.KeyTab, 90)  // System
		s.key(fyne.KeyTab, 60)  // round to Search
		pinsTagsScript(s)
	})

	for _, name := range config.ThemeNames() {
		th, _ := config.LookupTheme(name)
		if name == "default" {
			continue // follows the desktop, so it is "dark" or "light" here anyway
		}
		a.Settings().SetTheme(newTheme(th))
		w := a.NewWindow("apptray")
		st := store.Memory()
		st.TogglePin("code") // so the shot shows a star too
		v := build(w, demoModel(st), launcher.TabSearch, "")
		w.Resize(fyne.NewSize(480, v.heightFor(7)))
		writePNG(t, filepath.Join(dir, "themes", name+".png"), w.Canvas().Capture())
		w.Close()
	}
}

// session is one recording: a fresh window, keys to press, frames to keep.
type session struct {
	w     fyne.Window
	input *searchEntry
	rec   recorder
}

func (s *session) hold(cs int) { s.rec.frame(s.w.Canvas().Capture(), cs) }

func (s *session) key(name fyne.KeyName, cs int) {
	s.input.TypedKey(&fyne.KeyEvent{Name: name})
	s.hold(cs)
}

func (s *session) ctrl(name fyne.KeyName, cs int) {
	s.input.TypedShortcut(&fynedesktop.CustomShortcut{KeyName: name, Modifier: fyne.KeyModifierControl})
	s.hold(cs)
}

// clear empties the search box with Ctrl+U. Not Esc: that closes apptray.
func (s *session) clear(cs int) { s.ctrl(fyne.KeyU, cs) }

func (s *session) typing(text string, cs int) {
	for _, r := range text {
		s.input.TypedRune(r)
		s.hold(16)
	}
	s.hold(cs)
}

// record plays script in a fresh window and writes what it showed to out.
// A store in memory: recording must not touch your real pins.
func record(t *testing.T, a fyne.App, out string, tab launcher.Tab, script func(*session)) {
	recordModel(t, a, out, demoModel(store.Memory()), tab, script)
}

// recordModel is record, in a world of your choosing.
func recordModel(t *testing.T, a fyne.App, out string, m launcher.Model, tab launcher.Tab, script func(*session)) {
	w := a.NewWindow("apptray")
	defer w.Close()
	v := build(w, m, tab, "")
	w.Resize(fyne.NewSize(600, v.heightFor(8)))
	s := &session{w: w, input: v.input}
	script(s)

	f := create(t, out)
	defer f.Close()
	if err := gif.EncodeAll(f, s.rec.gif()); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d frames)", out, len(s.rec.frames))
}

// windowsScript: apptray opened as a window switcher (-mode windows). The
// app first, the title after it; a window that needs you is badged; Tab
// walks the list as Alt-Tab does; typing filters by app or title.
func windowsScript(s *session) {
	s.hold(200)            // most recent first; the one you are in, last
	s.key(fyne.KeyTab, 50) // Tab moves down
	s.key(fyne.KeyTab, 90)
	s.typing("notes", 150) // by title
	s.clear(30)
	s.typing("dota", 150) // a Steam game shows by its name
	s.clear(80)
}

// searchScript: fuzzy search, keywords, and > for commands.
func searchScript(s *session) {
	s.typing("thb", 120) // fuzzy: Thunderbird
	s.clear(40)
	s.typing("patch", 150) // no name matches: qpwgraph is found by its keywords
	s.clear(40)
	s.typing(">", 90)    // a command: history and programs on $PATH
	s.typing("top", 150) // Enter runs it, Shift+Enter runs it in a terminal
	s.clear(60)
}

// pinsTagsScript: pin an app, then tag it into a group of your own.
func pinsTagsScript(s *session) {
	s.typing("code", 60)
	s.key(fyne.KeyDown, 50) // past the open window, onto the app
	s.ctrl(fyne.KeyS, 150)  // pin it
	s.ctrl(fyne.KeyT, 90)   // tag it
	s.typing("Work", 60)
	s.key(fyne.KeyReturn, 160) // "New group: Work"; Code is pinned, up top
	s.key(fyne.KeyTab, 20)
	s.key(fyne.KeyTab, 60) // Browse,
	s.typing("wo", 160)    // where Work is now a group of its own
	s.clear(20)
	s.key(fyne.KeyTab, 20) // past Power,
	s.key(fyne.KeyTab, 60) // round to Search
}

// systemScript: the System tab. Quick settings with their states, then the
// power actions; the selection steps over the headings; Reboot asks before
// it does anything, and moving away forgets the question.
func systemScript(s *session) {
	s.hold(170)             // on Night light, under the heading
	s.key(fyne.KeyDown, 30) // Do not disturb
	s.key(fyne.KeyDown, 30) // Screenshot: the hint shows its command
	s.key(fyne.KeyDown, 40) // over "Session" to Lock screen
	s.key(fyne.KeyDown, 20)
	s.key(fyne.KeyDown, 20)
	s.key(fyne.KeyDown, 20)
	s.key(fyne.KeyDown, 60)    // Reboot
	s.key(fyne.KeyReturn, 200) // "Enter again to reboot"
	s.key(fyne.KeyUp, 60)      // moving away forgets it
	s.typing("night", 150)     // filter by name: the headings go
	s.clear(60)
}

// demoActions are the demo's quick settings, as if their states had come
// back: night light on, do not disturb off, and a plain command. Nothing is
// run: the recording's one Enter, on Reboot, only asks.
func demoActions() ([]action.Action, map[string]action.State) {
	return []action.Action{
		{Name: "Night light", Command: "nightlight toggle", Status: "nightlight status"},
		{Name: "Do not disturb", Command: "dunstctl set-paused toggle", Status: "dunstctl is-paused | grep -q true"},
		{Name: "Screenshot", Command: "flameshot gui"},
	}, map[string]action.State{
		"Night light":    action.On,
		"Do not disturb": action.Off,
	}
}

func writePNG(t *testing.T, path string, img image.Image) {
	f := create(t, path)
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", path)
}

// create opens path for writing, making its directory first.
func create(t *testing.T, path string) *os.File {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// demoModel is the demo's world: the apps below and a handful of programs,
// with st for pins and history.
func demoModel(st *store.Store) launcher.Model {
	return launcher.Model{
		Entries:  demoApps(),
		Config:   config.Default(),
		Store:    st,
		Programs: func() []string { return []string{"btop", "git", "htop", "nvim", "ssh", "top", "vim"} },
		// Most recent first, the one you came from last, as wm.List gives them.
		Windows: []wm.Window{
			{ID: 1, Title: "Release notes - Mozilla Firefox", Class: "firefox", Workspace: "3"},
			{ID: 2, Title: "nvim notes.md", Class: "Alacritty", Workspace: "2"},
			{ID: 3, Title: "Friends List", Class: "steam", Workspace: "8", Urgent: true},
			{ID: 4, Title: "README.md - apptray - Code", Class: "Code", Workspace: "1"},
			{ID: 5, Title: "Dota 2", Class: "steam_app_570", Workspace: "9"},
			{ID: 6, Title: "Lo-fi beats to code to - Brave", Class: "Brave-browser", Workspace: "3"},
			{ID: 7, Title: "~/repos/apptray - Alacritty", Class: "Alacritty", Workspace: "1", Focused: true},
		},
		// A typical i3 machine: systemd, i3lock, swap on disk.
		Power: power.Actions(power.System{
			WM:          "i3",
			Has:         func(p string) bool { return p == "systemctl" || p == "i3lock" },
			SleepStates: "freeze mem disk",
			Swap:        true,
		}, nil),
	}
}

// demoApps is a believable menu, so the demo shows apptray rather than
// whatever happens to be installed on the machine recording it.
func demoApps() []desktop.Entry {
	apps := []desktop.Entry{
		{ID: "alacritty", Name: "Alacritty", Categories: []string{"System", "TerminalEmulator"}},
		{ID: "brave-browser", Name: "Brave", Categories: []string{"Network", "WebBrowser"}},
		{ID: "chromium", Name: "Chromium", Categories: []string{"Network", "WebBrowser"}},
		{ID: "code", Name: "Code", Categories: []string{"TextEditor", "Development"}},
		{ID: "firefox", Name: "Firefox", Categories: []string{"Network", "WebBrowser"}},
		{ID: "gimp", Name: "GIMP", Categories: []string{"Graphics"}},
		{ID: "inkscape", Name: "Inkscape", Categories: []string{"Graphics"}},
		{ID: "org.rncbc.qpwgraph", Name: "qpwgraph", GenericName: "PipeWire Graph",
			Keywords: []string{"Audio", "PipeWire", "Patchbay"}, Categories: []string{"AudioVideo"}},
		{ID: "libreoffice-writer", Name: "LibreOffice Writer", Categories: []string{"Office"}},
		{ID: "slack", Name: "Slack", Categories: []string{"Network"}},
		{ID: "steam", Name: "Steam", Categories: []string{"Game"}},
		{ID: "thunderbird", Name: "Thunderbird", Categories: []string{"Network", "Email"}},
		{ID: "vlc", Name: "VLC", Categories: []string{"AudioVideo"}},
	}
	for i := range apps {
		apps[i].Type = "Application"
		apps[i].NameLower = strings.ToLower(apps[i].Name)
	}
	// In the order desktop.Scan hands them over: by name, ignoring case.
	slices.SortFunc(apps, func(a, b desktop.Entry) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return apps
}

// recorder collects frames and turns them into one GIF.
type recorder struct {
	frames []image.Image
	delays []int // per frame, in hundredths of a second
}

func (r *recorder) frame(img image.Image, cs int) {
	r.frames = append(r.frames, img)
	r.delays = append(r.delays, cs)
}

// gif builds a single palette from the most common colours across every
// frame. A flat UI uses few colours, so this keeps text crisp, where a fixed
// palette such as Plan 9's would band the anti-aliasing.
func (r *recorder) gif() *gif.GIF {
	counts := map[color.RGBA]int{}
	for _, img := range r.frames {
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				counts[rgba(img.At(x, y))]++
			}
		}
	}
	common := make([]color.RGBA, 0, len(counts))
	for c := range counts {
		common = append(common, c)
	}
	slices.SortFunc(common, func(a, b color.RGBA) int { return counts[b] - counts[a] })
	pal := make(color.Palette, 0, 256)
	for _, c := range common[:min(256, len(common))] {
		pal = append(pal, c)
	}

	nearest := map[color.RGBA]uint8{} // the same few colours repeat endlessly
	g := &gif.GIF{Delay: r.delays}
	for _, img := range r.frames {
		b := img.Bounds()
		p := image.NewPaletted(b, pal)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := rgba(img.At(x, y))
				i, ok := nearest[c]
				if !ok {
					i = uint8(pal.Index(c))
					nearest[c] = i
				}
				p.SetColorIndex(x, y, i)
			}
		}
		g.Image = append(g.Image, p)
	}
	return g
}

func rgba(c color.Color) color.RGBA {
	r, g, b, _ := c.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0xff}
}
