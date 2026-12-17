package ui

import (
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"fyne.io/fyne/v2"
	fynedesktop "fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/launcher"
	"apptray/internal/store"
)

// TestDemoGIF records the README's demo. It drives the real window, built by
// the same build() that Run uses, through Fyne's headless test driver, so no
// display or screen recorder is needed and the GIF can never drift from the
// code. It is skipped unless asked for:
//
//	APPTRAY_DEMO_GIF=docs/demo.gif go test ./internal/ui -run TestDemoGIF
//
// A relative path is taken from the repository root.
func TestDemoGIF(t *testing.T) {
	out := os.Getenv("APPTRAY_DEMO_GIF")
	if out == "" {
		t.Skip("set APPTRAY_DEMO_GIF=docs/demo.gif to record the README demo")
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join("..", "..", out) // tests run in internal/ui
	}

	a := test.NewApp()
	defer test.NewApp() // leave a fresh app behind for any later test
	a.Settings().SetTheme(theme.DefaultTheme())
	w := a.NewWindow("apptray")
	w.Resize(fyne.NewSize(560, 380))

	// A store in memory: recording the demo must not touch your real pins.
	input := build(w, demoApps(), config.Default(), store.Memory(), launcher.TabSearch)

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

	key(fyne.KeyTab, 120) // Categories
	key(fyne.KeyDown, 40)
	key(fyne.KeyReturn, 140) // drill into Graphics
	key(fyne.KeyEscape, 50)
	key(fyne.KeyTab, 120) // Power
	key(fyne.KeyTab, 60)  // wraps back to Search

	key(fyne.KeyDown, 40)
	key(fyne.KeyDown, 60)
	ctrl(fyne.KeyP, 160) // pin Code: it jumps to the top with a star

	ctrl(fyne.KeyT, 90) // tag it
	typing("Work")
	key(fyne.KeyReturn, 140) // "New group: Work"

	key(fyne.KeyTab, 60) // Categories...
	typing("wo")         // ...where Work is now a group of its own

	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := gif.EncodeAll(f, rec.gif()); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d frames)", out, len(rec.frames))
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
		{ID: "libreoffice-writer", Name: "LibreOffice Writer", Categories: []string{"Office"}},
		{ID: "slack", Name: "Slack", Categories: []string{"Network"}},
		{ID: "steam", Name: "Steam", Categories: []string{"Game"}},
		{ID: "thunderbird", Name: "Thunderbird", Categories: []string{"Network", "Email"}},
		{ID: "vlc", Name: "VLC", Categories: []string{"AudioVideo"}},
	}
	for i := range apps {
		apps[i].Type = "Application"
	}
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
