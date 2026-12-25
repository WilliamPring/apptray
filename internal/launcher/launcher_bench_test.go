package launcher

// What a keystroke costs the model: one Rows call per key, on an Arch
// desktop's worth of apps, programs and windows (see benchfix).
//
//	go test -run '^$' -bench . ./internal/launcher

import (
	"testing"
	"time"

	"apptray/internal/benchfix"
	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/spawn"
	"apptray/internal/store"
	"apptray/internal/wm"
)

// benchModel is the fixture as the window sees it: used apps, two pins,
// three past commands, 32 windows, and Prepared, as ui.build does.
func benchModel(b *testing.B) Model {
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
	s.TogglePin(entries[3].ID)
	s.TogglePin(entries[9].ID)
	for _, c := range []string{"htop", "xrandr --auto", "git status"} {
		s.RecordRun(c)
	}
	var windows []wm.Window
	classes := []string{"firefox", "Code", "Alacritty", "Slack", "discord", "Spotify", "steam", "thunderbird", "Gimp", "obsidian"}
	for i := range 32 {
		windows = append(windows, wm.Window{ID: int64(i + 1), Title: "Some title - app", Class: classes[i%len(classes)], Workspace: "1"})
	}
	programs := spawn.Programs(fx.Path)
	return Model{Entries: entries, Config: config.Default(), Store: s,
		Programs: func() []string { return programs }, Windows: windows}.Prepared()
}

// typing is every prefix of each query: one per keystroke.
func typing(queries ...string) []string {
	var keys []string
	for _, q := range queries {
		for i := 1; i <= len(q); i++ {
			keys = append(keys, q[:i])
		}
	}
	return keys
}

func benchKeys(b *testing.B, tab Tab, keys []string) {
	m := benchModel(b)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, k := range keys {
			m.Rows(tab, "", k)
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(keys))/1000, "µs/key")
}

func BenchmarkKeystrokeSearch(b *testing.B) {
	benchKeys(b, TabSearch, typing("firefox", "visual studio", "thb", "steam", "app042 ed", "zzzz"))
}

func BenchmarkKeystrokeRun(b *testing.B) {
	benchKeys(b, TabSearch, typing(">htop", ">bin1-prog12"))
}

func BenchmarkKeystrokeWindows(b *testing.B) {
	benchKeys(b, TabWindows, typing("firefox", "title"))
}

func BenchmarkOpenEmptySearch(b *testing.B) {
	m := benchModel(b)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		m.Rows(TabSearch, "", "")
	}
}
