package config

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
)

// Accepted values of "mode" in [theme].
const (
	ModeDark  = "dark"
	ModeLight = "light"
)

// Theme is the set of colours workflow-orchestrator draws with. A nil colour means "the
// toolkit's own", and an empty Mode follows the desktop's light or dark
// preference, so the zero Theme is simply Fyne's look.
//
// Colours are image/color values rather than Fyne ones, so config keeps no
// GUI imports; internal/ui hands them to Fyne.
type Theme struct {
	Mode       string      // "", ModeDark or ModeLight
	Background color.Color // the window
	Surface    color.Color // the search box, the tab buttons, row separators
	Text       color.Color // app names, the search text
	Muted      color.Color // the lighter text: counts, subtitles, the key hint
	Accent     color.Color // the selected row, the active tab, the focus outline
}

// hex builds a colour from "#rrggbb" in the palettes below. They are
// written by hand, so a typo is a programming error and panics at startup
// (and in the tests), rather than being reported like a config mistake.
func hex(s string) color.Color {
	c, err := ParseColor(s)
	if err != nil {
		panic(err)
	}
	return c
}

// Themes are the built-in palettes, chosen with "name = ..." in [theme]. Most
// borrow the colours of a well-known editor and terminal scheme, so workflow-orchestrator
// can match the rest of your desktop.
var Themes = map[string]Theme{
	// Fyne's own look, following the desktop's light or dark setting.
	"default": {},
	// Fyne's own look, forced one way or the other.
	"dark":  {Mode: ModeDark},
	"light": {Mode: ModeLight},

	// Pitch black, for OLED screens and minimal setups.
	"black": {Mode: ModeDark, Background: hex("#000000"), Surface: hex("#161616"),
		Text: hex("#e6e6e6"), Muted: hex("#7a7a7a"), Accent: hex("#e86a33")},

	// https://www.nordtheme.com
	"nord": {Mode: ModeDark, Background: hex("#2e3440"), Surface: hex("#3b4252"),
		Text: hex("#eceff4"), Muted: hex("#7b88a1"), Accent: hex("#88c0d0")},

	// https://draculatheme.com
	"dracula": {Mode: ModeDark, Background: hex("#282a36"), Surface: hex("#44475a"),
		Text: hex("#f8f8f2"), Muted: hex("#6272a4"), Accent: hex("#bd93f9")},

	// https://github.com/morhetz/gruvbox
	"gruvbox": {Mode: ModeDark, Background: hex("#282828"), Surface: hex("#3c3836"),
		Text: hex("#ebdbb2"), Muted: hex("#928374"), Accent: hex("#fabd2f")},

	// https://ethanschoonover.com/solarized
	"solarized-dark": {Mode: ModeDark, Background: hex("#002b36"), Surface: hex("#073642"),
		Text: hex("#93a1a1"), Muted: hex("#586e75"), Accent: hex("#268bd2")},
	"solarized-light": {Mode: ModeLight, Background: hex("#fdf6e3"), Surface: hex("#eee8d5"),
		Text: hex("#586e75"), Muted: hex("#93a1a1"), Accent: hex("#268bd2")},

	// https://catppuccin.com
	"catppuccin-mocha": {Mode: ModeDark, Background: hex("#1e1e2e"), Surface: hex("#313244"),
		Text: hex("#cdd6f4"), Muted: hex("#7f849c"), Accent: hex("#cba6f7")},
	"catppuccin-latte": {Mode: ModeLight, Background: hex("#eff1f5"), Surface: hex("#ccd0da"),
		Text: hex("#4c4f69"), Muted: hex("#8c8fa1"), Accent: hex("#8839ef")},

	// https://github.com/folke/tokyonight.nvim
	"tokyo-night": {Mode: ModeDark, Background: hex("#1a1b26"), Surface: hex("#24283b"),
		Text: hex("#c0caf5"), Muted: hex("#565f89"), Accent: hex("#7aa2f7")},

	// Atom's One Dark
	"one-dark": {Mode: ModeDark, Background: hex("#282c34"), Surface: hex("#353b45"),
		Text: hex("#abb2bf"), Muted: hex("#5c6370"), Accent: hex("#61afef")},

	// https://rosepinetheme.com
	"rose-pine": {Mode: ModeDark, Background: hex("#191724"), Surface: hex("#26233a"),
		Text: hex("#e0def4"), Muted: hex("#6e6a86"), Accent: hex("#c4a7e7")},
}

// ThemeNames returns the built-in theme names in a stable order: the plain
// ones first, then the rest alphabetically. The README gallery and the
// -theme error message both use it.
func ThemeNames() []string {
	plain := []string{"default", "dark", "light", "black"}
	var rest []string
	for name := range Themes {
		if !slices.Contains(plain, name) {
			rest = append(rest, name)
		}
	}
	slices.Sort(rest)
	return append(plain, rest...)
}

// LookupTheme returns the built-in theme called name, case-insensitively.
// "custom" is accepted as another name for "default", for configs that set
// every colour themselves and want to say so.
func LookupTheme(name string) (Theme, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "custom" {
		name = "default"
	}
	t, ok := Themes[name]
	return t, ok
}

// over returns t with every colour that o sets replaced by o's.
func (t Theme) over(o Theme) Theme {
	if o.Mode != "" {
		t.Mode = o.Mode
	}
	for _, f := range []struct{ dst, src *color.Color }{
		{&t.Background, &o.Background}, {&t.Surface, &o.Surface},
		{&t.Text, &o.Text}, {&t.Muted, &o.Muted}, {&t.Accent, &o.Accent},
	} {
		if *f.src != nil {
			*f.dst = *f.src
		}
	}
	return t
}

// set applies one key=value line of [theme], other than "name", to t. It
// returns an error for a value it cannot read, which Load turns into a
// warning.
func (t *Theme) set(key, value string) error {
	switch strings.ToLower(key) {
	case "mode":
		switch v := strings.ToLower(value); v {
		case ModeDark, ModeLight:
			t.Mode = v
		case "system", "":
			t.Mode = ""
		default:
			return fmt.Errorf("mode %q: want dark, light or system", value)
		}
		return nil
	case "background":
		return setColor(&t.Background, value)
	case "surface":
		return setColor(&t.Surface, value)
	case "text":
		return setColor(&t.Text, value)
	case "muted":
		return setColor(&t.Muted, value)
	case "accent":
		return setColor(&t.Accent, value)
	}
	return fmt.Errorf("[theme] has no setting %q (want name, mode, background, surface, text, muted or accent)", key)
}

func setColor(dst *color.Color, value string) error {
	c, err := ParseColor(value)
	if err != nil {
		return err
	}
	*dst = c
	return nil
}

// ParseColor reads "#000000", "#000" or "#000000cc" (with alpha), the forms
// people copy out of colour pickers and i3 configs.
func ParseColor(s string) (color.NRGBA, error) {
	hex := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(hex) == 3 { // #abc is short for #aabbcc
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) == 6 {
		hex += "ff"
	}
	var c color.NRGBA
	if len(hex) != 8 {
		return c, fmt.Errorf("colour %q: want #rrggbb, #rgb or #rrggbbaa", s)
	}
	if _, err := fmt.Sscanf(hex, "%02x%02x%02x%02x", &c.R, &c.G, &c.B, &c.A); err != nil {
		return c, fmt.Errorf("colour %q: want #rrggbb, #rgb or #rrggbbaa", s)
	}
	return c, nil
}
