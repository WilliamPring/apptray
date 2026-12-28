package launcher

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"apptray/internal/action"
	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/power"
	"apptray/internal/store"
	"apptray/internal/wm"
)

// entryWithLower creates a desktop.Entry with NameLower computed, as ParseFile would.
func entryWithLower(e desktop.Entry) desktop.Entry {
	e.NameLower = strings.ToLower(e.Name)
	return e
}

// fixture returns the same small world for every test: five apps, already in
// the name order that desktop.Scan would hand us, and a config that tags two
// of them. The resulting groups are:
//
//	Development (Code), Graphics (GIMP), Internet (Firefox, Slack),
//	Other (Mystery), Work (Code, Slack)
//
// Code and Slack are in Work and stay in their own categories too: a config
// group adds to the category, as a tag added in the window does.
func fixture() ([]desktop.Entry, config.Config) {
	entries := []desktop.Entry{
		entryWithLower(desktop.Entry{ID: "code", Name: "Code", Categories: []string{"TextEditor", "Development"}}),
		entryWithLower(desktop.Entry{ID: "firefox", Name: "Firefox", Categories: []string{"Network", "WebBrowser"}}),
		entryWithLower(desktop.Entry{ID: "gimp", Name: "GIMP", Categories: []string{"Graphics"}}),
		entryWithLower(desktop.Entry{ID: "mystery", Name: "Mystery"}),
		entryWithLower(desktop.Entry{ID: "slack", Name: "Slack", Categories: []string{"Network"}}),
	}
	cfg := config.Config{
		TabsAt: config.TabsBottom,
		Groups: map[string][]string{"Work": {"slack", "code"}},
	}
	return entries, cfg
}

func TestRows(t *testing.T) {
	entries, cfg := fixture()

	tests := []struct {
		name  string
		tab   Tab
		open  string
		query string
		want  int
	}{
		{"search, no query, every app", TabSearch, "", "", 5},
		// With a query, the last row runs it as a command: hence the +1.
		{"search filters by name", TabSearch, "", "fire", 1 + 1},
		{"search ignores case", TabSearch, "", "GIMP", 1 + 1},
		{"search with no match still offers to run it", TabSearch, "", "zzz", 0 + 1},

		{"browse lists the groups", TabBrowse, "", "", 5},
		{"browse filters the GROUP name, not the apps", TabBrowse, "", "work", 1},
		{"a group name that matches nothing", TabBrowse, "", "zzz", 0},

		{"drilled in, the apps of that group", TabBrowse, "Work", "", 2},
		{"drilled in, the query filters apps", TabBrowse, "Work", "sla", 1},
		{"drilled into a group that does not exist", TabBrowse, "Nope", "", 0},

		{"a > query is a command, not a search", TabSearch, "", ">fire", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := (Model{Entries: entries, Config: cfg, Store: store.Memory()}).Rows(tt.tab, tt.open, tt.query)

			// "No matches" must be an empty slice, never nil: the UI ranges
			// over this and asks for len() without a nil check.
			if got == nil {
				t.Fatal("Rows returned nil")
			}
			if len(got) != tt.want {
				t.Errorf("Rows(%v, %q, %q) returned %d rows, want %d",
					tt.tab, tt.open, tt.query, len(got), tt.want)
			}
		})
	}
}

func TestRowsCategoriesAreDrillable(t *testing.T) {
	entries, cfg := fixture()

	got := (Model{Entries: entries, Config: cfg, Store: store.Memory()}).Rows(TabBrowse, "", "")

	// Map iteration order is random, so this also pins down the sort.
	wantTitles := []string{"Development", "Graphics", "Internet", "Other", "Work"}
	titles := make([]string, len(got))
	for i, item := range got {
		titles[i] = item.Title
	}
	if !reflect.DeepEqual(titles, wantTitles) {
		t.Errorf("group titles = %v, want %v", titles, wantTitles)
	}

	for _, item := range got {
		// Folder is what tells the UI that Enter means "drill in".
		if item.Folder != item.Title {
			t.Errorf("%q: Folder = %q, want %q", item.Title, item.Folder, item.Title)
		}
		if item.Count <= 0 {
			t.Errorf("%q: Count = %d, want more than 0", item.Title, item.Count)
		}
	}

	counts := map[string]int{}
	for _, item := range got {
		counts[item.Title] = item.Count
	}
	if counts["Work"] != 2 {
		t.Errorf("Work holds %d apps, want 2 (Code and Slack)", counts["Work"])
	}
	// In Work, and still in their own categories: a config group adds.
	if counts["Development"] != 1 || counts["Internet"] != 2 {
		t.Errorf("Development holds %d, Internet %d; want 1 (Code) and 2 (Firefox, Slack)", counts["Development"], counts["Internet"])
	}
}

func TestRowsInsideAGroup(t *testing.T) {
	entries, cfg := fixture()

	got := (Model{Entries: entries, Config: cfg, Store: store.Memory()}).Rows(TabBrowse, "Work", "")

	wantTitles := []string{"Code", "Slack"} // the scan order, preserved
	titles := make([]string, len(got))
	for i, item := range got {
		titles[i] = item.Title
		// An app is a leaf: Enter must not try to drill into it.
		if item.Folder != "" {
			t.Errorf("%q: Folder = %q, want empty", item.Title, item.Folder)
		}
	}
	if !reflect.DeepEqual(titles, wantTitles) {
		t.Errorf("titles = %v, want %v", titles, wantTitles)
	}
}

func TestParseMode(t *testing.T) {
	tests := []struct {
		in        string
		wantTab   Tab
		wantQuery string
		wantOK    bool
	}{
		{"search", TabSearch, "", true},
		{"Windows", TabWindows, "", true},
		{"browse", TabBrowse, "", true},
		{"categories", TabBrowse, "", true}, // the old name keeps working
		{"run", TabSearch, ">", true},       // Search, ready for a command
		{"  Search  ", TabSearch, "", true},
		{"system", TabSystem, "", true}, // quick settings, then lock, reboot...
		{"power", TabSystem, "", true},  // the old name: the same tab, on Lock (see ModeFocus)
		{"nope", TabSearch, "", false},
		{"", TabSearch, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			tab, query, ok := ParseMode(tt.in)
			if ok != tt.wantOK {
				t.Fatalf("ParseMode(%q) ok = %v, want %v", tt.in, ok, tt.wantOK)
			}
			if ok && (tab != tt.wantTab || query != tt.wantQuery) {
				t.Errorf("ParseMode(%q) = %v, %q, want %v, %q", tt.in, tab, query, tt.wantTab, tt.wantQuery)
			}
		})
	}
}

func TestTabNamesCoverEveryTab(t *testing.T) {
	// TabNames is indexed by Tab, so a new tab added without a name would
	// panic at render time rather than here.
	if TabCount() != len(TabNames) {
		t.Fatalf("TabCount() = %d, len(TabNames) = %d", TabCount(), len(TabNames))
	}
	if TabNames[TabBrowse] != "Browse" {
		t.Errorf("TabNames[TabBrowse] = %q, want %q", TabNames[TabBrowse], "Browse")
	}
}

func TestEmpty(t *testing.T) {
	entries, cfg := fixture()
	m := Model{Entries: entries, Config: cfg, Store: store.Memory()}
	if got := m.Empty(TabWindows, "", ""); got != "No open windows found. Switching windows needs i3 or sway." {
		t.Errorf("no windows at all: %q", got)
	}
	m.Windows = []wm.Window{{ID: 1, Title: "x", Class: "x"}}
	if got := m.Empty(TabWindows, "", "zzz"); got != `No window matches "zzz"` {
		t.Errorf("no window matches: %q", got)
	}
	if got := m.Empty(TabBrowse, "Work", "zzz"); got != `Nothing in Work matches "zzz"` {
		t.Errorf("inside a group: %q", got)
	}
}

// titles is the row titles, for comparing a whole list at once.
func titles(items []Item) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.Title
	}
	return out
}

func TestPinnedAppsLeadTheUnfilteredList(t *testing.T) {
	entries, cfg := fixture()
	s := store.Memory()
	s.TogglePin("slack")
	s.TogglePin("firefox")

	got := (Model{Entries: entries, Config: cfg, Store: s}).Rows(TabSearch, "", "")

	// Pins first, each half still alphabetical.
	want := []string{"Firefox", "Slack", "Code", "GIMP", "Mystery"}
	if !reflect.DeepEqual(titles(got), want) {
		t.Errorf("titles = %v, want %v", titles(got), want)
	}
	if !got[0].Pinned || got[2].Pinned {
		t.Errorf("Pinned flags wrong: %+v", got)
	}

	// And the scan order underneath must be untouched: search.FuzzySearch hands
	// back the caller's own slice for an empty query.
	if entries[0].ID != "code" {
		t.Errorf("pinning reordered the caller's entries: %v", entries[0].ID)
	}

	// Once you type, the best match wins, pinned or not.
	if got := (Model{Entries: entries, Config: cfg, Store: s}).Rows(TabSearch, "", "gimp"); len(got) != 2 || got[0].Title != "GIMP" {
		t.Errorf("query results = %v, want [GIMP Run: gimp]", titles(got))
	}
}

func TestScreenTagsAddToGroups(t *testing.T) {
	entries, cfg := fixture()
	s := store.Memory()
	s.ToggleTag("firefox", "Favorites")

	// A new group appears in Categories, holding the tagged app...
	if got := (Model{Entries: entries, Config: cfg, Store: s}).Rows(TabBrowse, "Favorites", ""); !reflect.DeepEqual(titles(got), []string{"Firefox"}) {
		t.Errorf("Favorites holds %v, want [Firefox]", titles(got))
	}
	// ...which stays in its category too: screen tags add, they don't move.
	if got := (Model{Entries: entries, Config: cfg, Store: s}).Rows(TabBrowse, "Internet", ""); !reflect.DeepEqual(titles(got), []string{"Firefox", "Slack"}) {
		t.Errorf("Internet holds %v, want [Firefox Slack]", titles(got))
	}
}

func TestTagRows(t *testing.T) {
	entries, cfg := fixture()
	s := store.Memory()
	s.ToggleTag("firefox", "Graphics")

	byTitle := func(items []Item) map[string]Item {
		m := map[string]Item{}
		for _, item := range items {
			m[item.Title] = item
		}
		return m
	}

	rows := byTitle((Model{Entries: entries, Config: cfg, Store: s}).TagRows("firefox", ""))
	if rows["Internet"].Run != nil {
		t.Error("Internet: Firefox is in it by category, nothing to toggle")
	}
	if rows["Work"].Run == nil {
		t.Error("Work: should be offered as a tag")
	}
	if rows["Graphics"].Run == nil {
		t.Fatal("Graphics: a screen tag should be removable")
	}

	// Running a row toggles the tag.
	rows["Graphics"].Run()
	if s.HasTag("firefox", "Graphics") {
		t.Error("running a tagged row should remove the tag")
	}
	rows["Work"].Run()
	if !s.HasTag("firefox", "Work") {
		t.Error("running an untagged row should add the tag")
	}
}

func TestTagRowsNewGroup(t *testing.T) {
	entries, cfg := fixture()
	s := store.Memory()

	tests := []struct {
		query string
		want  []string
	}{
		{"", []string{"Development", "Graphics", "Internet", "Other", "Work"}}, // no offer for an empty name
		{"work", []string{"Work"}},                  // exact match, case aside
		{"wo", []string{"Work", "New group: wo"}},   // existing match comes first
		{"Music", []string{"New group: Music"}},     // nothing matches
		{"  Music  ", []string{"New group: Music"}}, // trimmed
	}
	for _, tt := range tests {
		got := titles((Model{Entries: entries, Config: cfg, Store: s}).TagRows("gimp", tt.query))
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("TagRows(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}

	rows := (Model{Entries: entries, Config: cfg, Store: s}).TagRows("gimp", "Music")
	rows[0].Run()
	if !s.HasTag("gimp", "Music") {
		t.Error("running the New group row should create the group with the app in it")
	}
}

func TestSearchEndsWithARunRow(t *testing.T) {
	entries, cfg := fixture()
	m := Model{Entries: entries, Config: cfg, Store: store.Memory()}

	got := m.Rows(TabSearch, "", "  htop -d 5 ")
	last := got[len(got)-1]
	if last.Title != "Run: htop -d 5" || last.Run == nil || last.Terminal == nil {
		t.Errorf("last row = %+v, want a runnable \"Run: htop -d 5\" (trimmed)", last)
	}
	if got := m.Rows(TabSearch, "", ""); len(got) != 5 {
		t.Errorf("an empty query should offer no run row: %v", titles(got))
	}
}

func TestRunRows(t *testing.T) {
	entries, cfg := fixture()
	s := store.Memory()
	s.RecordRun("htop")
	s.RecordRun("git status") // most recent
	m := Model{Entries: entries, Config: cfg, Store: s,
		Programs: func() []string { return []string{"git", "gitk", "htop", "nvim", "vim"} }}

	tests := []struct {
		query string
		want  []string
	}{
		// History first, most recent first; then programs. htop is listed
		// once: it is in the history, so not again as a program.
		{"", []string{"git status", "htop", "git", "gitk", "nvim", "vim"}},
		// Fuzzy, best match first: "vim" spells vim out, nvim only contains it.
		{"vim", []string{"vim", "nvim"}},
		// Nothing exact: offer to run it as typed.
		{"gi", []string{"git status", "git", "gitk", "Run: gi"}},
		{"./build.sh", []string{"Run: ./build.sh"}},
		// A whole command line: run it, then the history that contains it.
		{"git st", []string{"Run: git st", "git status"}},
		{"ls | wc -l", []string{"Run: ls | wc -l"}},
	}
	for _, tt := range tests {
		if got := titles(m.Rows(TabSearch, "", ">"+tt.query)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Search %q = %q, want %q", ">"+tt.query, got, tt.want)
		}
	}
	// A space after the > is fine: "> vim" is ">vim".
	if got := titles(m.Rows(TabSearch, "", "> vim")); !reflect.DeepEqual(got, []string{"vim", "nvim"}) {
		t.Errorf(`Search "> vim" = %q`, got)
	}

	for _, item := range m.Rows(TabSearch, "", ">") {
		if item.Run == nil || item.Terminal == nil || item.Kind != KindCommand {
			t.Errorf("%q: every command row needs Run, Terminal and KindCommand", item.Title)
		}
	}
}

func TestMostUsedAppsRankHigher(t *testing.T) {
	entries, cfg := fixture()
	s := store.Memory()
	now := time.Now()
	for range 3 {
		s.RecordLaunch("slack", now)
	}
	s.RecordLaunch("gimp", now)
	s.TogglePin("mystery")
	m := Model{Entries: entries, Config: cfg, Store: s}

	// Pinned first, then most used, then the rest alphabetically.
	want := []string{"Mystery", "Slack", "GIMP", "Code", "Firefox"}
	if got := titles(m.Rows(TabSearch, "", "")); !reflect.DeepEqual(got, want) {
		t.Errorf("titles = %v, want %v", got, want)
	}
	// The caller's slice is not reordered.
	if entries[0].ID != "code" {
		t.Errorf("ranking reordered the caller's entries")
	}
}

func TestAppRowsSayWhatAnAppIs(t *testing.T) {
	entries := []desktop.Entry{
		entryWithLower(desktop.Entry{ID: "firefox", Name: "Firefox", GenericName: "Firefox"}),
		entryWithLower(desktop.Entry{ID: "qpwgraph", Name: "qpwgraph", GenericName: "PipeWire Graph",
			Keywords: []string{"Patchbay"}, Categories: []string{"AudioVideo"}}),
	}
	m := Model{Entries: entries, Config: config.Default(), Store: store.Memory()}

	rows := m.Rows(TabSearch, "", "")
	if rows[1].Detail != "PipeWire Graph" {
		t.Errorf("qpwgraph Detail = %q, want its generic name", rows[1].Detail)
	}
	if rows[0].Detail != "" {
		t.Errorf("Firefox Detail = %q: a generic name equal to the name adds nothing", rows[0].Detail)
	}

	// Found by a keyword the row doesn't show: the subtitle says which.
	if got := m.Rows(TabSearch, "", "patch")[0].Subtitle; got != "matches Patchbay · Media" {
		t.Errorf("subtitle = %q, want %q", got, "matches Patchbay · Media")
	}
	// Found by the generic name, which the row already shows: no repeat.
	if got := m.Rows(TabSearch, "", "pipewire")[0].Subtitle; got != "Media" {
		t.Errorf("subtitle = %q, want just the group", got)
	}
	// Found by name: nothing to explain.
	if got := m.Rows(TabSearch, "", "qpw")[0].Subtitle; got != "Media" {
		t.Errorf("subtitle = %q, want just the group", got)
	}
}

func TestWindowRows(t *testing.T) {
	m := Model{Store: store.Memory(),
		Entries: []desktop.Entry{
			entryWithLower(desktop.Entry{ID: "firefox", Name: "Firefox", Exec: "firefox %u"}),
			entryWithLower(desktop.Entry{ID: "code-oss", Name: "Code", Exec: "/usr/bin/code %F"}),
		},
		Windows: []wm.Window{
			{ID: 1, Title: "~ - Alacritty", Class: "Alacritty", Workspace: "1"},
			{ID: 2, Title: "Release notes - Mozilla Firefox", Class: "firefox", Workspace: "web", Urgent: true},
			{ID: 4, Title: "Dota 2", Class: "steam_app_570", Workspace: "9"},
			{ID: 3, Title: "README.md - apptray - Code", Class: "Code", Workspace: "1", Focused: true},
		}}

	tests := []struct {
		query string
		want  []string
	}{
		{"", []string{"Alacritty", "Firefox", "Dota 2", "Code"}}, // wm.List's order: urgent jumps nothing
		{"readme", []string{"Code"}},                             // by title
		{"fire", []string{"Firefox"}},                            // by app
		{"zzz", nil},
	}
	for _, tt := range tests {
		got := m.Rows(TabWindows, "", tt.query)
		if gotTitles := titles(got); !(len(gotTitles) == 0 && tt.want == nil) && !reflect.DeepEqual(gotTitles, tt.want) {
			t.Errorf("Windows %q = %q, want %q", tt.query, gotTitles, tt.want)
		}
	}

	rows := m.Rows(TabWindows, "", "")
	details := []string{rows[0].Detail, rows[1].Detail, rows[2].Detail, rows[3].Detail}
	// The app's name is trimmed off the end of each title; a game's title
	// is its name, so the row says what it is instead.
	if want := []string{"~", "Release notes", "Steam game", "README.md - apptray"}; !reflect.DeepEqual(details, want) {
		t.Errorf("details = %q, want %q", details, want)
	}
	ff := rows[1]
	if ff.Subtitle != "web" || ff.Run == nil || ff.Close == nil || ff.Kind != KindWindow || !ff.Urgent {
		t.Errorf("Firefox row = %+v, want workspace web, Run, Close, KindWindow, Urgent", ff)
	}
	if !rows[2].Careful || rows[1].Careful {
		t.Error("only the game should ask twice before closing")
	}
	if !rows[3].Current || rows[0].Current {
		t.Error("only the focused window is Current")
	}
}

func TestTrimTitle(t *testing.T) {
	for _, tt := range []struct{ title, app, class, want string }{
		{"Release notes - Mozilla Firefox", "Firefox", "firefox", "Release notes"},
		{"README.md - apptray - Code", "Code", "Code", "README.md - apptray"},
		{"YouTube — Brave", "Brave", "Brave-browser", "YouTube"},
		{"nvim notes.md", "kitty", "kitty", "nvim notes.md"}, // nothing to trim
		{"Steam", "Steam", "steam", ""},                      // only the app's name
		{"a - b", "Code", "Code", "a - b"},                   // last part is not the app
	} {
		if got := trimTitle(tt.title, tt.app, tt.class); got != tt.want {
			t.Errorf("trimTitle(%q) = %q, want %q", tt.title, got, tt.want)
		}
	}
}

func TestSearchShowsAnOpenAppsWindows(t *testing.T) {
	entries, cfg := fixture()
	m := Model{Entries: entries, Config: cfg, Store: store.Memory(), Windows: []wm.Window{
		{ID: 2, Title: "Mozilla Firefox", Class: "firefox", Workspace: "web"},
		{ID: 3, Title: "Docs - Mozilla Firefox", Class: "firefox", Workspace: "2"},
		{ID: 4, Title: "Dota 2", Class: "steam_app_570", Workspace: "9"}, // no app of its own
	}}

	// No query: your apps, as ever. Windows are the Windows tab's business.
	want := []string{"Code", "Firefox", "GIMP", "Mystery", "Slack"}
	if got := titles(m.Rows(TabSearch, "", "")); !reflect.DeepEqual(got, want) {
		t.Errorf("no query = %q, want %q", got, want)
	}

	// "fire": both Firefox windows, most recent first, right above the app.
	got := m.Rows(TabSearch, "", "fire")
	want = []string{"Firefox", "Firefox", "Firefox", "Run: fire"} // two windows, then the app
	if !reflect.DeepEqual(titles(got), want) || got[0].Kind != KindWindow {
		t.Errorf("fire = %q, want %q", titles(got), want)
	}

	// A window shows up only beside its app: its title is not searched here.
	if got := titles(m.Rows(TabSearch, "", "dota")); !reflect.DeepEqual(got, []string{"Run: dota"}) {
		t.Errorf("dota = %q, want only the run row", got)
	}
}

// powerFixture is every power action, as on an i3 machine with systemd.
func powerFixture() []power.Action {
	return power.Actions(power.System{WM: "i3", SleepStates: "mem disk", Swap: true,
		Has: func(p string) bool { return p == "systemctl" || p == "i3lock" }}, nil)
}

func TestSystemTabWithOnlyPowerActions(t *testing.T) {
	entries, cfg := fixture()
	m := Model{Entries: entries, Config: cfg, Store: store.Memory(), Power: powerFixture()}

	// Least disruptive first: one Down from the top is never Shut down.
	want := []string{"Lock screen", "Suspend", "Hibernate", "Log out", "Reboot", "Shut down"}
	rows := m.Rows(TabSystem, "", "")
	if got := titles(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("Power = %q, want %q", got, want)
	}
	for _, r := range rows {
		if r.Run == nil || r.Kind != KindPower || r.ID != "" {
			t.Errorf("%s: want a Run, KindPower and no app ID (so it cannot be pinned)", r.Title)
		}
		if ends := r.Title == "Log out" || r.Title == "Reboot" || r.Title == "Shut down"; (r.Confirm != "") != ends {
			t.Errorf("%s: Confirm = %q; only what ends the session asks twice", r.Title, r.Confirm)
		}
	}
	if rows[4].Subtitle != "systemctl reboot" {
		t.Errorf("Reboot subtitle = %q, want the command it runs", rows[4].Subtitle)
	}

	// Filtered by name, or by another word for it.
	for query, want := range map[string][]string{
		"reb":     {"Reboot"},
		"restart": {"Reboot"},
		"sleep":   {"Suspend", "Hibernate"},
		"zzz":     nil,
	} {
		if got := titles(m.Rows(TabSystem, "", query)); !(len(got) == 0 && want == nil) && !reflect.DeepEqual(got, want) {
			t.Errorf("Power %q = %q, want %q", query, got, want)
		}
	}
	if got := m.Empty(TabSystem, "", "zzz"); got != `No power action matches "zzz"` {
		t.Errorf("Empty = %q", got)
	}
	if got := (Model{Store: store.Memory()}).Empty(TabSystem, "", ""); !strings.Contains(got, "[power]") {
		t.Errorf("Empty with no actions = %q, want a pointer to [power]", got)
	}
}

func TestSearchFindsPowerActionsByName(t *testing.T) {
	entries, cfg := fixture()
	m := Model{Entries: entries, Config: cfg, Store: store.Memory(), Power: powerFixture()}

	// After any app that matches, before the run row.
	if got := titles(m.Rows(TabSearch, "", "reboot")); !reflect.DeepEqual(got, []string{"Reboot", "Run: reboot"}) {
		t.Errorf("reboot = %q", got)
	}
	if got := titles(m.Rows(TabSearch, "", "power")); len(got) != 7 {
		t.Errorf("power = %q, want every action and the run row", got)
	}
	// Not by a letter or two scattered through a name: "re" is not Hibernate.
	for _, q := range []string{"r", "re", "fire", ""} {
		for _, r := range m.Rows(TabSearch, "", q) {
			if r.Kind == KindPower && !(q == "re" && r.Title == "Reboot") {
				t.Errorf("%q brought up %s", q, r.Title)
			}
		}
	}
}

// actionsFixture is a quick-settings section: a toggle, a choice and a
// plain command, with the toggle known to be on.
func actionsFixture() ([]action.Action, map[string]action.State) {
	return []action.Action{
		{Name: "Night light", Command: "nightlight toggle", Status: "nightlight status", Words: []string{"warm", "gammastep"}},
		{Name: "Monitors: desk", Command: "autorandr --load desk", Active: "true"},
		{Name: "Screenshot", Command: "flameshot gui"},
	}, map[string]action.State{
		"Night light": action.On,
		// Monitors: desk not asked yet
	}
}

func TestSystemTab(t *testing.T) {
	entries, cfg := fixture()
	acts, states := actionsFixture()
	m := Model{Entries: entries, Config: cfg, Store: store.Memory(), Power: powerFixture(), Actions: acts, States: states}

	rows := m.Rows(TabSystem, "", "")
	want := []string{"Quick settings", "Night light", "Monitors: desk", "Screenshot",
		"Session", "Lock screen", "Suspend", "Hibernate", "Log out", "Reboot", "Shut down"}
	if got := titles(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("System = %q, want %q", got, want)
	}
	for _, i := range []int{0, 4} {
		if r := rows[i]; r.Kind != KindHeader || r.Run != nil || r.Folder != "" {
			t.Errorf("%s: want a header, with nothing to run", r.Title)
		}
	}

	night, desk, shot := rows[1], rows[2], rows[3]
	if night.Kind != KindAction || night.Run == nil || night.Check == nil || night.ID != "" {
		t.Errorf("Night light: want a runnable setting that cannot be pinned, got %+v", night)
	}
	if night.State != "On" || !night.StateOn {
		t.Errorf("Night light state = %q (on %v), want On", night.State, night.StateOn)
	}
	if night.Command != "nightlight toggle" || night.Subtitle != "" {
		t.Errorf("Night light: the command goes to the hint line (Command), not the row (Subtitle): %+v", night)
	}
	if desk.Check == nil || desk.State != "" {
		t.Errorf("Monitors: desk is a setting not asked yet: want a Check and no state, got %q", desk.State)
	}
	if shot.Check != nil || shot.State != "" || shot.Run == nil {
		t.Errorf("Screenshot is a plain command: want a Run, no Check, no state")
	}

	// A filter that leaves one section drops both headers.
	if got := titles(m.Rows(TabSystem, "", "warm")); !reflect.DeepEqual(got, []string{"Night light"}) {
		t.Errorf("warm = %q, want Night light alone, with no header", got)
	}
	if got := titles(m.Rows(TabSystem, "", "reb")); !reflect.DeepEqual(got, []string{"Reboot"}) {
		t.Errorf("reb = %q, want Reboot alone, with no header", got)
	}
	if got := m.Empty(TabSystem, "", "zzz"); got != `No setting or power action matches "zzz"` {
		t.Errorf("Empty = %q", got)
	}
	if got := (Model{Store: store.Memory(), Actions: acts}).Rows(TabSystem, "", ""); len(got) != 3 || got[0].Kind == KindHeader {
		t.Errorf("actions and no power actions = %q, want the three actions, no header", titles(got))
	}
}

func TestActionStates(t *testing.T) {
	toggle := action.Action{Name: "Night light", Command: "x", Status: "x"}
	choice := action.Action{Name: "Monitors: desk", Command: "x", Active: "x"}
	for _, tt := range []struct {
		a      action.Action
		s      action.State
		want   string
		wantOn bool
	}{
		{toggle, action.On, "On", true},
		{toggle, action.Off, "Off", false},
		{toggle, action.Unknown, "", false},
		{choice, action.On, "Active", true},
		{choice, action.Off, "", false},
	} {
		m := Model{Store: store.Memory(), Actions: []action.Action{tt.a}, States: map[string]action.State{tt.a.Name: tt.s}}
		r := m.Rows(TabSystem, "", "")[0]
		if r.State != tt.want || r.StateOn != tt.wantOn {
			t.Errorf("%s in state %v: row shows %q (on %v), want %q (on %v)", tt.a.Name, tt.s, r.State, r.StateOn, tt.want, tt.wantOn)
		}
	}
}

func TestSettingRunReportsFailure(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := Model{Store: store.Memory(), Actions: []action.Action{
		{Name: "Night light", Command: "echo gammastep is not installed >&2; exit 1", Status: "false"},
	}}
	err := m.Rows(TabSystem, "", "")[0].Run()
	if err == nil || err.Error() != "Night light failed: gammastep is not installed" {
		t.Errorf("Run = %v, want the name and the command's own reason", err)
	}
}

func TestSearchFindsActionsByName(t *testing.T) {
	entries, cfg := fixture()
	acts, states := actionsFixture()
	m := Model{Entries: entries, Config: cfg, Store: store.Memory(), Power: powerFixture(), Actions: acts, States: states}

	// After any app that matches, before the power actions and the run row.
	if got := titles(m.Rows(TabSearch, "", "night")); !reflect.DeepEqual(got, []string{"Night light", "Run: night"}) {
		t.Errorf("night = %q", got)
	}
	if got := titles(m.Rows(TabSearch, "", "gammastep")); !reflect.DeepEqual(got, []string{"Night light", "Run: gammastep"}) {
		t.Errorf("gammastep = %q, want Night light, by its words", got)
	}
	if got := titles(m.Rows(TabSearch, "", "desk")); !reflect.DeepEqual(got, []string{"Monitors: desk", "Run: desk"}) {
		t.Errorf("desk = %q, want Monitors: desk, by a word in its name", got)
	}
	// The same strict rule as the power actions: a word must start with it.
	for _, r := range m.Rows(TabSearch, "", "ig") {
		if r.Kind == KindAction {
			t.Errorf("ig brought up %s", r.Title)
		}
	}
	// And no header in Search, ever.
	for _, r := range m.Rows(TabSearch, "", "s") {
		if r.Kind == KindHeader {
			t.Errorf("a header in Search: %s", r.Title)
		}
	}
}

func TestModeFocus(t *testing.T) {
	if k, ok := ModeFocus("Power"); !ok || k != KindPower {
		t.Errorf("ModeFocus(power) = %v, %v; want the first power action", k, ok)
	}
	for _, mode := range []string{"system", "search", "windows", ""} {
		if _, ok := ModeFocus(mode); ok {
			t.Errorf("ModeFocus(%q) moved off the first row", mode)
		}
	}
}

func TestSearchRanksWithFuzzyMatching(t *testing.T) {
	// The default search mode: best placement of the letters, use as a
	// tie-break, and nonsense finds nothing (it once found Firefox from
	// "xyzf", because the last letter started a word).
	entries, _ := fixture()
	s := store.Memory()
	s.RecordLaunch("code", time.Now())
	m := Model{Entries: entries, Config: config.Default(), Store: s}
	if got := titles(m.Rows(TabSearch, "", "xyzf")); !reflect.DeepEqual(got, []string{"Run: xyzf"}) {
		t.Errorf("xyzf = %q, want only the run row", got)
	}
	if got := titles(m.Rows(TabSearch, "", "fire")); got[0] != "Firefox" {
		t.Errorf("fire = %q, want Firefox first", got)
	}
}

func TestPreparedModelGivesTheSameRows(t *testing.T) {
	entries, cfg := fixture()
	m := Model{Entries: entries, Config: cfg, Store: store.Memory(), Windows: []wm.Window{
		{ID: 2, Title: "Mozilla Firefox", Class: "firefox", Workspace: "web"},
		{ID: 3, Title: "Slack", Class: "Slack", Workspace: "2"},
		{ID: 4, Title: "Dota 2", Class: "steam_app_570", Workspace: "9"},
	}}
	p := m.Prepared()
	for _, q := range []string{"", "fire", "s", "dota"} {
		for _, tab := range []Tab{TabSearch, TabWindows} {
			a, b := m.Rows(tab, "", q), p.Rows(tab, "", q)
			if !reflect.DeepEqual(titles(a), titles(b)) {
				t.Errorf("tab %d %q: plain %q, prepared %q", tab, q, titles(a), titles(b))
			}
			// Twice, so the second answer comes from what the first remembered.
			if c := p.Rows(tab, "", q); !reflect.DeepEqual(titles(b), titles(c)) {
				t.Errorf("tab %d %q: first %q, then %q", tab, q, titles(b), titles(c))
			}
		}
	}
}

func TestSteamWindowIsSteamsNotAGames(t *testing.T) {
	// A Steam game's shortcut runs "steam steam://rungameid/N", so its
	// program is "steam", which is also the Steam client's window class. A
	// game whose name sorts before Steam used to claim the client's window.
	cs2 := entryWithLower(desktop.Entry{ID: "Counter-Strike 2", Name: "Counter-Strike 2", Exec: "steam steam://rungameid/730"})
	steam := entryWithLower(desktop.Entry{ID: "steam", Name: "Steam", Exec: "/usr/bin/steam %U"})
	m := Model{Store: store.Memory(), Entries: []desktop.Entry{cs2, steam},
		Windows: []wm.Window{{ID: 1, Title: "Steam", Class: "steam", Workspace: "2"}}}
	for _, mm := range []Model{m, m.Prepared()} {
		if got := mm.Rows(TabWindows, "", "")[0].Title; got != "Steam" {
			t.Errorf("the Steam client's window is labelled %q, want Steam", got)
		}
		if got := titles(mm.Rows(TabSearch, "", "counter")); !reflect.DeepEqual(got, []string{"Counter-Strike 2", "Run: counter"}) {
			t.Errorf("counter = %q, want the game alone: the Steam window is not the game's", got)
		}
	}
}

func TestSharedProgramNamesNoApp(t *testing.T) {
	// Two apps run python3: a window of class python3 could be either, so
	// it is neither, and shows its class.
	a := entryWithLower(desktop.Entry{ID: "a", Name: "Alpha", Exec: "python3 /opt/a.py"})
	b := entryWithLower(desktop.Entry{ID: "b", Name: "Beta", Exec: "python3 /opt/b.py"})
	win := []wm.Window{{ID: 1, Title: "Beta tool", Class: "python3", Workspace: "1"}}
	m := Model{Store: store.Memory(), Entries: []desktop.Entry{a, b}, Windows: win}
	if got := m.Rows(TabWindows, "", "")[0].Title; got != "python3" {
		t.Errorf("window labelled %q, want its class python3", got)
	}
	// With only one app running it, the program does name it.
	m.Entries = []desktop.Entry{a}
	if got := m.Rows(TabWindows, "", "")[0].Title; got != "Alpha" {
		t.Errorf("window labelled %q, want Alpha", got)
	}
}
