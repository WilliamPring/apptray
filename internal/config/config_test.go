package config

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"apptray/internal/desktop"
)

// writeConf drops a config file in a directory that the test framework deletes
// for us afterwards. Each case gets its own file, so the input sits right next
// to the assertion instead of in a shared testdata/ fixture.
func writeConf(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "apptray.conf")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing the test config: %v", err)
	}
	return path
}

func TestLoadMissingFile(t *testing.T) {
	// A fresh install has no config. That is the normal case, not an error.
	got, err := Load(filepath.Join(t.TempDir(), "does-not-exist.conf"))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Errorf("got %+v, want %+v", got, Default())
	}
}

func TestLoad(t *testing.T) {
	path := writeConf(t, `
# a comment, and the blank line above it

[Settings]
tabs = top   # a comment may end a line
unfocus = stay

[groups]
Work = slack; zoom; code
Media = vlc;
`)

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if got.TabsAt != TabsTop {
		t.Errorf("TabsAt = %q, want %q", got.TabsAt, TabsTop)
	}
	if got.CloseOnUnfocus {
		t.Errorf("CloseOnUnfocus = %v, want false", got.CloseOnUnfocus)
	}
	wantGroups := map[string][]string{
		"Work":  {"slack", "zoom", "code"},
		"Media": {"vlc"},
	}
	if !reflect.DeepEqual(got.Groups, wantGroups) {
		t.Errorf("Groups = %v, want %v", got.Groups, wantGroups)
	}
	// Theme should be the default dark theme
	if got.ThemeName != "dark" {
		t.Errorf("ThemeName = %q, want %q", got.ThemeName, "dark")
	}
}

func TestLoadIgnoresBadSettings(t *testing.T) {
	// A typo in the config should never stop apptray from opening.
	path := writeConf(t, `
[settings]
theme = dracula
tabs = sideways
no-equals-sign-here
`)

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if got.TabsAt != TabsBottom {
		t.Errorf("TabsAt = %q, want the default %q", got.TabsAt, TabsBottom)
	}
}

func TestLoadRepeatedGroupKeyAppends(t *testing.T) {
	path := writeConf(t, "[groups]\nWork = slack; zoom\nWork = code\n")

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	want := []string{"slack", "zoom", "code"}
	if !reflect.DeepEqual(got.Groups["Work"], want) {
		t.Errorf("Groups[\"Work\"] = %v, want %v", got.Groups["Work"], want)
	}
}

func TestGroupsFor(t *testing.T) {
	c := Config{Groups: map[string][]string{
		"Work":  {"slack", "code"},
		"Admin": {"slack"},
	}}

	tests := []struct {
		name  string
		entry desktop.Entry
		want  []string
	}{
		{
			"an ID in two groups is in both, sorted, after its category",
			desktop.Entry{ID: "slack", Categories: []string{"Network"}},
			[]string{"Internet", "Admin", "Work"},
		},
		{
			"a group adds to the entry's category, never replaces it",
			desktop.Entry{ID: "code", Categories: []string{"Development"}},
			[]string{"Development", "Work"},
		},
		{
			"in a group but no category: still in Other",
			desktop.Entry{ID: "code"},
			[]string{FallbackGroup, "Work"},
		},
		{
			"untagged falls back to the first category we recognise",
			desktop.Entry{ID: "firefox", Categories: []string{"Network", "WebBrowser"}},
			[]string{"Internet"},
		},
		{
			"unknown categories are skipped, not guessed at",
			desktop.Entry{ID: "nvim", Categories: []string{"Qt", "X-Vendor", "IDE"}},
			[]string{"Development"},
		},
		{
			"no tag and no categories",
			desktop.Entry{ID: "mystery"},
			[]string{FallbackGroup},
		},
		{
			"no tag and nothing recognisable",
			desktop.Entry{ID: "mystery", Categories: []string{"X-Vendor"}},
			[]string{FallbackGroup},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note the second case: "code" is in Work, and stays in
			// Development too, as a tag added in the window would.
			if got := c.GroupsFor(tt.entry); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GroupsFor(%+v) = %v, want %v", tt.entry, got, tt.want)
			}
		})
	}
}

func TestDefaultPath(t *testing.T) {
	// t.Setenv restores the old value when the test ends, so these two cases
	// cannot leak into each other.
	t.Run("honours XDG_CONFIG_HOME", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "/xdg")

		want := filepath.Join("/xdg", "apptray", "apptray.conf")
		if got := DefaultPath(); got != want {
			t.Errorf("DefaultPath() = %q, want %q", got, want)
		}
	})

	t.Run("falls back to ~/.config", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", "/home/tester")

		want := filepath.Join("/home/tester", ".config", "apptray", "apptray.conf")
		if got := DefaultPath(); got != want {
			t.Errorf("DefaultPath() = %q, want %q", got, want)
		}
	})
}

func TestLoadKeys(t *testing.T) {
	path := writeConf(t, `
[keys]
pin = Alt+Shift+P
tag = ctrl+v        # taken by paste: warned about, default kept
open = ctrl+o       # not an action
`)

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if want := (Shortcut{Alt: true, Shift: true, Key: "P"}); got.Keys.Pin != want {
		t.Errorf("Pin = %+v, want %+v", got.Keys.Pin, want)
	}
	if got.Keys.Tag != DefaultKeys().Tag {
		t.Errorf("Tag = %v, want the default %v kept", got.Keys.Tag, DefaultKeys().Tag)
	}
	if len(got.Warnings) != 2 {
		t.Errorf("got %d warnings, want 2 (bad tag, unknown action): %q", len(got.Warnings), got.Warnings)
	}
}

func TestParseShortcut(t *testing.T) {
	tests := []struct {
		in   string
		want string // String() of the result; "" means an error is expected
	}{
		{"ctrl+p", "Ctrl+P"},
		{" Ctrl + Shift + t ", "Ctrl+Shift+T"},
		{"super+f2", "Super+F2"},
		{"mod4+1", "Super+1"}, // i3's name for Super
		{"alt+mod1+x", "Alt+X"},

		{"p", ""},                        // would type into the search box
		{"shift+p", ""},                  // so would this
		{"ctrl+a", ""},                   // select all
		{"ctrl+shift+a", "Ctrl+Shift+A"}, // not reserved
		{"hyper+p", ""},                  // unknown modifier
		{"ctrl+enter", ""},               // not a letter, digit or F-key
		{"ctrl+f13", ""},
		{"ctrl+f1x", ""},
	}
	for _, tt := range tests {
		sc, err := ParseShortcut(tt.in)
		switch {
		case tt.want == "" && err == nil:
			t.Errorf("ParseShortcut(%q) = %v, want an error", tt.in, sc)
		case tt.want != "" && err != nil:
			t.Errorf("ParseShortcut(%q): %v", tt.in, err)
		case tt.want != "" && sc.String() != tt.want:
			t.Errorf("ParseShortcut(%q) = %v, want %v", tt.in, sc, tt.want)
		}
	}
}

func TestLoadTheme(t *testing.T) {
	path := writeConf(t, `
[theme]
accent = #ff000080   # set before the name, and still wins
name = Nord
text = blue          # not a colour: warned about, the theme's own kept
`)

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	want := Themes["nord"]
	want.Accent = color.NRGBA{0xff, 0, 0, 0x80}
	if !reflect.DeepEqual(got.Theme, want) {
		t.Errorf("Theme = %+v, want nord with a red accent %+v", got.Theme, want)
	}
	if len(got.Warnings) != 1 {
		t.Errorf("got %d warnings, want 1 for the bad text colour: %q", len(got.Warnings), got.Warnings)
	}
}

func TestLoadThemeCustom(t *testing.T) {
	// No name, or "custom": your colours on top of Fyne's own.
	path := writeConf(t, "[theme]\nname = custom\nbackground = #000\n")
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if want := (Theme{Background: color.NRGBA{0, 0, 0, 0xff}}); !reflect.DeepEqual(got.Theme, want) {
		t.Errorf("Theme = %+v, want %+v", got.Theme, want)
	}
}

func TestLoadThemeUnknownName(t *testing.T) {
	got, err := Load(writeConf(t, "[theme]\nname = neon\n"))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	// Unknown theme name should warn and keep the default dark theme
	if got.ThemeName != "dark" {
		t.Errorf("ThemeName = %q, want the default %q", got.ThemeName, "dark")
	}
	if len(got.Warnings) != 1 {
		t.Errorf("got %d warnings, want 1 for the unknown theme: %q", len(got.Warnings), got.Warnings)
	}
}

func TestThemeNames(t *testing.T) {
	names := ThemeNames()
	if len(names) != len(Themes) {
		t.Errorf("ThemeNames lists %d themes, Themes holds %d", len(names), len(Themes))
	}
	for _, name := range names {
		th, ok := LookupTheme(name)
		if !ok {
			t.Errorf("%q is listed but cannot be looked up", name)
		}
		// A full palette sets all five colours; a half-set one would mix
		// its colours with Fyne's and look broken.
		set := 0
		for _, c := range []color.Color{th.Background, th.Surface, th.Text, th.Muted, th.Accent} {
			if c != nil {
				set++
			}
		}
		if set != 0 && set != 5 {
			t.Errorf("%q sets %d of 5 colours", name, set)
		}
	}
}

func TestParseColor(t *testing.T) {
	for _, bad := range []string{"", "#12", "#12345", "#gggggg", "black", "#1234567"} {
		if _, err := ParseColor(bad); err == nil {
			t.Errorf("ParseColor(%q) returned no error", bad)
		}
	}
	if c, err := ParseColor(" #FFaa00 "); err != nil || c != (color.NRGBA{0xff, 0xaa, 0x00, 0xff}) {
		t.Errorf("ParseColor(#FFaa00) = %v, %v", c, err)
	}
}

func TestLoadAllSettings(t *testing.T) {
	path := writeConf(t, `
[settings]
theme = dracula
layout = horizontal
font = Ubuntu Mono
fontsize = 16
width = 800
height = 600
position = bottom
windowstyle = dock
closeonselect = false
searchmode = prefix
historysize = 100
clipsize = 200
`)

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if got.ThemeName != "dracula" {
		t.Errorf("ThemeName = %q, want %q", got.ThemeName, "dracula")
	}
	if got.Layout != "horizontal" {
		t.Errorf("Layout = %q, want %q", got.Layout, "horizontal")
	}
	if got.Font != "Ubuntu Mono" {
		t.Errorf("Font = %q, want %q", got.Font, "Ubuntu Mono")
	}
	if got.FontSize != 16 {
		t.Errorf("FontSize = %d, want %d", got.FontSize, 16)
	}
	if got.Width != 800 {
		t.Errorf("Width = %d, want %d", got.Width, 800)
	}
	if got.Height != 600 {
		t.Errorf("Height = %d, want %d", got.Height, 600)
	}
	if got.Position != "bottom" {
		t.Errorf("Position = %q, want %q", got.Position, "bottom")
	}
	if got.WindowStyle != "dock" {
		t.Errorf("WindowStyle = %q, want %q", got.WindowStyle, "dock")
	}
	if got.CloseOnSelect {
		t.Errorf("CloseOnSelect = %v, want false", got.CloseOnSelect)
	}
	if got.SearchMode != "prefix" {
		t.Errorf("SearchMode = %q, want %q", got.SearchMode, "prefix")
	}
	if got.HistorySize != 100 {
		t.Errorf("HistorySize = %d, want %d", got.HistorySize, 100)
	}
	if got.ClipSize != 200 {
		t.Errorf("ClipSize = %d, want %d", got.ClipSize, 200)
	}
}

func TestLoadPluginsAndCommands(t *testing.T) {
	path := writeConf(t, `
[plugins]
recent-apps; clipboard-history

[commands]
reboot = systemctl reboot
shutdown = systemctl poweroff
`)

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if len(got.Plugins) != 2 {
		t.Errorf("Plugins = %v, want 2 plugins", got.Plugins)
	}
	if !reflect.DeepEqual(got.Plugins, []string{"recent-apps", "clipboard-history"}) {
		t.Errorf("Plugins = %v, want [recent-apps clipboard-history]", got.Plugins)
	}
	if len(got.Commands) != 2 {
		t.Errorf("Commands = %v, want 2 commands", got.Commands)
	}
	if got.Commands["reboot"] != "systemctl reboot" {
		t.Errorf("Commands[reboot] = %q, want %q", got.Commands["reboot"], "systemctl reboot")
	}
}

func TestSaveAndReload(t *testing.T) {
	// Build a config with all the new fields
	c := Default()
	c.ThemeName = "nord"
	c.Layout = "horizontal"
	c.Font = "Monospace"
	c.FontSize = 18
	c.Width = 1000
	c.Height = 700
	c.Position = "left"
	c.WindowStyle = "panel"
	c.CloseOnSelect = false
	c.SearchMode = "prefix"
	c.HistorySize = 75
	c.ClipSize = 150
	c.Groups["Work"] = []string{"slack", "zoom"}
	c.Plugins = []string{"recent-apps"}
	c.Commands["reboot"] = "systemctl reboot"

	// Save it
	path := filepath.Join(t.TempDir(), "apptray", "config", "saved.conf")
	if err := Save(path, c); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	// Reload it
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load of saved config returned error: %v", err)
	}

	if loaded.ThemeName != c.ThemeName {
		t.Errorf("ThemeName = %q, want %q", loaded.ThemeName, c.ThemeName)
	}
	if loaded.Layout != c.Layout {
		t.Errorf("Layout = %q, want %q", loaded.Layout, c.Layout)
	}
	if loaded.Font != c.Font {
		t.Errorf("Font = %q, want %q", loaded.Font, c.Font)
	}
	if loaded.FontSize != c.FontSize {
		t.Errorf("FontSize = %d, want %d", loaded.FontSize, c.FontSize)
	}
	if loaded.Width != c.Width {
		t.Errorf("Width = %d, want %d", loaded.Width, c.Width)
	}
	if loaded.Height != c.Height {
		t.Errorf("Height = %d, want %d", loaded.Height, c.Height)
	}
	if loaded.Position != c.Position {
		t.Errorf("Position = %q, want %q", loaded.Position, c.Position)
	}
	if loaded.WindowStyle != c.WindowStyle {
		t.Errorf("WindowStyle = %q, want %q", loaded.WindowStyle, c.WindowStyle)
	}
	if loaded.CloseOnSelect != c.CloseOnSelect {
		t.Errorf("CloseOnSelect = %v, want %v", loaded.CloseOnSelect, c.CloseOnSelect)
	}
	if loaded.SearchMode != c.SearchMode {
		t.Errorf("SearchMode = %q, want %q", loaded.SearchMode, c.SearchMode)
	}
	if loaded.HistorySize != c.HistorySize {
		t.Errorf("HistorySize = %d, want %d", loaded.HistorySize, c.HistorySize)
	}
	if loaded.ClipSize != c.ClipSize {
		t.Errorf("ClipSize = %d, want %d", loaded.ClipSize, c.ClipSize)
	}
	if !reflect.DeepEqual(loaded.Groups["Work"], c.Groups["Work"]) {
		t.Errorf("Groups[Work] = %v, want %v", loaded.Groups["Work"], c.Groups["Work"])
	}
	if len(loaded.Plugins) != 1 || loaded.Plugins[0] != "recent-apps" {
		t.Errorf("Plugins = %v, want [recent-apps]", loaded.Plugins)
	}
	if loaded.Commands["reboot"] != "systemctl reboot" {
		t.Errorf("Commands[reboot] = %q, want %q", loaded.Commands["reboot"], "systemctl reboot")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name      string
		config    Config
		wantWarns int
	}{
		{
			"all defaults are valid",
			Default(),
			0,
		},
		{
			"unknown theme warns",
			Config{ThemeName: "unknown-theme", Layout: "vertical"},
			1,
		},
		{
			"invalid layout warns",
			Config{ThemeName: "dark", Layout: "diagonal"},
			1,
		},
		{
			"invalid position warns",
			Config{ThemeName: "dark", Layout: "vertical", Position: "center"},
			1,
		},
		{
			"invalid windowstyle warns",
			Config{ThemeName: "dark", Layout: "vertical", WindowStyle: "fullscreen"},
			1,
		},
		{
			"invalid searchmode warns",
			Config{ThemeName: "dark", Layout: "vertical", SearchMode: "regex"},
			1,
		},
		{
			"negative fontsize warns",
			Config{ThemeName: "dark", Layout: "vertical", FontSize: -5},
			1,
		},
		{
			"multiple issues all reported",
			Config{
				ThemeName: "unknown", Layout: "bad", Position: "bad",
				WindowStyle: "bad", SearchMode: "bad", FontSize: -1,
				Width: -1, Height: -1, HistorySize: -1, ClipSize: -1,
			},
			10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			warnings := Validate(tt.config)
			if len(warnings) != tt.wantWarns {
				t.Errorf("Validate returned %d warnings, want %d: %v", len(warnings), tt.wantWarns, warnings)
			}
		})
	}
}

func TestDefaultConfigValues(t *testing.T) {
	c := Default()

	if c.ThemeName != "dark" {
		t.Errorf("ThemeName = %q, want %q", c.ThemeName, "dark")
	}
	if c.Layout != "vertical" {
		t.Errorf("Layout = %q, want %q", c.Layout, "vertical")
	}
	if c.Font != "monospace" {
		t.Errorf("Font = %q, want %q", c.Font, "monospace")
	}
	if c.FontSize != 14 {
		t.Errorf("FontSize = %d, want %d", c.FontSize, 14)
	}
	if c.WindowStyle != "popup" {
		t.Errorf("WindowStyle = %q, want %q", c.WindowStyle, "popup")
	}
	if c.SearchMode != "fuzzy" {
		t.Errorf("SearchMode = %q, want %q", c.SearchMode, "fuzzy")
	}
	if c.HistorySize != 50 {
		t.Errorf("HistorySize = %d, want %d", c.HistorySize, 50)
	}
	if c.ClipSize != 100 {
		t.Errorf("ClipSize = %d, want %d", c.ClipSize, 100)
	}
	if c.Position != "top" {
		t.Errorf("Position = %q, want %q", c.Position, "top")
	}
	if !c.CloseOnSelect {
		t.Errorf("CloseOnSelect = %v, want true", c.CloseOnSelect)
	}
}

func TestLoadPower(t *testing.T) {
	path := writeConf(t, `
[power]
lock = i3lock -c 000000   # a comment
poweroff = systemctl poweroff -i
Hibernate = off
explode = boom
`)
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	want := map[string]string{"lock": "i3lock -c 000000", "shutdown": "systemctl poweroff -i", "hibernate": "off"}
	if !reflect.DeepEqual(got.Power, want) {
		t.Errorf("Power = %v, want %v", got.Power, want)
	}
	if len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], `"explode"`) {
		t.Errorf("Warnings = %q, want one about explode", got.Warnings)
	}
}

// "default" is a theme you can pick (Fyne's own look), not a stand-in for
// "no theme given": with no [theme] at all you get dark.
func TestThemeNameDefaultCanBeChosen(t *testing.T) {
	got, err := Load(writeConf(t, "[theme]\nname = default\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.ThemeName != "default" {
		t.Errorf("[theme] name = default gave %q", got.ThemeName)
	}
	got, err = Load(writeConf(t, "[settings]\ntabs = top\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.ThemeName != "dark" {
		t.Errorf("no [theme] gave %q, want dark", got.ThemeName)
	}
}
