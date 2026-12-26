package launcher

import (
	"log"
	"slices"
	"strings"

	"apptray/internal/search"
	"apptray/internal/spawn"
	"apptray/internal/store"
)

// runRows is what Search shows after ">": what dmenu_run offers, plus memory.
// query is what follows the ">".
//
//   - Once the query looks like a whole command line (a space, a pipe, a
//     $VAR...), the first row runs exactly that, followed by past commands
//     that contain it. Programs are not listed: "git sta" is a command with
//     arguments, not the start of a program's name.
//   - Otherwise: commands run before that match, most recent first, then the
//     programs on $PATH that match, best match first. When the query names
//     no program exactly (./script.sh, a typo you mean), a last row runs it
//     as typed.
func (m Model) runRows(query string) []Item {
	line := strings.TrimSpace(query)

	history := m.Store.Runs()
	var items []Item

	if strings.ContainsAny(line, " \t|;&<>$~*") {
		items = append(items, m.commandItem(line))
		for _, h := range history {
			if h != line && strings.Contains(h, line) {
				items = append(items, m.runItem(h, "recent", h))
			}
		}
		return items
	}

	exact := false
	for _, h := range history {
		if search.Match(h, line) {
			items = append(items, m.runItem(h, "recent", h))
			exact = exact || h == line
		}
	}

	type hit struct {
		name  string
		score int
	}
	var hits []hit
	var programs []string
	if m.Programs != nil {
		programs = m.Programs() // waits, the first time, for the $PATH scan started at launch
	}
	for _, p := range programs {
		if score, ok := search.Score(p, line); ok && !slices.Contains(history, p) {
			hits = append(hits, hit{p, score})
		}
	}
	// Stable: equal scores keep the alphabetical order Programs gave us.
	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })
	// Sized once: there can be thousands of rows, and an Item is big.
	items = slices.Grow(items, len(hits)+1)
	for _, h := range hits {
		items = append(items, m.runItem(h.name, "", h.name))
		exact = exact || h.name == line
	}

	if line != "" && !exact {
		items = append(items, m.commandItem(line))
	}
	if items == nil {
		items = []Item{} // never nil, like Rows
	}
	return items
}

// commandItem is the row that runs exactly what was typed.
func (m Model) commandItem(line string) Item {
	return m.runItem("Run: "+line, "Shift+Enter in a terminal", line)
}

// runItem is a row that runs line through the shell: Enter on its own,
// Shift+Enter inside a terminal, for programs such as htop that draw in one.
//
// The closures hold the store, not m: there can be thousands of these rows
// (every program on $PATH), and a closure holding m copies the whole Model.
func (m Model) runItem(title, subtitle, line string) Item {
	st := m.Store
	return Item{
		Title:    title,
		Subtitle: subtitle,
		Run:      func() error { return run(st, line, false) },
		Terminal: func() error { return run(st, line, true) },
		Kind:     KindCommand,
	}
}

// run starts line and remembers it in the run history.
func run(st *store.Store, line string, inTerminal bool) error {
	argv := spawn.Shell(line)
	if inTerminal {
		var err error
		if argv, err = spawn.InTerminal(argv); err != nil {
			return err
		}
	}
	if err := spawn.Start("run", argv); err != nil {
		return err
	}
	// The command is already running; failing to remember it is no reason
	// to keep the window open and report a failure.
	if err := st.RecordRun(line); err != nil {
		log.Printf("apptray: saving run history: %v", err)
	}
	return nil
}
