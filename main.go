package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/launcher"
	"apptray/internal/power"
	"apptray/internal/single"
	"apptray/internal/spawn"
	"apptray/internal/store"
	"apptray/internal/ui"
	"apptray/internal/wm"
)

// version is set at build time by a package build, which has no git to ask:
//
//	go build -ldflags "-X main.version=1.1.0"
//
// Left empty, it comes from what Go records in the binary (see versionString).
var version = ""

// versionString is what -version prints. A build from a git checkout knows
// its own version: the tag it was built at, or for anything in between, the
// last tag, the commit and whether there were uncommitted changes, such as
// v1.1.1-0.20261228101500-eaad4c7a1b2c+dirty. That tells a bug report exactly
// what was running.
func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return strings.TrimPrefix(bi.Main.Version, "v")
	}
	return "unknown (built without git; see CONTRIBUTING.md)"
}

// started is as close to the process starting as Go code gets: package
// variables are set before main runs. APPTRAY_TIMINGS counts from here.
var started = time.Now()

func main() {
	versionFlag := flag.Bool("version", false, "print version and exit")
	mode := flag.String("mode", "search", "start in: search, windows, browse, system, power (System, on Lock screen), or run (Search with > typed)")
	themeName := flag.String("theme", "", "try a built-in theme, ignoring [theme] in the config: "+strings.Join(config.ThemeNames(), ", "))
	flag.Parse()

	// Print version and exit if -version flag is set
	if *versionFlag {
		fmt.Printf("apptray version %s\n", versionString())
		os.Exit(0)
	}
	// APPTRAY_TIMINGS=1 prints where the time to open the window went.
	clock := newTimings(os.Getenv("APPTRAY_TIMINGS") != "")

	// A typo'd -mode silently opening Search is worse than an error.
	if _, _, ok := launcher.ParseMode(*mode); !ok {
		log.Fatalf("unknown -mode %q: want search, windows, browse, system, power or run", *mode)
	}

	// One apptray at a time: if one is open, it gets this -mode and switches
	// to it, or closes if it shows that mode already. Checked before reading
	// anything, so the second press is quick.
	inst, err := single.Claim(single.DefaultPath(), *mode)
	switch {
	case err != nil:
		log.Printf("apptray: %v (a second press will open a second apptray)", err)
	case inst == nil:
		return // the open one has the request
	}
	defer inst.Release()
	var requests <-chan string
	if inst != nil {
		requests = inst.Requests
	}
	clock.mark("single instance")

	// A missing config file is not an error: it means defaults. Read first,
	// and on its own: it is tiny, and the GUI needs its theme to start.
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		log.Fatal(err)
	}
	for _, w := range cfg.Warnings {
		log.Print(w) // e.g. a key binding it could not read; defaults are used
	}
	// -theme is for trying themes out before writing one into the config.
	if *themeName != "" {
		th, ok := config.LookupTheme(*themeName)
		if !ok {
			log.Fatalf("unknown -theme %q: want one of %s", *themeName, strings.Join(config.ThemeNames(), ", "))
		}
		cfg.Theme = th
	}
	clock.mark("config")

	// The apps, the open windows and the saved pins are read in the
	// background while the GUI toolkit starts up, which takes longer than
	// all of them together: the window waits for whichever finishes last,
	// not for their sum.
	data := startLoading(cfg)
	gui := ui.New(cfg.Theme)
	clock.mark("GUI toolkit")
	d := data.wait()
	clock.mark("apps and windows")
	clock.note(d.took)

	// A damaged state file or an unreadable folder of apps is worked around,
	// never fatal: started from an i3 key, apptray has nowhere to print why it
	// did not open, so the key would just seem broken. The window says what
	// happened instead, and stderr gets it too, for a terminal.
	var warnings []string
	if d.scanErr != nil {
		// One line per folder; the window has one line for all of them.
		d.scanErr = fmt.Errorf("skipped apps in folders it could not read: %s", strings.ReplaceAll(d.scanErr.Error(), "\n", "; "))
	}
	for _, err := range []error{d.storeErr, d.scanErr} {
		if err != nil {
			log.Printf("apptray: %v", err)
			warnings = append(warnings, sentence(err.Error()))
		}
	}

	// The programs on $PATH, for ">" commands: what dmenu_run offers. Thousands
	// of files to look at, and only ">" needs them, so they are listed once
	// the window is up; typing ">" before that waits for the list.
	programs := sync.OnceValue(func() []string { return spawn.Programs(os.Getenv("PATH")) })
	gui.OnShown = func() {
		clock.mark("window shown")
		clock.print()
		go programs()
	}

	model := launcher.Model{Entries: d.entries, Config: cfg, Store: d.store, Programs: programs,
		Windows: d.windows, Power: d.power, Actions: cfg.Actions, Warnings: warnings}

	// i3 draws nothing over a fullscreen window but its own dialogs, so
	// opened from a fullscreen game, apptray would be hidden behind it. Take
	// the game out of fullscreen while apptray is open, and put it back
	// afterwards unless that would cover what you chose (see
	// Result.RestoreFullscreen). Done here, with nothing left that can fail
	// before the window shows, and undone in a defer, so the game gets its
	// fullscreen back even if the window panics.
	var res ui.Result
	if game, ok := wm.FocusedFullscreen(d.windows); ok {
		if err := wm.SetFullscreen(game.ID, wm.NotFullscreen); err != nil {
			log.Printf("apptray: %v", err)
		} else {
			defer func() {
				if res.RestoreFullscreen(game) {
					// Fails harmlessly if you closed the game from apptray.
					if err := wm.SetFullscreen(game.ID, game.Fullscreen); err != nil {
						log.Printf("apptray: %v", err)
					}
				}
			}()
		}
	}
	res = gui.Run(model, *mode, requests)
}

// sentence starts s with a capital letter: errors are written in lower
// case, to be wrapped; the window shows one on its own.
func sentence(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// loaded is everything read from disk and from the window manager before
// the window can show.
type loaded struct {
	store    *store.Store
	storeErr error // a warning: store is usable anyway (see store.Open)
	power    []power.Action

	entries []desktop.Entry
	scanErr error // a warning: folders that could not be read (see desktop.Scan)

	windows []wm.Window

	took map[string]time.Duration // how long each part took, for APPTRAY_TIMINGS
}

type loading struct {
	wg sync.WaitGroup
	mu sync.Mutex
	d  loaded
}

// startLoading reads, in parallel, what the window will show.
func startLoading(cfg config.Config) *loading {
	l := &loading{d: loaded{took: map[string]time.Duration{}}}
	l.run("state", func(d *loaded) {
		// Pins and tags made on screen. Like the config, a missing file means
		// nothing yet.
		d.store, d.storeErr = store.Open(store.DefaultPath(), time.Now())
		d.power = power.Actions(power.Detect(), cfg.Power)
	})
	l.run("apps", func(d *loaded) {
		d.entries, d.scanErr = desktop.Scan(desktop.DefaultDirs())
	})
	l.run("windows", func(d *loaded) {
		// The open windows, for Search and the Windows tab. Asked before
		// apptray's own window shows, so the window you came from is the one
		// marked focused. Outside i3 or sway there is no one to ask, and there
		// are simply no windows to switch to.
		windows, err := wm.List()
		if err != nil {
			log.Printf("apptray: no window switching: %v", err)
		}
		d.windows = windows
	})
	return l
}

// run starts part in the background. Each part fills in its own fields of
// loaded, so only the timings need the lock.
func (l *loading) run(name string, part func(*loaded)) {
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		t := time.Now()
		part(&l.d)
		l.mu.Lock()
		l.d.took[name] = time.Since(t)
		l.mu.Unlock()
	}()
}

// wait blocks until every part has finished.
func (l *loading) wait() loaded {
	l.wg.Wait()
	return l.d
}

// timings records how long each step of opening the window took, for
// APPTRAY_TIMINGS=1: the evidence for, or against, a change being faster.
type timings struct {
	on    bool
	last  time.Time
	steps []string
}

func newTimings(on bool) *timings { return &timings{on: on, last: started} }

// mark ends a step on the main goroutine: how long since the last mark.
func (t *timings) mark(step string) {
	if !t.on {
		return
	}
	now := time.Now()
	t.steps = append(t.steps, fmt.Sprintf("%s %s", step, ms(now.Sub(t.last))))
	t.last = now
}

// note records how long the background parts took, each on its own.
func (t *timings) note(took map[string]time.Duration) {
	if !t.on {
		return
	}
	var parts []string
	for _, name := range []string{"apps", "windows", "state"} {
		parts = append(parts, fmt.Sprintf("%s %s", name, ms(took[name])))
	}
	t.steps = append(t.steps, "(in the background: "+strings.Join(parts, ", ")+")")
}

func (t *timings) print() {
	if !t.on {
		return
	}
	fmt.Fprintf(os.Stderr, "apptray: %s total: %s\n", ms(time.Since(started)), strings.Join(t.steps, " · "))
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000) }
