package launcher

import (
	"slices"
	"strings"

	"workflow-orchestrator/internal/desktop"
	"workflow-orchestrator/internal/search"
	"workflow-orchestrator/internal/wm"
)

// windowRows is the Windows tab: the open windows, and Enter switches to one.
//
// With no query they keep wm.List's order: most recently used first, the
// window you came from last. So Enter straight away goes back to the window
// you were in before, as Alt-Tab does. Nothing jumps that queue, not even a
// window that wants attention: it gets a badge, and a key of its own.
//
// Typing matches a window's app or its title, whichever fits better, best
// first: "fire" finds Firefox whatever page it shows, "readme" finds the
// editor with README.md open.
func (m Model) windowRows(query string) []Item {
	type hit struct {
		item  Item
		score int
	}
	var hits []hit
	for _, w := range m.Windows {
		item := m.windowItem(w)
		best, found := 0, false
		for _, s := range []string{item.Title, item.Detail, w.Class} {
			if score, ok := search.Score(s, query); ok && (!found || score > best) {
				best, found = score, true
			}
		}
		if found {
			hits = append(hits, hit{item, best})
		}
	}
	// Stable: equal scores, and every window when there is no query, keep
	// the recency order.
	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })

	items := []Item{}
	for _, h := range hits {
		items = append(items, h.item)
	}
	return items
}

// windowItem renders a window as a row: the app it belongs to, by its real
// name, then what it shows, with the app's name trimmed off the end:
//
//	"Release notes - Mozilla Firefox" (class firefox) -> Firefox  Release notes
//
// A Steam game's class (steam_app_570) means nothing to anyone, so its title,
// the game's name, becomes the app.
func (m Model) windowItem(w wm.Window) Item {
	id := w.ID
	item := Item{
		Subtitle:  w.Workspace,
		Run:       func() error { return wm.Focus(id) },
		Close:     func() error { return wm.Close(id) },
		Bring:     func() error { return wm.BringHere(id) },
		Kind:      KindWindow,
		Window:    w.ID,
		Workspace: w.Workspace,
		Current:   w.Focused,
		Urgent:    w.Urgent,
	}
	switch app, ok := m.appFor(w.Class); {
	case strings.HasPrefix(w.Class, "steam_app_"):
		item.Title, item.Detail, item.Careful = w.Title, "Steam game", true
	case ok:
		item.Title, item.Detail = app.Name, trimTitle(w.Title, app.Name, w.Class)
	default:
		item.Title, item.Detail = w.Class, trimTitle(w.Title, w.Class, w.Class)
	}
	if item.Title == "" {
		item.Title, item.Detail = w.Title, ""
	}
	return item
}

// appFor is the installed app whose windows carry class, if any.
func (m Model) appFor(class string) (desktop.Entry, bool) {
	for _, e := range m.Entries {
		if e.OwnsWindow(class) {
			return e, true
		}
	}
	return desktop.Entry{}, false
}

// trimTitle drops a trailing " - App" from a window title, the way most apps
// end theirs, when that last part names the app (by its name or class):
// "README.md - workflow-orchestrator - Code" becomes "README.md - workflow-orchestrator". A title that is
// nothing but the app's name says nothing more, so it becomes "".
func trimTitle(title, app, class string) string {
	names := func(s string) bool {
		s = strings.ToLower(strings.TrimSpace(s))
		return s != "" && (strings.Contains(s, strings.ToLower(app)) || strings.Contains(s, strings.ToLower(class)))
	}
	for _, sep := range []string{" - ", " — ", " – ", " | "} {
		if i := strings.LastIndex(title, sep); i > 0 && names(title[i+len(sep):]) {
			return strings.TrimSpace(title[:i])
		}
	}
	if strings.EqualFold(strings.TrimSpace(title), app) {
		return ""
	}
	return title
}
