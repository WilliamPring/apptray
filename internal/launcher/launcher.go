// Package launcher turns the open windows, the installed apps, the programs
// on $PATH and the user's config into rows, whatever tab the window is on. It imports no GUI
// toolkit on purpose: the whole model is testable without a display.
package launcher

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"workflow-orchestrator/internal/clipboard"
	"workflow-orchestrator/internal/config"
	"workflow-orchestrator/internal/desktop"
	"workflow-orchestrator/internal/history"
	"workflow-orchestrator/internal/search"
	"workflow-orchestrator/internal/store"
	"workflow-orchestrator/internal/wm"
)

// Kind says what a row is, for the one thing the UI draws differently: the
// mark in front of the title. Behaviour never depends on it; that is what
// Folder, Run and Terminal are for.
type Kind int

const (
	KindApp     Kind = iota // an installed app
	KindWindow              // an open window: Enter switches to it
	KindCommand             // a command line: Enter runs it
	KindGroup               // a group in Browse, or one to tag into
)

// Item is one row in the list, whatever mode produced it.
//
// Folder and Run are what make a single row type enough for apps, categories
// and power actions: a row carries its own behaviour, so the UI never has to
// ask what kind of row it is holding.
type Item struct {
	Title    string       // "Firefox", "Internet", "Reboot"
	Detail   string       // shown lighter, after the title: an app's generic name ("Web Browser")
	Subtitle string       // app: its groups. category: "". power: the command.
	Count    int          // categories only: how many apps are inside
	Folder   string       // non-empty: Enter drills into this category
	Run      func() error // non-nil: Enter performs this
	Terminal func() error // non-nil: Shift+Enter performs this (a command, in a terminal)
	Kind     Kind

	// Apps only. ID is what pinning and tagging act on, so a row without one
	// (a category, a power action) simply cannot be pinned or tagged.
	ID     string
	Pinned bool

	// Windows only.
	Window    int64        // the window's id, so the UI can drop a row it closed
	Workspace string       // where it is: "3", "web", "scratchpad"
	Current   bool         // the window you were in when workflow-orchestrator opened
	Urgent    bool         // it wants your attention
	Close     func() error // closes the window
	Bring     func() error // Ctrl+Enter: moves the window onto your workspace
	Careful   bool         // closing loses work (a game): ask twice
}

// Tab is one of the entries in the tab strip.
type Tab int

// The order is the order of the strip. Search is where everything is
// (windows, apps, commands); the other tabs are narrower views of it.
// Windows comes straight after Search: switching windows is what you do
// most, one Tab away.
const (
	TabSearch Tab = iota
	TabWindows
	TabBrowse
)

// TabNames is indexed by Tab.
var TabNames = []string{"Search", "Windows", "Browse"}

// TabCount returns how many tabs there are.
func TabCount() int { return len(TabNames) }

// CommandPrefix starts a query that is a command to run rather than a search:
// ">htop". It is how Search does what dmenu_run does.
const CommandPrefix = ">"

// IsCommand reports whether query is a command line (see CommandPrefix).
func IsCommand(query string) bool { return strings.HasPrefix(query, CommandPrefix) }

// ParseMode maps a -mode flag value to the tab to open on and the text to
// start the search box with, case-insensitively:
//
//	search            -> Search
//	windows           -> Windows
//	browse/categories -> Browse ("categories" is the old name)
//	run               -> Search, with ">" typed: the command runner
//
// ok is false for anything else.
func ParseMode(s string) (tab Tab, query string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "search":
		return TabSearch, "", true
	case "windows":
		return TabWindows, "", true
	case "browse", "categories":
		return TabBrowse, "", true
	case "run":
		return TabSearch, CommandPrefix, true
	}
	return TabSearch, "", false
}

// Model is everything the rows are made from. Its zero value is not usable:
// Store must be set (store.Memory() will do).
type Model struct {
	Entries   []desktop.Entry // installed apps, sorted by name
	Config    config.Config
	Store     *store.Store // pins, tags and run history made on screen
	Programs  []string     // executables on $PATH, sorted, for ">" commands
	Windows   []wm.Window  // open windows, most recent first; empty outside i3/sway
	History   *history.LaunchHistory
	Clipboard *clipboard.ClipboardHistory
}

// Rows is the whole model. open is the group currently drilled into in
// Browse ("" when we are not inside one). The store's tags count as groups
// alongside the config's.
//
//	TabSearch, query ">..."   -> a command to run (see runRows)
//	TabSearch                 -> apps that match, the ones you use most
//	                             ranked higher, each right after its open
//	                             windows, then a last row running query as a
//	                             command; with no query: every app, pinned,
//	                             then most used, then the rest
//	TabWindows                -> open windows, by title or app (see windowRows)
//	TabBrowse, open == ""     -> one row per group, filtered by GROUP NAME
//	TabBrowse, open == "Work" -> the apps in "Work", filtered by app name
//
// Rows never returns nil: "no matches" is an empty slice.
func (m Model) Rows(tab Tab, open, query string) []Item {
	items := []Item{}
	entries, s := m.Entries, m.Store

	switch {
	case tab == TabSearch && IsCommand(query):
		items = m.runRows(strings.TrimPrefix(query, CommandPrefix))

	case tab == TabSearch:
		now := time.Now()
		// Compute frecency scores once, use them for both ranking and sorting.
		// This avoids O(n log n) repeated Frecency() calls during sort.
		allIDs := make([]string, len(entries))
		for i, e := range entries {
			allIDs[i] = e.ID
		}
		frecencies := s.Frecencies(allIDs, now)
		var matched []desktop.Entry

		// Use fuzzy search if configured
		if strings.TrimSpace(query) != "" && strings.TrimSpace(m.Config.SearchMode) == "fuzzy" {
			matched = search.FuzzySearch(query, entries)
		} else {
			matched = search.FilterBoosted(entries, query, func(e desktop.Entry) int {
				return usageBonus(frecencies[e.ID])
			})
			// Still use frecency-based ranking
			matched = search.RankResults(query, matched, frecencies)
		}
		
		typed := strings.TrimSpace(query) != ""
		
		if typed {
			// When searching: best match first
			for _, e := range matched {
				// Typing an app that is already open most likely means "take me
				// there", so its windows go right above it: Enter switches, and
				// Down, Enter opens another.
				for _, w := range m.Windows {
					if e.OwnsWindow(w.Class) {
						items = append(items, m.windowItem(w))
					}
				}
				items = append(items, m.appItem(e, query))
			}
			// Whatever you typed can also be run as a command. Last, so it never
			// takes Enter from an app that matched; alone when nothing did, so
			// typing a command and pressing Enter just works, as in dmenu.
			if line := strings.TrimSpace(query); line != "" {
				items = append(items, m.commandItem(line))
			}
		} else {
			// No query: Pins first, then recent, then most used, then rest
			matched = pinnedFirst(mostUsedFirst(matched, frecencies), s)
			
			// Add pinned apps first
			pinnedCount := 0
			for _, e := range matched {
				if !s.Pinned(e.ID) {
					break
				}
				pinnedCount++
				items = append(items, m.appItem(e, query))
			}
			
			// Add recent apps section after pinned
			if m.History != nil {
				recent := m.History.Recent(m.Config.HistorySize)
				if len(recent) > 0 {
					for _, rec := range recent {
						// Find the desktop entry for this app
						for _, e := range entries {
							if e.ID == rec.App {
								items = append(items, m.appItem(e, query))
								break
							}
						}
					}
					items = append(items, Item{
						Title:  "Recent Apps",
						Detail: fmt.Sprintf("%d apps", len(recent)),
						Kind:   KindGroup,
					})
				}
			}
			
			// Add remaining apps (non-pinned)
			for i := pinnedCount; i < len(matched); i++ {
				items = append(items, m.appItem(matched[i], query))
			}
		}

	case tab == TabWindows:
		items = m.windowRows(query)

	case tab == TabBrowse && open == "":
		byGroup := m.groupIndex()
		for _, name := range sortedKeys(byGroup) {
			if !matches(name, query) {
				continue
			}
			items = append(items, Item{
				Title:  name,
				Count:  byGroup[name],
				Folder: name, // non-empty, so Enter drills in
				Kind:   KindGroup,
			})
		}

	case tab == TabBrowse:
		// Inside a group: entries arrive sorted by name from desktop.Scan,
		// so filtering preserves that order.
		for _, e := range entries {
			if slices.Contains(m.groupsFor(e), open) && search.MatchEntry(e, query) {
				items = append(items, m.appItem(e, query))
			}
		}
	}

	return items
}

// Empty is what the list says when Rows returned nothing, so an empty list
// never looks like a broken one.
func (m Model) Empty(tab Tab, open, query string) string {
	q := strings.TrimSpace(query)
	switch {
	case tab == TabWindows && len(m.Windows) == 0:
		return "No open windows found. Switching windows needs i3 or sway."
	case tab == TabWindows:
		return fmt.Sprintf("No window matches %q", q)
	case tab == TabBrowse && open != "":
		return fmt.Sprintf("Nothing in %s matches %q", open, q)
	case tab == TabBrowse && q != "":
		return fmt.Sprintf("No group matches %q", q)
	case tab == TabSearch && IsCommand(query):
		return "Type a command to run"
	}
	return "Nothing here yet"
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
func (m Model) TagRows(id, query string) []Item {
	s := m.Store
	var app desktop.Entry
	for _, e := range m.Entries {
		if e.ID == id {
			app = e
			break
		}
	}
	notFromStore := m.Config.GroupsFor(app) // the groups a screen tag cannot undo

	items := []Item{}
	name := strings.TrimSpace(query)
	exact := false
	byGroup := m.groupIndex()
	for _, group := range sortedKeys(byGroup) {
		if !matches(group, query) {
			continue
		}
		exact = exact || strings.EqualFold(group, name)
		item := Item{Title: group, Subtitle: AppCount(byGroup[group]), Kind: KindGroup}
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
		items = append(items, Item{Title: "New group: " + name, Run: toggleTag(s, id, name), Kind: KindGroup})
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

// appItem renders one app as a row. Its Run launches the app and then
// remembers the launch, which is what ranks used apps higher next time.
//
// Like rofi, the row shows the app's generic name after its own, lighter:
// "qpwgraph  PipeWire Graph" says what an unfamiliar name is. And when query
// found the app by something the row doesn't show, a keyword or a category,
// the subtitle says so, so "patch" bringing up qpwgraph makes sense:
// "matches Patchbay · Media".
func (m Model) appItem(e desktop.Entry, query string) Item {
	detail := e.GenericName
	if strings.EqualFold(detail, e.Name) {
		detail = "" // "Firefox  Firefox" says nothing
	}
	subtitle := strings.Join(m.groupsFor(e), ", ")
	if !search.Match(e.Name, query) {
		if why := search.Describes(e, query); why != "" && why != detail {
			subtitle = "matches " + why + " · " + subtitle
		}
	}
	return Item{
		Title:    e.Name,
		Detail:   detail,
		Subtitle: subtitle,
		Run: func() error {
			if err := e.Launch(); err != nil {
				return err
			}
			now := time.Now()
			// Record launch in store for frecency scoring
			if err := m.Store.RecordLaunch(e.ID, now); err != nil {
				log.Printf("workflow-orchestrator: saving launch history: %v", err)
			}
			// Also record in launch history for recent apps
			if m.History != nil {
				if err := m.History.Append(e.ID, e.Exec); err != nil {
					log.Printf("workflow-orchestrator: saving launch history: %v", err)
				}
			}
			return nil
		},
		ID:     e.ID,
		Pinned: m.Store.Pinned(e.ID),
	}
}

// groupsFor is every group e belongs to: the config's answer (your groups,
// else its category), then any tags added on screen. Screen tags add to the
// list rather than replace it, so tagging Firefox "Favorites" leaves it in
// Internet too.
func (m Model) groupsFor(e desktop.Entry) []string {
	groups := m.Config.GroupsFor(e)
	for _, g := range m.Store.Tags(e.ID) {
		if !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	return groups
}

// usageBonus turns a frecency score into a search bonus. Capped, and small
// next to search.Score's numbers: a few launches this week are worth about
// one word-start match, so use settles near-ties and never buries the app
// you are spelling out.
func usageBonus(frecency float64) int {
	return min(int(frecency*10), 25)
}

// mostUsedFirst orders entries by frecency, most used first. The sort is
// stable, so apps never launched keep their alphabetical order after the
// rest. Like pinnedFirst, it builds a new slice.
func mostUsedFirst(entries []desktop.Entry, frecencies map[string]float64) []desktop.Entry {
	out := slices.Clone(entries)
	slices.SortStableFunc(out, func(a, b desktop.Entry) int {
		fa, fb := frecencies[a.ID], frecencies[b.ID]
		if fa > fb {
			return -1
		}
		if fa < fb {
			return 1
		}
		return 0
	})
	return out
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
func (m Model) groupIndex() map[string]int {
	byGroup := map[string]int{}
	for _, e := range m.Entries {
		for _, name := range m.groupsFor(e) {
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
// places where we filter plain strings, such as group names. One
// rule everywhere, so typing behaves the same whichever tab you are on.
func matches(s, query string) bool {
	return search.Match(s, query)
}
