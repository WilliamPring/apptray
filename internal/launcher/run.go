package launcher

import (
	"fmt"
	"log"
	"slices"
	"strings"

	"workflow-orchestrator/internal/clipboard"
	"workflow-orchestrator/internal/search"
	"workflow-orchestrator/internal/spawn"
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

	// Special case: >clipboard shows clipboard history
	if strings.HasPrefix(line, "clipboard") {
		return m.clipboardRows(line[len("clipboard"):])
	}

	history := m.Store.Runs()
	items := []Item{}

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
	for _, p := range m.Programs {
		if slices.Contains(history, p) {
			continue // already listed above, as a recent command
		}
		if score, ok := search.Score(p, line); ok {
			hits = append(hits, hit{p, score})
		}
	}
	// Stable: equal scores keep the alphabetical order Programs gave us.
	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })
	for _, h := range hits {
		items = append(items, m.runItem(h.name, "", h.name))
		exact = exact || h.name == line
	}

	if line != "" && !exact {
		items = append(items, m.commandItem(line))
	}
	return items
}

// commandItem is the row that runs exactly what was typed.
func (m Model) commandItem(line string) Item {
	return m.runItem("Run: "+line, "Shift+Enter in a terminal", line)
}

// runItem is a row that runs line through the shell: Enter on its own,
// Shift+Enter inside a terminal, for programs such as htop that draw in one.
func (m Model) runItem(title, subtitle, line string) Item {
	return Item{
		Title:    title,
		Subtitle: subtitle,
		Run:      func() error { return m.run(line, false) },
		Terminal: func() error { return m.run(line, true) },
		Kind:     KindCommand,
	}
}

// run starts line and remembers it in the run history.
func (m Model) run(line string, inTerminal bool) error {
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
	if err := m.Store.RecordRun(line); err != nil {
		log.Printf("workflow-orchestrator: saving run history: %v", err)
	}
	return nil
}

// clipboardRows shows clipboard history when >clipboard is typed.
func (m Model) clipboardRows(query string) []Item {
	items := []Item{}
	if m.Clipboard == nil {
		return items
	}
	entries := m.Clipboard.History(m.Config.ClipSize)
	// Show entries in reverse order (most recent last in UI = first in list)
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		text := e.Text
		if len(text) > 60 {
			text = text[:60] + "…"
		}
		// Capture index for closure
		idx := i
		items = append(items, Item{
			Title:    fmt.Sprintf("[%d] %s", len(entries)-i, text),
			Subtitle: "Click to copy to clipboard",
			Run: func() error {
				return clipboard.SetClipboard(entries[idx].Text)
			},
			Kind: KindCommand,
		})
	}
	if len(entries) == 0 {
		items = append(items, Item{
			Title:    "Clipboard history empty",
			Subtitle: "Copy something to start building history",
			Kind:     KindCommand,
		})
	}
	return items
}
