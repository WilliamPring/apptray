package launcher

import (
	"reflect"
	"testing"
	"time"

	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/store"
)

// fixture returns the same small world for every test: five apps, already in
// the name order that desktop.Scan would hand us, and a config that tags two
// of them. The resulting groups are:
//
//	Graphics (GIMP), Internet (Firefox), Other (Mystery), Work (Code, Slack)
//
// Note that Code and Slack are tagged, so they leave Development and Internet
// entirely — a tag replaces the category, it does not add to it.
func fixture() ([]desktop.Entry, config.Config) {
	entries := []desktop.Entry{
		{ID: "code", Name: "Code", Categories: []string{"TextEditor", "Development"}},
		{ID: "firefox", Name: "Firefox", Categories: []string{"Network", "WebBrowser"}},
		{ID: "gimp", Name: "GIMP", Categories: []string{"Graphics"}},
		{ID: "mystery", Name: "Mystery"},
		{ID: "slack", Name: "Slack", Categories: []string{"Network"}},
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

		{"categories lists the groups", TabCategories, "", "", 4},
		{"categories filters the GROUP name, not the apps", TabCategories, "", "work", 1},
		{"a group name that matches nothing", TabCategories, "", "zzz", 0},

		{"drilled in, the apps of that group", TabCategories, "Work", "", 2},
		{"drilled in, the query filters apps", TabCategories, "Work", "sla", 1},
		{"drilled into a group that does not exist", TabCategories, "Nope", "", 0},

		{"power lists every action", TabPower, "", "", 3},
		{"power filters by title", TabPower, "", "boot", 1},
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

	got := (Model{Entries: entries, Config: cfg, Store: store.Memory()}).Rows(TabCategories, "", "")

	// Map iteration order is random, so this also pins down the sort.
	wantTitles := []string{"Graphics", "Internet", "Other", "Work"}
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

	if work := got[3]; work.Count != 2 {
		t.Errorf("Work holds %d apps, want 2 (Code and Slack)", work.Count)
	}
}

func TestRowsInsideAGroup(t *testing.T) {
	entries, cfg := fixture()

	got := (Model{Entries: entries, Config: cfg, Store: store.Memory()}).Rows(TabCategories, "Work", "")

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

func TestCounts(t *testing.T) {
	entries, cfg := fixture()

	got := (Model{Entries: entries, Config: cfg, Store: store.Memory()}).Counts()

	if len(got) != TabCount() {
		t.Fatalf("Counts returned %d numbers, want one per tab (%d)", len(got), TabCount())
	}

	want := []int{5, 0, 4, 3} // apps, programs (none in the fixture), groups, power actions
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Counts = %v, want %v", got, want)
	}
}

func TestParseTab(t *testing.T) {
	tests := []struct {
		in     string
		want   Tab
		wantOK bool
	}{
		{"search", TabSearch, true},
		{"categories", TabCategories, true},
		{"run", TabRun, true},
		{"POWER", TabPower, true},
		{"  Search  ", TabSearch, true},
		{"nope", TabSearch, false},
		{"", TabSearch, false},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, ok := ParseTab(tt.in)
			if ok != tt.wantOK {
				t.Fatalf("ParseTab(%q) ok = %v, want %v", tt.in, ok, tt.wantOK)
			}
			if ok && got != tt.want {
				t.Errorf("ParseTab(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestPower(t *testing.T) {
	got := Power()

	// Hand-written order, least destructive first: a mis-aimed Enter should
	// lock the screen, not power the machine off.
	wantTitles := []string{"Lock", "Reboot", "Poweroff"}
	titles := make([]string, len(got))
	for i, item := range got {
		titles[i] = item.Title
	}
	if !reflect.DeepEqual(titles, wantTitles) {
		t.Errorf("power titles = %v, want %v", titles, wantTitles)
	}

	for _, item := range got {
		if item.Subtitle == "" {
			t.Errorf("%q: Subtitle is empty, the row should show its command", item.Title)
		}
		if item.Run == nil {
			t.Fatalf("%q: Run is nil, Enter would do nothing", item.Title)
		}
		// Still a stub in step 8: it logs rather than rebooting the test host.
		if err := item.Run(); err != nil {
			t.Errorf("%q: Run returned %v", item.Title, err)
		}
	}
}

func TestTabNamesCoverEveryTab(t *testing.T) {
	// TabNames is indexed by Tab, so a new tab added without a name would
	// panic at render time rather than here.
	if TabCount() != len(TabNames) {
		t.Fatalf("TabCount() = %d, len(TabNames) = %d", TabCount(), len(TabNames))
	}
	if TabNames[TabPower] != "Power" {
		t.Errorf("TabNames[TabPower] = %q, want %q", TabNames[TabPower], "Power")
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

	// And the scan order underneath must be untouched: search.Filter hands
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
	if got := (Model{Entries: entries, Config: cfg, Store: s}).Rows(TabCategories, "Favorites", ""); !reflect.DeepEqual(titles(got), []string{"Firefox"}) {
		t.Errorf("Favorites holds %v, want [Firefox]", titles(got))
	}
	// ...which stays in its category too: screen tags add, they don't move.
	if got := (Model{Entries: entries, Config: cfg, Store: s}).Rows(TabCategories, "Internet", ""); !reflect.DeepEqual(titles(got), []string{"Firefox"}) {
		t.Errorf("Internet holds %v, want [Firefox]", titles(got))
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
		{"", []string{"Graphics", "Internet", "Other", "Work"}}, // no offer for an empty name
		{"work", []string{"Work"}},                              // exact match, case aside
		{"wo", []string{"Work", "New group: wo"}},               // existing match comes first
		{"Music", []string{"New group: Music"}},                 // nothing matches
		{"  Music  ", []string{"New group: Music"}},             // trimmed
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
		Programs: []string{"git", "gitk", "htop", "nvim", "vim"}}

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
		if got := titles(m.Rows(TabRun, "", tt.query)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Run tab %q = %q, want %q", tt.query, got, tt.want)
		}
	}

	for _, item := range m.Rows(TabRun, "", "") {
		if item.Run == nil || item.Terminal == nil {
			t.Errorf("%q: every Run row needs Run and Terminal", item.Title)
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
