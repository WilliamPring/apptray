package launcher

import (
	"slices"
	"strings"

	"apptray/internal/search"
	"apptray/internal/wm"
)

// windowRows is the Windows tab: the open windows, and Enter switches to one.
//
// With no query they keep wm.List's order: most recently used first, the
// window you came from last. Typing matches a window's title or its app,
// whichever fits better, best first: "fire" finds Firefox whatever page it
// shows, "readme" finds the editor with README.md open.
func (m Model) windowRows(query string) []Item {
	type hit struct {
		w     wm.Window
		score int
	}
	var hits []hit
	for _, w := range m.Windows {
		best, found := 0, false
		for _, s := range []string{w.Title, w.Class} {
			if score, ok := search.Score(s, query); ok && (!found || score > best) {
				best, found = score, true
			}
		}
		if found {
			hits = append(hits, hit{w, best})
		}
	}
	// Stable: equal scores, and every window when there is no query, keep
	// the recency order.
	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })

	items := []Item{}
	for _, h := range hits {
		items = append(items, windowItem(h.w))
	}
	return items
}

// windowItem renders a window as a row: its title, then its app, lighter,
// unless the title already names it ("Release notes - Mozilla Firefox").
func windowItem(w wm.Window) Item {
	id := w.ID
	detail := w.Class
	if strings.Contains(strings.ToLower(w.Title), strings.ToLower(w.Class)) {
		detail = ""
	}
	return Item{
		Title:    w.Title,
		Detail:   detail,
		Subtitle: "workspace " + w.Workspace,
		Run:      func() error { return wm.Focus(id) },
		Kind:     KindWindow,
	}
}
