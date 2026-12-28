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

	"apptray/internal/action"
	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/power"
	"apptray/internal/search"
	"apptray/internal/spawn"
	"apptray/internal/store"
	"apptray/internal/wm"
)

// Kind says what a row is, for what the UI draws differently: the mark in
// front of the title, mostly. Behaviour hardly depends on it; that is what
// Folder, Run, Terminal and Check are for. The exception is KindHeader,
// which is not a thing to act on at all.
type Kind int

const (
	KindApp     Kind = iota // an installed app
	KindWindow              // an open window: Enter switches to it
	KindCommand             // a command line: Enter runs it
	KindGroup               // a group in Browse, or one to tag into
	KindPower               // lock, suspend, reboot...: Enter runs it
	KindAction              // one of your [actions]: Enter runs it
	KindHeader              // a section's name on the System tab: the selection steps over it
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
	// Confirm, when set, is what the first Enter says instead of running:
	// "Enter again to reboot". Only the second Enter runs. For the power
	// actions that end your session.
	Confirm string

	// Apps only. ID is what pinning and tagging act on, so a row without one
	// (a category, a power action) simply cannot be pinned or tagged.
	ID     string
	Pinned bool

	// Windows only.
	Window    int64        // the window's id, so the UI can drop a row it closed
	Workspace string       // where it is: "3", "web", "scratchpad"
	Current   bool         // the window you were in when apptray opened
	Urgent    bool         // it wants your attention
	Close     func() error // closes the window
	Bring     func() error // Ctrl+Enter: moves the window onto your workspace
	Careful   bool         // closing loses work (a game): ask twice

	// [actions] only. Command is what Enter runs, for the hint line: the
	// row has its state on the right, where a power action shows its command.
	Command string
	// Settings only: the [actions] that can say whether they are on.
	State   string              // "On", "Off", "Active"; "" while not known
	StateOn bool                // State is on, or active: drawn in the accent colour
	Check   func() action.State // asks the state again; non-nil makes the row a setting
}

// Tab is one of the entries in the tab strip.
type Tab int

// The order is the order of the strip. Search is where everything is
// (windows, apps, settings, commands); the other tabs are narrower views
// of it. Windows comes straight after Search: switching windows is what
// you do most, one Tab away.
const (
	TabSearch Tab = iota
	TabWindows
	TabBrowse
	// TabSystem is your quick settings ([actions]), then lock, suspend,
	// log out, reboot, shut down: last, out of the way. It was the Power
	// tab, before it held more than power actions.
	TabSystem
)

// TabNames is indexed by Tab.
var TabNames = []string{"Search", "Windows", "Browse", "System"}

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
//	system            -> System
//	power             -> System, on Lock screen (see ModeFocus)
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
	case "system", "power":
		return TabSystem, "", true
	}
	return TabSearch, "", false
}

// ModeFocus says which kind of row a -mode starts on, when it is not the
// first row. -mode power, the power-menu key, opens System on the first
// power action (Lock screen) rather than on your quick settings: the key
// did that before System had anything else on it, and one Enter still
// locks the screen. ok is false for a mode that starts on the first row.
func ModeFocus(s string) (k Kind, ok bool) {
	if strings.EqualFold(strings.TrimSpace(s), "power") {
		return KindPower, true
	}
	return 0, false
}

// CheckTimeout is how long a setting's .status or .active command has to
// answer before its row shows no state.
const CheckTimeout = time.Second

// runWait is how long Enter waits on a setting's or a power action's
// command, in the background. Long enough to catch one that fails at once, which is how they fail ("command not
// found", "not running"), and so keep the window open to say so; short
// enough that a command that keeps running (it started something) is not
// felt. See spawn.Run.
const runWait = 2 * time.Second

// Model is everything the rows are made from. Its zero value is not usable:
// Store must be set (store.Memory() will do).
type Model struct {
	Entries []desktop.Entry // installed apps, sorted by name
	Config  config.Config
	Store   *store.Store // pins, tags and run history made on screen
	// Programs returns the executables on $PATH, sorted, for ">" commands.
	// A function, so that listing them (thousands of files) can happen in
	// the background and only ">" ever waits for it. nil means none.
	Programs func() []string
	Windows  []wm.Window    // open windows, most recent first; empty outside i3/sway
	Power    []power.Action // lock, reboot...: the System tab, and found in Search
	// Actions are your [actions]: Quick settings on the System tab, and
	// found in Search by name, like the power actions.
	Actions []action.Action
	// States is what the settings among Actions said when asked, by name.
	// A setting not in it is not known yet, and its row shows no state.
	States map[string]action.State
	// Warnings are problems met while starting up and worked around, such
	// as a damaged state file: the window shows them, since stderr goes
	// nowhere anyone looks when i3 starts apptray.
	Warnings []string

	// classes remembers which app owns each window class; see Prepared.
	classes *classIndex
}

// classIndex maps a window class to the index in Entries of the app that
// owns it, or -1 for none. Filled in as classes are asked about.
type classIndex struct {
	app  map[string]int
	runs map[string]int // how many apps run each program; see appFor
}

// Prepared returns m ready for many Rows calls: which app a window belongs
// to is worked out once per window class, not at every keystroke for every
// window and every app. The UI uses it; a plain Model works the same, only
// slower. Prepare again after changing Entries.
func (m Model) Prepared() Model {
	m.classes = &classIndex{app: map[string]int{}, runs: countPrograms(m.Entries)}
	return m
}

// Rows is the whole model. open is the group currently drilled into in
// Browse ("" when we are not inside one). The store's tags count as groups
// alongside the config's.
//
//	TabSearch, query ">..."   -> a command to run (see runRows)
//	TabSearch                 -> apps that match, the ones you use most
//	                             ranked higher, each right after its open
//	                             windows, then the [actions] and power
//	                             actions it names ("night", "reboot"),
//	                             then a last row running query as a
//	                             command; with no query: every app,
//	                             pinned, then most used, then the rest
//	TabWindows                -> open windows, by title or app (see windowRows)
//	TabBrowse, open == ""     -> one row per group, filtered by GROUP NAME
//	TabBrowse, open == "Work" -> the apps in "Work", filtered by app name
//	TabSystem                 -> Quick settings, then Session (see systemRows)
//
// Rows never returns nil: "no matches" is an empty slice.
func (m Model) Rows(tab Tab, open, query string) []Item {
	items := []Item{}
	entries, s := m.Entries, m.Store

	switch {
	case tab == TabSearch && IsCommand(query):
		items = m.runRows(strings.TrimPrefix(query, CommandPrefix))

	case tab == TabSearch && strings.TrimSpace(query) != "":
		now := time.Now()
		// Use only settles near-ties: see usageBonus.
		boost := func(e desktop.Entry) int { return usageBonus(s.Frecency(e.ID, now)) }
		var matched []desktop.Entry
		if strings.TrimSpace(m.Config.SearchMode) == "prefix" {
			matched = search.PrefixSearch(query, entries, boost)
		} else {
			matched = search.FuzzySearch(query, entries, boost)
		}

		// Typing an app that is already open most likely means "take me
		// there", so its windows go right above it: Enter switches, and
		// Down, Enter opens another.
		windowsOf := m.windowsByApp()
		items = make([]Item, 0, len(matched)+len(m.Windows)+2)
		for i := range matched {
			e := &matched[i]
			for _, w := range windowsOf[e.ID] {
				items = append(items, m.windowItem(w))
			}
			items = append(items, m.appItem(e, query))
		}
		// Your actions and the power actions, when you name one: "night",
		// "reboot", "lock", "power". After the apps, so they never take
		// Enter from one.
		for _, a := range m.Actions {
			if names(query, append([]string{a.Name}, a.Words...)...) {
				items = append(items, m.actionItem(a))
			}
		}
		for _, a := range m.Power {
			if names(query, append([]string{a.Title}, a.Words...)...) {
				items = append(items, powerItem(a))
			}
		}
		// Whatever you typed can also be run as a command. Last, so it never
		// takes Enter from an app that matched; alone when nothing did, so
		// typing a command and pressing Enter just works, as in dmenu.
		items = append(items, m.commandItem(strings.TrimSpace(query)))

	case tab == TabSearch:
		// No query: pins first, then the apps you use most and most
		// recently (frecency), then the rest alphabetically.
		items = make([]Item, 0, len(entries))
		for _, i := range m.appOrder(time.Now()) {
			items = append(items, m.appItem(&entries[i], query))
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

	case tab == TabSystem:
		items = m.systemRows(query)

	case tab == TabBrowse:
		// Inside a group: entries arrive sorted by name from desktop.Scan,
		// so filtering preserves that order.
		for i := range entries {
			e := &entries[i]
			if slices.Contains(m.groupsFor(*e), open) && search.MatchEntry(*e, query) {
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
	case tab == TabSystem && len(m.Power) == 0 && len(m.Actions) == 0:
		return "Nothing here: see [actions] and [power] in apptray.conf"
	case tab == TabSystem && len(m.Actions) == 0:
		return fmt.Sprintf("No power action matches %q", q)
	case tab == TabSystem:
		return fmt.Sprintf("No setting or power action matches %q", q)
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
//
// e points into a slice the caller keeps: the row's Run holds on to it,
// and an Entry is too big to copy into every row.
func (m Model) appItem(e *desktop.Entry, query string) Item {
	detail := e.GenericName
	if strings.EqualFold(detail, e.Name) {
		detail = "" // "Firefox  Firefox" says nothing
	}
	subtitle := strings.Join(m.groupsFor(*e), ", ")
	if !search.Match(e.Name, query) {
		if why := search.Describes(*e, query); why != "" && why != detail {
			subtitle = "matches " + why + " · " + subtitle
		}
	}
	st := m.Store // not m: a closure holding m would copy the whole Model, per row
	return Item{
		Title:    e.Name,
		Detail:   detail,
		Subtitle: subtitle,
		Run: func() error {
			if err := e.Launch(); err != nil {
				return err
			}
			// Remembered, for frecency: what ranks used apps higher.
			if err := st.RecordLaunch(e.ID, time.Now()); err != nil {
				log.Printf("apptray: saving launch history: %v", err)
			}
			return nil
		},
		ID:     e.ID,
		Pinned: st.Pinned(e.ID),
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

// appOrder is the order of the app list with nothing typed, as indexes
// into m.Entries: pinned apps first, then by frecency, most used first. The
// sort is stable, so apps of equal standing (never launched, say) keep the
// alphabetical order desktop.Scan gave them. It sorts indexes, not the
// entries themselves, which are big and are the caller's.
func (m Model) appOrder(now time.Time) []int {
	type rank struct {
		pinned   bool
		frecency float64
	}
	ranks := make([]rank, len(m.Entries))
	order := make([]int, len(m.Entries))
	for i, e := range m.Entries {
		ranks[i] = rank{m.Store.Pinned(e.ID), m.Store.Frecency(e.ID, now)}
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		ra, rb := ranks[a], ranks[b]
		switch {
		case ra.pinned != rb.pinned:
			if ra.pinned {
				return -1
			}
			return 1
		case ra.frecency > rb.frecency:
			return -1
		case ra.frecency < rb.frecency:
			return 1
		}
		return 0
	})
	return order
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

// matchesAny reports whether query matches any of names, by matches' rule.
func matchesAny(query string, names ...string) bool {
	for _, n := range names {
		if matches(n, query) {
			return true
		}
	}
	return false
}

// powerItem renders a power action as a row: its name, and on the right
// the command it runs, so you can see what Enter will do.
func powerItem(a power.Action) Item {
	command, title := a.Command, a.Title
	item := Item{
		Title:    a.Title,
		Subtitle: command,
		// Waited on briefly, as a setting is: a refusal ("Sleep verb
		// hibernate is not configured", polkit saying no) comes at once, and
		// the window can show it rather than close as if it worked. The UI
		// hides itself first, so a lock screen never has apptray on it.
		Run: func() error {
			if err := spawn.Run("power", spawn.Shell(command), runWait); err != nil {
				return fmt.Errorf("%s failed: %w", title, err)
			}
			return nil
		},
		Kind: KindPower,
	}
	if a.Confirm {
		item.Confirm = "Enter again to " + strings.ToLower(a.Title) + ": unsaved work in open apps is lost"
	}
	return item
}

// systemRows is the System tab: Quick settings, your [actions], then
// Session, the power actions, each filtered by name and words. The two
// headers show only when both have rows: with no [actions] the tab is the
// power actions alone, as the Power tab was, and a header over a single
// section would only push it down.
//
// Settings come first because they are what you come here for most often
// (night light, do not disturb); the session ends things, so it sits at
// the bottom, out of the way.
func (m Model) systemRows(query string) []Item {
	var quick, session []Item
	for _, a := range m.Actions {
		if matchesAny(query, append([]string{a.Name}, a.Words...)...) {
			quick = append(quick, m.actionItem(a))
		}
	}
	for _, a := range m.Power {
		if matchesAny(query, append([]string{a.Title}, a.Words...)...) {
			session = append(session, powerItem(a))
		}
	}
	if len(quick) == 0 || len(session) == 0 {
		return append(append([]Item{}, quick...), session...)
	}
	items := make([]Item, 0, len(quick)+len(session)+2)
	items = append(items, Item{Title: "Quick settings", Kind: KindHeader})
	items = append(items, quick...)
	items = append(items, Item{Title: "Session", Kind: KindHeader})
	return append(items, session...)
}

// actionItem renders one of your [actions] as a row.
//
// A setting (it has a .status or .active) shows its state on the right,
// once known, and its command is waited on, briefly: if it fails at once,
// Run says why and the window stays open to show it. Anything else is
// started and left to run, as an app is, since a screenshot tool or a
// backup is not done in two seconds, and must not be waited on with the
// window up (a screenshot would show it).
func (m Model) actionItem(a action.Action) Item {
	name, command := a.Name, a.Command
	item := Item{Title: name, Command: command, Kind: KindAction}
	if !a.Setting() {
		item.Run = func() error {
			if err := spawn.Start("action", spawn.Shell(command)); err != nil {
				return fmt.Errorf("could not start %s: %w", name, err)
			}
			return nil
		}
		return item
	}
	item.Run = func() error {
		if err := spawn.Run("action", spawn.Shell(command), runWait); err != nil {
			return fmt.Errorf("%s failed: %w", name, err)
		}
		return nil
	}
	item.Check = func() action.State { return action.Check(a, CheckTimeout) }
	state := m.States[name] // a nil map reads as Unknown
	item.State, item.StateOn = a.Badge(state), state == action.On
	return item
}

// names reports whether a query in Search names a thing called by any of
// phrases: it starts one of their words ("reb" for Reboot, "sleep" for
// Suspend, "power" for them all, "night" for Night light). Stricter than
// the fuzzy matching apps get, or "re" would bring up Hibernate
// (h-i-b-e-R-n-a-t-E) under every search.
func names(query string, phrases ...string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if len([]rune(q)) < 2 {
		return false
	}
	for _, phrase := range phrases {
		phrase = strings.ToLower(phrase)
		if strings.HasPrefix(phrase, q) {
			return true
		}
		for _, word := range strings.Fields(phrase) {
			if strings.HasPrefix(word, q) {
				return true
			}
		}
	}
	return false
}

// matches applies the same fuzzy rule search.Filter uses on app names to the
// places where we filter plain strings, such as group names. One
// rule everywhere, so typing behaves the same whichever tab you are on.
func matches(s, query string) bool {
	return search.Match(s, query)
}
