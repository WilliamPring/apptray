package search

import (
	"slices"
	"strings"
	"testing"

	"apptray/internal/desktop"
)

// entryWithLower creates a desktop.Entry with NameLower computed, as ParseFile would.
func entryWithLower(e desktop.Entry) desktop.Entry {
	e.NameLower = strings.ToLower(e.Name)
	return e
}

func TestFilter(t *testing.T) {
	entries := []desktop.Entry{
		entryWithLower(desktop.Entry{Name: "Firefox"}),
		entryWithLower(desktop.Entry{Name: "Brave"}),
		entryWithLower(desktop.Entry{Name: "LibreOffice Writer"}),
	}

	// Table-driven test: one row per case, same checking code for all.
	tests := []struct {
		name  string
		query string
		want  int
	}{
		{"empty query returns all", "", 3},
		{"substring in the middle", "office", 1},
		{"no match", "zzz", 0},
		{"surrounding spaces ignored", "  brave ", 1},

		// Fuzzy: the letters only have to appear in order, so a query can
		// skip whole words. This is the point of the mode, and also the cost
		// of it — see the two matches for "FIRE" below.
		{"initials across words", "lw", 1},
		{"case insensitive, and fuzzy enough to catch a second name", "FIRE", 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Filter(entries, tt.query)
			if len(got) != tt.want {
				t.Errorf("Filter(%q) returned %d entries, want %d", tt.query, len(got), tt.want)
			}
		})
	}
}

func TestFilterRanks(t *testing.T) {
	entries := []desktop.Entry{
		entryWithLower(desktop.Entry{Name: "Firefox"}),
		entryWithLower(desktop.Entry{Name: "Brave"}),
		entryWithLower(desktop.Entry{Name: "LibreOffice Writer"}),
	}

	// Both names contain f-i-r-e in order, so matching alone is not enough:
	// the one that spells it out has to come first.
	got := Filter(entries, "fire")
	if len(got) == 0 {
		t.Fatal("Filter found nothing")
	}
	if got[0].Name != "Firefox" {
		t.Errorf("best match is %q, want %q", got[0].Name, "Firefox")
	}
}

func TestScore(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		query  string
		wantOK bool
	}{
		{"exact prefix", "Firefox", "fire", true},
		{"letters in order with gaps", "LibreOffice Writer", "lof", true},
		{"start of each word", "GNU Image Manipulation Program", "gimp", true},
		{"wrong order does not match", "Firefox", "erif", false},
		{"a letter that is not there", "Brave", "bz", false},
		{"empty query matches anything", "Brave", "   ", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := Score(tt.in, tt.query); ok != tt.wantOK {
				t.Errorf("Score(%q, %q) ok = %v, want %v", tt.in, tt.query, ok, tt.wantOK)
			}
		})
	}
}

func TestScorePrefersWordStarts(t *testing.T) {
	// "gimp" spelled out by the initials of four words should beat the same
	// letters buried inside one word, or the ranking is useless.
	acronym, ok := Score("GNU Image Manipulation Program", "gimp")
	if !ok {
		t.Fatal("the acronym did not match")
	}
	buried, ok := Score("Imaging Mop", "gimp")
	if !ok {
		t.Skip("second name did not match; nothing to compare")
	}
	if acronym <= buried {
		t.Errorf("acronym scored %d, buried scored %d: want the acronym higher", acronym, buried)
	}
}

func TestFilterFindsAppsByWhatTheyDo(t *testing.T) {
	entries := []desktop.Entry{
		entryWithLower(desktop.Entry{Name: "Firefox", GenericName: "Web Browser", Exec: "/usr/lib/firefox/firefox %u"}),
		entryWithLower(desktop.Entry{Name: "qpwgraph", GenericName: "PipeWire Graph", Keywords: []string{"Audio", "Patchbay"}}),
		entryWithLower(desktop.Entry{Name: "Visual Studio Code", Exec: "/usr/bin/code --new-window %F"}),
		entryWithLower(desktop.Entry{Name: "Patch Notes", Categories: []string{"Office"}}),
	}

	tests := []struct {
		query string
		want  []string
	}{
		// The name match comes first; the keyword match follows it.
		{"patch", []string{"Patch Notes", "qpwgraph"}},
		{"pipewire", []string{"qpwgraph"}},       // GenericName
		{"browser", []string{"Firefox"}},         // GenericName
		{"code", []string{"Visual Studio Code"}}, // name (fuzzy) and program
		{"office", []string{"Patch Notes"}},      // Categories
		{"usr", nil},                             // the program's directory is not searched
		{"ptchby", nil},                          // descriptions are not fuzzy
	}
	for _, tt := range tests {
		var got []string
		for _, e := range Filter(entries, tt.query) {
			got = append(got, e.Name)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("Filter(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

func TestFilterBoosted(t *testing.T) {
	entries := []desktop.Entry{
		entryWithLower(desktop.Entry{ID: "chromium", Name: "Chromium"}),
		entryWithLower(desktop.Entry{ID: "code", Name: "Code"}),
		entryWithLower(desktop.Entry{ID: "firefox", Name: "Firefox"}),
		entryWithLower(desktop.Entry{ID: "writer", Name: "LibreOffice Writer"}),
	}
	used := map[string]int{"code": 25, "writer": 25}
	boost := func(e desktop.Entry) int { return used[e.ID] }

	names := func(es []desktop.Entry) []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Name)
		}
		return out
	}

	// A tie on the name ("c" starts both): the app you use wins.
	if got := names(FilterBoosted(entries, "c", boost)); got[0] != "Code" {
		t.Errorf(`"c" ranks %q first, want Code: it is used, Chromium is not`, got)
	}
	// Not a tie: "fire" spells out Firefox, and a bonus on a scattered match
	// in "LibreOffice Writer" must not overturn that.
	if got := names(FilterBoosted(entries, "fire", boost)); got[0] != "Firefox" {
		t.Errorf(`"fire" ranks %q first, want Firefox`, got)
	}
	// nil boost is plain Filter.
	if got, want := names(FilterBoosted(entries, "c", nil)), names(Filter(entries, "c")); !slices.Equal(got, want) {
		t.Errorf("nil boost = %q, Filter = %q", got, want)
	}
}

func TestDescribes(t *testing.T) {
	qpw := desktop.Entry{Name: "qpwgraph", GenericName: "PipeWire Graph", Keywords: []string{"Audio", "Patchbay"}}
	tests := []struct{ query, want string }{
		{"patch", "Patchbay"},      // the keyword, as written in the file
		{"pipe", "PipeWire Graph"}, // GenericName is checked first
		{"qpw", ""},                // the name is not a description
		{"", ""},
	}
	for _, tt := range tests {
		if got := Describes(qpw, tt.query); got != tt.want {
			t.Errorf("Describes(qpwgraph, %q) = %q, want %q", tt.query, got, tt.want)
		}
	}
}

func TestFuzzyScoreNeedsEveryLetterInOrder(t *testing.T) {
	// The first version matched whenever the query's LAST letter started a
	// word: "xyzf" found Firefox, "qqqs" found Steam.
	for _, tt := range []struct {
		query, target string
		want          bool
	}{
		{"xyzf", "Firefox", false},
		{"qqqs", "Steam", false},
		{"ab", "b-a", false},
		{"erif", "Firefox", false},
		{"fire", "Firefox", true},
		{"lof", "LibreOffice Writer", true},
		{"FX", "firefox", true},
		{"é", "Café", true},
		{"ae", "Cafeteria", true}, // a poor match is still a match
	} {
		_, positions := FuzzyScore(tt.query, tt.target)
		if got := positions != nil; got != tt.want {
			t.Errorf("FuzzyScore(%q, %q) matched = %v, want %v", tt.query, tt.target, got, tt.want)
		}
		if got := FuzzyMatch(tt.query, tt.target); got != tt.want {
			t.Errorf("FuzzyMatch(%q, %q) = %v, want %v", tt.query, tt.target, got, tt.want)
		}
	}
}

func TestFuzzyScoreFindsTheBestPlacement(t *testing.T) {
	// Score takes the first c, o, d, e it meets, scattered over "Vscode
	// Companion"; the best placement is the word "Code".
	score, positions := FuzzyScore("code", "Visual Companion Code")
	if want := []int{17, 18, 19, 20}; !slices.Equal(positions, want) {
		t.Errorf("positions = %v, want %v", positions, want)
	}
	greedy, _ := Score("Visual Companion Code", "code")
	if score <= greedy {
		t.Errorf("best placement scored %d, no better than the first placement's %d", score, greedy)
	}
	// Never worse than Score: the first placement is one of those it tries.
	for _, tt := range [][2]string{{"Firefox", "fx"}, {"GNU Image Manipulation Program", "gimp"}, {"LibreOffice Writer", "low"}, {"xterm", "x"}} {
		best, _ := FuzzyScore(tt[1], tt[0])
		first, _ := Score(tt[0], tt[1])
		if best < first {
			t.Errorf("FuzzyScore(%q, %q) = %d, below Score's %d", tt[1], tt[0], best, first)
		}
	}
}

func TestFuzzySearchRanksAndBoosts(t *testing.T) {
	entries := []desktop.Entry{
		entryWithLower(desktop.Entry{ID: "chromium", Name: "Chromium"}),
		entryWithLower(desktop.Entry{ID: "code", Name: "Code"}),
		entryWithLower(desktop.Entry{ID: "firefox", Name: "Firefox"}),
		entryWithLower(desktop.Entry{ID: "qpwgraph", Name: "qpwgraph", Keywords: []string{"Patchbay"}}),
	}
	names := func(es []desktop.Entry) []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Name)
		}
		return out
	}
	if got := names(FuzzySearch("xyzf", entries, nil)); got != nil {
		t.Errorf("xyzf found %v, want nothing", got)
	}
	if got := names(FuzzySearch("patch", entries, nil)); !slices.Equal(got, []string{"qpwgraph"}) {
		t.Errorf("patch found %v, want qpwgraph by its keyword", got)
	}
	// "c": a tie on the name, settled by use.
	boost := func(e desktop.Entry) int {
		if e.ID == "code" {
			return 5
		}
		return 0
	}
	if got := names(FuzzySearch("c", entries, boost)); len(got) < 2 || got[0] != "Code" {
		t.Errorf("c with Code used = %v, want Code first", got)
	}
}

func TestScoreWithoutAllocating(t *testing.T) {
	// Score runs on every program on $PATH at every key after ">".
	allocs := testing.AllocsPerRun(100, func() { scoreLower("gnu image manipulation program", "gimp") })
	if allocs != 0 {
		t.Errorf("scoreLower allocated %v times, want 0", allocs)
	}
	var m matcher
	m.score("visual studio code", "code", false) // first use sizes the buffers
	allocs = testing.AllocsPerRun(100, func() { m.score("visual studio code", "vsc", false) })
	if allocs != 0 {
		t.Errorf("matcher.score allocated %v times, want 0", allocs)
	}
}

func TestPrefixSearch(t *testing.T) {
	names := func(es []desktop.Entry) []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Name)
		}
		return out
	}
	entries := []desktop.Entry{
		{Name: "Alpha Viewer", Keywords: []string{"fox"}},
		{Name: "Firefox"},
		{Name: "Fire"},
		{Name: "Foxglove"},
		{Name: "Wildfire"},
	}
	for _, tt := range []struct {
		query string
		want  []string
	}{
		// Name matches first, however weak; the keyword match last.
		{"fox", []string{"Foxglove", "Firefox", "Alpha Viewer"}},
		// Exact, then prefix, then anywhere in the name. Spaces don't count.
		{"fire ", []string{"Fire", "Firefox", "Wildfire"}},
	} {
		if got := names(PrefixSearch(tt.query, entries, nil)); !slices.Equal(got, tt.want) {
			t.Errorf("PrefixSearch(%q) = %q, want %q", tt.query, got, tt.want)
		}
	}
}
