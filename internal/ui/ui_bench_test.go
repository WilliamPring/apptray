package ui

// The whole keystroke inside apptray: Rows, then the list and its visible
// rows refilled and laid out, through Fyne's headless test driver. It
// paints no pixels, so it is the cost of apptray's code and Fyne's layout,
// not of the GPU.
//
//	go test -run '^$' -bench . ./internal/ui

import (
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"apptray/internal/benchfix"
	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/launcher"
	"apptray/internal/spawn"
	"apptray/internal/store"
	"apptray/internal/wm"
)

func benchTyping(b *testing.B, tab launcher.Tab, queries ...string) {
	fx := benchfix.Setup(b)
	entries, err := desktop.Scan(fx.AppDirs)
	if err != nil {
		b.Fatal(err)
	}
	s := store.Memory()
	now := time.Now()
	for i, e := range entries[:40] {
		for k := 0; k <= i%5; k++ {
			s.RecordLaunch(e.ID, now.Add(-time.Duration(i*k)*time.Hour))
		}
	}
	var windows []wm.Window
	classes := []string{"firefox", "Code", "Alacritty", "Slack", "discord", "Spotify", "steam", "thunderbird", "Gimp", "obsidian"}
	for i := range 32 {
		windows = append(windows, wm.Window{ID: int64(i + 1), Title: "Some title - app", Class: classes[i%len(classes)], Workspace: "1"})
	}
	programs := spawn.Programs(fx.Path)
	m := launcher.Model{Entries: entries, Config: config.Default(), Store: s,
		Programs: func() []string { return programs }, Windows: windows}

	a := test.NewApp()
	defer test.NewApp()
	w := a.NewWindow("apptray")
	v := build(w, m, tab, "")
	w.Resize(w.Content().MinSize().AddWidthHeight(0, 400))
	var keys []string
	for _, q := range queries {
		for i := 1; i <= len(q); i++ {
			keys = append(keys, q[:i])
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, k := range keys {
			v.input.SetText(k) // fires OnChanged, as typing does: a refresh
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(keys))/1000, "µs/key")
}

func BenchmarkUITypeSearch(b *testing.B) {
	benchTyping(b, launcher.TabSearch, "firefox", "visual studio", "thb", "steam", "app042 ed", "zzzz")
}

func BenchmarkUITypeRun(b *testing.B) {
	benchTyping(b, launcher.TabSearch, ">htop", ">bin1-prog12")
}

func BenchmarkUITypeWindows(b *testing.B) {
	benchTyping(b, launcher.TabWindows, "firefox", "title")
}
