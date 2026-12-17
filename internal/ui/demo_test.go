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

	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/launcher"
	"apptray/internal/store"
)

// TestDocs records the README's pictures: the demo GIF, and a screenshot of
// every built-in theme. It drives the real window, built by the same build()
// that Run uses, through Fyne's headless test driver, so no display or screen
// recorder is needed and the pictures can never drift from the code. It is
// skipped unless asked for:
//
//	APPTRAY_DOCS=docs go test ./internal/ui -run TestDocs
//
// It writes docs/demo.gif and docs/themes/<name>.png. A relative path is
// taken from the repository root.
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

	recordDemo(t, a, filepath.Join(dir, "demo.gif"))

	for _, name := range config.ThemeNames() {
		th, _ := config.LookupTheme(name)
		if name == "default" {
			continue // follows the desktop, so it is "dark" or "light" here anyway
		}
		a.Settings().SetTheme(newTheme(th))
		w := a.NewWindow("apptray")
		w.Resize(fyne.NewSize(460, 300))
		st := store.Memory()
		st.TogglePin("code") // so the shot shows a star too
		build(w, demoModel(st), launcher.TabSearch)
		writePNG(t, filepath.Join(dir, "themes", name+".png"), w.Canvas().Capture())
		w.Close()
	}
}

// recordDemo plays a short session (search, tabs, a category, pin, tag)
// and writes it to out as a GIF.
func recordDemo(t *testing.T, a fyne.App, out string) {
	a.Settings().SetTheme(newTheme(config.Theme{Mode: config.ModeDark}))
	w := a.NewWindow("apptray")
	w.Resize(fyne.NewSize(560, 380))
	defer w.Close()

	// A store in memory: recording the demo must not touch your real pins.
	input := build(w, demoModel(store.Memory()), launcher.TabSearch)

	var rec recorder
	hold := func(cs int) { rec.frame(w.Canvas().Capture(), cs) }
	key := func(name fyne.KeyName, cs int) {
		input.TypedKey(&fyne.KeyEvent{Name: name})
		hold(cs)
	}
	ctrl := func(name fyne.KeyName, cs int) {
		input.TypedShortcut(&fynedesktop.CustomShortcut{KeyName: name, Modifier: fyne.KeyModifierControl})
		hold(cs)
	}
	typing := func(s string) {
		for _, r := range s {
			input.TypedRune(r)
			hold(18)
		}
		hold(110)
	}

	hold(150) // every app, alphabetical

	typing("fire") // fuzzy search
	key(fyne.KeyEscape, 60)
	typing("patch") // no name matches: qpwgraph is found by its keywords
	key(fyne.KeyEscape, 60)

	key(fyne.KeyTab, 100) // Run: programs on $PATH, like dmenu_run
	typing("top")
	key(fyne.KeyEscape, 40)
	key(fyne.KeyTab, 120) // Categories
	key(fyne.KeyDown, 40)
	key(fyne.KeyReturn, 140) // drill into Games
	key(fyne.KeyEscape, 50)
	key(fyne.KeyTab, 120) // Power
	key(fyne.KeyTab, 60)  // wraps back to Search

	key(fyne.KeyDown, 40)
	key(fyne.KeyDown, 60)
	ctrl(fyne.KeyP, 160) // pin Code: it jumps to the top with a star

	ctrl(fyne.KeyT, 90) // tag it
	typing("Work")
	key(fyne.KeyReturn, 140) // "New group: Work"

	key(fyne.KeyTab, 30) // Run...
	key(fyne.KeyTab, 60) // ...Categories,
	typing("wo")         // where Work is now a group of its own

	f := create(t, out)
	defer f.Close()
	if err := gif.EncodeAll(f, rec.gif()); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d frames)", out, len(rec.frames))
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
		Programs: []string{"btop", "git", "htop", "nvim", "ssh", "top", "vim"},
	}
}

// demoApps is a believable menu, so the demo shows apptray rather than
// whatever happens to be installed on the machine recording it.
func demoApps() []desktop.Entry {
	apps := []desktop.Entry{
		{ID: "alacritty", Name: "Alacritty", Categories: []string{"System", "TerminalEmulator"}},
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
