package main

import (
	"testing"

	"apptray/internal/benchfix"
	"apptray/internal/config"
)

// BenchmarkStartupBeforeWindow is what main waits for before it shows the
// window, besides the GUI toolkit (which it starts meanwhile): the config,
// then the apps, the open windows and the saved state, read in parallel.
// The $PATH scan is not in it: main starts that once the window is up.
//
//	go test -run '^$' -bench Startup .
func BenchmarkStartupBeforeWindow(b *testing.B) {
	benchfix.Setup(b)
	b.ResetTimer()
	for range b.N {
		cfg, err := config.Load(config.DefaultPath())
		if err != nil {
			b.Fatal(err)
		}
		d := startLoading(cfg).wait()
		if d.storeErr != nil || d.scanErr != nil || len(d.entries) < 200 || len(d.windows) != 32 {
			b.Fatal(d.storeErr, d.scanErr, len(d.entries), len(d.windows))
		}
	}
}
