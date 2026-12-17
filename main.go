package main

import (
	"flag"
	"log"
	"os"
	"strings"

	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/launcher"
	"apptray/internal/spawn"
	"apptray/internal/store"
	"apptray/internal/ui"
)

func main() {
	mode := flag.String("mode", "search", "start in: search, run, categories or power")
	themeName := flag.String("theme", "", "try a built-in theme, ignoring [theme] in the config: "+strings.Join(config.ThemeNames(), ", "))
	flag.Parse()

	// A typo'd -mode silently opening Search is worse than an error.
	tab, ok := launcher.ParseTab(*mode)
	if !ok {
		log.Fatalf("unknown -mode %q: want search, run, categories or power", *mode)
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

	entries, err := desktop.Scan(desktop.DefaultDirs())
	if err != nil {
		log.Fatal(err)
	}

	// The programs on $PATH, for the Run tab: what dmenu_run offers.
	programs := spawn.Programs(os.Getenv("PATH"))

	ui.Run(launcher.Model{Entries: entries, Config: cfg, Store: st, Programs: programs}, tab)
}
