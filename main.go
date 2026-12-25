package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"workflow-orchestrator/internal/clipboard"
	"workflow-orchestrator/internal/config"
	"workflow-orchestrator/internal/desktop"
	"workflow-orchestrator/internal/history"
	"workflow-orchestrator/internal/launcher"
	"workflow-orchestrator/internal/single"
	"workflow-orchestrator/internal/spawn"
	"workflow-orchestrator/internal/store"
	"workflow-orchestrator/internal/ui"
	"workflow-orchestrator/internal/wm"
)

const version = "1.0.0"

func main() {
	versionFlag := flag.Bool("version", false, "print version and exit")
	mode := flag.String("mode", "search", "start in: search, windows, browse, or run (Search with > typed)")
	themeName := flag.String("theme", "", "try a built-in theme, ignoring [theme] in the config: "+strings.Join(config.ThemeNames(), ", "))
	flag.Parse()

	// Print version and exit if -version flag is set
	if *versionFlag {
		fmt.Printf("workflow-orchestrator version %s\n", version)
		os.Exit(0)
	}

	// A typo'd -mode silently opening Search is worse than an error.
	tab, query, ok := launcher.ParseMode(*mode)
	if !ok {
		log.Fatalf("unknown -mode %q: want search, windows, browse or run", *mode)
	}

	// One workflow-orchestrator at a time: if one is open, it gets this -mode and switches
	// to it, or closes if it shows that mode already. Checked before scanning
	// anything, so the second press is quick.
	inst, err := single.Claim(single.DefaultPath(), *mode)
	switch {
	case err != nil:
		log.Printf("workflow-orchestrator: %v (a second press will open a second workflow-orchestrator)", err)
	case inst == nil:
		return // the open one has the request
	}
	defer inst.Release()
	var requests <-chan string
	if inst != nil {
		requests = inst.Requests
	}

	// A missing config file is not an error: it means defaults.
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

	// Pins and tags made on screen. Like the config, a missing file means
	// nothing yet; a corrupt one is fatal rather than silently overwritten.
	st, err := store.Load(store.DefaultPath())
	if err != nil {
		log.Fatalf("reading saved pins and tags: %v", err)
	}

	// Launch history for recent apps feature
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatalf("getting home directory: %v", err)
	}
	histPath := filepath.Join(home, ".config", "workflow-orchestrator", "launch_history.json")
	hist, err := history.NewLaunchHistory(histPath)
	if err != nil {
		log.Printf("workflow-orchestrator: loading launch history: %v (using empty)", err)
		hist = &history.LaunchHistory{Records: []history.LaunchRecord{}}
	}

	// Clipboard history for >clipboard command
	clipPath := filepath.Join(home, ".config", "workflow-orchestrator", "clipboard_history.json")
	clip := clipboard.NewClipboardHistory(clipPath)

	entries, err := desktop.Scan(desktop.DefaultDirs())
	if err != nil {
		log.Fatal(err)
	}

	// The programs on $PATH, for ">" commands: what dmenu_run offers.
	programs := spawn.Programs(os.Getenv("PATH"))

	// The open windows, for Search and the Windows tab. Asked now, before
	// workflow-orchestrator's own window exists, so the window you came from is the one
	// marked focused. Outside i3 or sway there is no one to ask, and there
	// are simply no windows to switch to.
	windows, err := wm.List()
	if err != nil {
		log.Printf("workflow-orchestrator: no window switching: %v", err)
	}

	// i3 draws nothing over a fullscreen window but its own dialogs, so
	// opened from a fullscreen game, workflow-orchestrator would be hidden behind it. Take
	// the game out of fullscreen while workflow-orchestrator is open, and put it back
	// afterwards unless that would cover what you chose (see
	// Result.RestoreFullscreen).
	game, fullscreen := wm.FocusedFullscreen(windows)
	if fullscreen {
		if err := wm.SetFullscreen(game.ID, wm.NotFullscreen); err != nil {
			log.Printf("workflow-orchestrator: %v", err)
			fullscreen = false
		}
	}

	res := ui.Run(launcher.Model{Entries: entries, Config: cfg, Store: st, Programs: programs, Windows: windows, History: hist, Clipboard: clip}, tab, query, requests)

	if fullscreen && res.RestoreFullscreen(game) {
		// Fails harmlessly if you closed the game from workflow-orchestrator.
		if err := wm.SetFullscreen(game.ID, game.Fullscreen); err != nil {
			log.Printf("workflow-orchestrator: %v", err)
		}
	}
}
