// Package launcher turns the installed apps and the user's config into rows,
// whatever mode the window is in. It imports no GUI toolkit on purpose: the
// whole model is testable without a display.
package launcher

import (
	"fmt"
	"log"
	"slices"
	"strings"

	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/search"
	"apptray/internal/store"
)

// Item is one row in the list, whatever mode produced it.
//
// Folder and Run are what make a single row type enough for apps, categories
// and power actions: a row carries its own behaviour, so the UI never has to
// ask what kind of row it is holding.
type Item struct {
	Title    string       // "Firefox", "Internet", "Reboot"
	Subtitle string       // app: its groups. category: "". power: the command.
	Count    int          // categories only: how many apps are inside
	Folder   string       // non-empty: Enter drills into this category
	Run      func() error // non-nil: Enter performs this

	// Apps only. ID is what pinning and tagging act on, so a row without one
	// (a category, a power action) simply cannot be pinned or tagged.
	ID     string
	Pinned bool
}

// Tab is a mode: one of the entries in the tab strip.
type Tab int

const (
	TabSearch Tab = iota
	TabCategories
	TabPower
)

// TabNames is indexed by Tab.
var TabNames = []string{"Search", "Categories", "Power"}

// TabCount returns how many modes there are.
func TabCount() int { return len(TabNames) }

// ParseTab maps a -mode flag value to a Tab, case-insensitively.
// ok is false for anything that is not a mode name.
func ParseTab(s string) (Tab, bool) {
	for i, name := range TabNames {
		if strings.EqualFold(strings.TrimSpace(s), name) {
			return Tab(i), true
		}
	}
	return TabSearch, false
}

// Rows is the whole model. open is the category currently drilled into
// ("" when we are not inside one). s holds what was pinned and tagged on
// screen; its tags count as groups alongside the config's.
//
//	TabSearch                     -> apps matching query; with no query,
//	                                 every app, pinned ones first
//	TabCategories, open == ""     -> one row per group, filtered by GROUP NAME
//	TabCategories, open == "Work" -> the apps in "Work", filtered by app name
//	TabPower                      -> the power actions, filtered by title
//
// Rows never returns nil: "no matches" is an empty slice.
func Rows(entries []desktop.Entry, c config.Config, s *store.Store, tab Tab, open, query string) []Item {
	items := []Item{}

	switch {
	case tab == TabSearch:
		matched := search.Filter(entries, query)
		if strings.TrimSpace(query) == "" {
			// Pins lead only the unfiltered list. Once you type, the best
			// match wins: a pinned app that barely matches should not sit
			// above the one you are spelling out.
			matched = pinnedFirst(matched, s)
		}
		for _, e := range matched {
			items = append(items, appItem(e, c, s))
		}

	case tab == TabCategories && open == "":
		byGroup := groupIndex(entries, c, s)
		for _, name := range sortedKeys(byGroup) {
			if !matches(name, query) {
				continue
			}
			items = append(items, Item{
				Title:  name,
				Count:  byGroup[name],
				Folder: name, // non-empty, so Enter drills in
			})
		}

	case tab == TabCategories:
		// Inside a category: entries arrive sorted by name from desktop.Scan,
		// so filtering preserves that order.
		for _, e := range entries {
			if slices.Contains(groupsFor(e, c, s), open) && search.MatchEntry(e, query) {
				items = append(items, appItem(e, c, s))
			}
		}

	case tab == TabPower:
		for _, item := range Power() {
			if matches(item.Title, query) {
				items = append(items, item)
			}
		}
	}

	return items
}

// Counts returns how many rows each tab holds for an empty query, indexed by
// Tab. This is what the tab strip displays.
func Counts(entries []desktop.Entry, c config.Config, s *store.Store) []int {
	counts := make([]int, TabCount())
	for tab := range counts {
		counts[tab] = len(Rows(entries, c, s, Tab(tab), "", ""))
	}
	return counts
}

// TagRows is what the list shows while tagging the app id: the groups it
// could go in, filtered by query, each row's Run toggling id in that group.
//
//   - a group id was tagged with on screen: Run removes the tag
//   - a group id is in already, from the config or its category: no Run,
//     since there is nothing on screen to add or undo
//   - any other group: Run adds the tag
//
// When query names no existing group, a last "New group" row offers to
// create it. Last, so typing "wo" and pressing Enter picks "Work" rather than
// creating a group called "wo"; and when nothing else matches it is the only
// row, so typing a fresh name and pressing Enter just works.
//
// Like Rows, TagRows never returns nil.
func TagRows(entries []desktop.Entry, c config.Config, s *store.Store, id, query string) []Item {
	var app desktop.Entry
	for _, e := range entries {
		if e.ID == id {
			app = e
			break
		}
	}
	notFromStore := c.GroupsFor(app) // the groups a screen tag cannot undo

	items := []Item{}
	name := strings.TrimSpace(query)
	exact := false
	byGroup := groupIndex(entries, c, s)
	for _, group := range sortedKeys(byGroup) {
		if !matches(group, query) {
			continue
		}
		exact = exact || strings.EqualFold(group, name)
		item := Item{Title: group, Subtitle: AppCount(byGroup[group])}
		switch {
		case s.HasTag(id, group):
			item.Subtitle = "tagged · Enter removes"
			item.Run = toggleTag(s, id, group)
		case slices.Contains(notFromStore, group):
			item.Subtitle = "already in"
		default:
			item.Run = toggleTag(s, id, group)
		}
		items = append(items, item)
	}

	if name != "" && !exact {
		items = append(items, Item{Title: "New group: " + name, Run: toggleTag(s, id, name)})
	}
	return items
}

// AppCount is "1 app" or "N apps", for the rows that show how full a group is.
func AppCount(n int) string {
	if n == 1 {
		return "1 app"
	}
	return fmt.Sprintf("%d apps", n)
}

func toggleTag(s *store.Store, id, group string) func() error {
	return func() error {
		_, err := s.ToggleTag(id, group)
		return err
	}
}

// Power returns the power actions, least destructive first.
//
// For now each Run only logs what it would do. Wiring up the real commands
// waits until navigation is proven, so a stray Enter cannot reboot the machine.
func Power() []Item {
	return []Item{
		stub("Lock", "loginctl lock-session"),
		stub("Reboot", "systemctl reboot"),
		stub("Poweroff", "systemctl poweroff"),
	}
}

func stub(title, command string) Item {
	return Item{
		Title:    title,
		Subtitle: command,
		Run: func() error {
			log.Printf("apptray: would run %q", command)
			return nil
		},
	}
}

// appItem renders one app as a row.
//
// e.Launch is a *method value*: it captures this entry's copy of the receiver
// and becomes a plain func() error, which is exactly the shape Item.Run wants.
// No closure over the loop variable, and no need for Item to know what a
// desktop entry is.
func appItem(e desktop.Entry, c config.Config, s *store.Store) Item {
	return Item{
		Title:    e.Name,
		Subtitle: strings.Join(groupsFor(e, c, s), ", "),
		Run:      e.Launch,
		ID:       e.ID,
		Pinned:   s.Pinned(e.ID),
	}
}

// groupsFor is every group e belongs to: the config's answer (your groups,
// else its category), then any tags added on screen. Screen tags add to the
// list rather than replace it, so tagging Firefox "Favorites" leaves it in
// Internet too.
func groupsFor(e desktop.Entry, c config.Config, s *store.Store) []string {
	groups := c.GroupsFor(e)
	for _, g := range s.Tags(e.ID) {
		if !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	return groups
}

// pinnedFirst moves pinned apps to the front, keeping the order within each
// half. It builds a new slice: search.Filter hands back its input untouched
// for an empty query, so entries may be the caller's own and must not be
// reordered in place.
func pinnedFirst(entries []desktop.Entry, s *store.Store) []desktop.Entry {
	out := make([]desktop.Entry, 0, len(entries))
	for _, e := range entries {
		if s.Pinned(e.ID) {
			out = append(out, e)
		}
	}
	for _, e := range entries {
		if !s.Pinned(e.ID) {
			out = append(out, e)
		}
	}
	return out
}

// groupIndex counts how many of entries fall into each group. Groups named in
// the config but with nothing installed never appear, because the count is
// built from the entries rather than from the config.
func groupIndex(entries []desktop.Entry, c config.Config, s *store.Store) map[string]int {
	byGroup := map[string]int{}
	for _, e := range entries {
		for _, name := range groupsFor(e, c, s) {
			byGroup[name]++
		}
	}
	return byGroup
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys) // map order is random; the list must not reshuffle
	return keys
}

// matches applies the same fuzzy rule search.Filter uses on app names to the
// places where we filter plain strings: group names and power actions. One
// rule everywhere, so typing behaves the same whichever tab you are on.
func matches(s, query string) bool {
	return search.Match(s, query)
}
