package ui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"apptray/internal/config"
)

// appTheme is Fyne's own theme with the colours from [theme] laid over it.
// Anything the config does not set falls through to Fyne, so an empty
// [theme] looks exactly like no theme at all.
type appTheme struct {
	fyne.Theme
	cfg config.Theme
}

func newTheme(cfg config.Theme) fyne.Theme {
	return appTheme{Theme: theme.DefaultTheme(), cfg: cfg}
}

func (t appTheme) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch t.cfg.Mode {
	case config.ModeDark:
		v = theme.VariantDark
	case config.ModeLight:
		v = theme.VariantLight
	}
	if c := t.lookup(name); c != nil {
		return c
	}
	return t.Theme.Color(name, v)
}

// lookup maps Fyne's colour names onto the five colours of a config.Theme.
// It returns nil for anything the theme does not set, and Color falls back
// to Fyne.
func (t appTheme) lookup(name fyne.ThemeColorName) color.Color {
	c := t.cfg
	switch name {
	case theme.ColorNameBackground, theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground:
		return c.Background
	case theme.ColorNameInputBackground, theme.ColorNameButton, theme.ColorNameHeaderBackground,
		theme.ColorNameSeparator, theme.ColorNameInputBorder:
		return c.Surface
	case theme.ColorNameForeground:
		return c.Text
	case theme.ColorNamePlaceHolder, theme.ColorNameDisabled:
		return c.Muted
	case theme.ColorNamePrimary:
		return c.Accent
	case theme.ColorNameForegroundOnPrimary:
		if c.Accent != nil {
			return contrast(c.Accent)
		}
	// The selected row and the focus outline are see-through versions of
	// the accent, so the text on them stays readable.
	case theme.ColorNameSelection:
		if c.Accent != nil {
			return fade(c.Accent, 0x55)
		}
	case theme.ColorNameFocus:
		if c.Accent != nil {
			return fade(c.Accent, 0x80)
		}
	case theme.ColorNameHover:
		if c.Text != nil {
			return fade(c.Text, 0x14)
		}
	}
	return nil
}

// contrast picks black or white, whichever reads better on c: the text on
// the active tab, which is filled with the accent. Pale accents (Nord's
// frost, Gruvbox's yellow) need dark text; deep ones need white.
func contrast(c color.Color) color.Color {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	// Perceived brightness, ITU-R BT.601 weights.
	if 299*int(n.R)+587*int(n.G)+114*int(n.B) > 150_000 {
		return color.NRGBA{0x10, 0x10, 0x10, 0xff}
	}
	return color.White
}

// fade scales c's opacity by alpha/255: 0x80 is half as opaque as c was.
func fade(c color.Color, alpha uint8) color.Color {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	n.A = uint8(uint16(n.A) * uint16(alpha) / 0xff)
	return n
}

// dimStyle is how counts such as "(11)" are written: in the placeholder
// colour, so the name next to them reads first.
var dimStyle = widget.RichTextStyle{Inline: true, ColorName: theme.ColorNamePlaceHolder}

// tabButton is one cell of the tab strip: "Search (11)", with the count in
// lighter text. A widget.Button draws its label in one style only, hence a
// widget of our own: a rounded background and two pieces of text.
type tabButton struct {
	widget.BaseWidget
	bg          *canvas.Rectangle
	name, count *canvas.Text
	box, center *fyne.Container
	onTap       func()
}

func newTabButton(onTap func()) *tabButton {
	b := &tabButton{
		bg:    canvas.NewRectangle(color.Transparent),
		name:  canvas.NewText("", color.Black),
		count: canvas.NewText("", color.Black),
		onTap: onTap,
	}
	b.bg.CornerRadius = theme.InputRadiusSize()
	b.name.TextStyle = fyne.TextStyle{Bold: true}
	b.box = container.NewHBox(b.name, b.count)
	b.center = container.NewCenter(b.box)
	b.ExtendBaseWidget(b)
	return b
}

// set fills the button in. Colours are looked up here, on every refresh,
// rather than once, so they follow the theme.
func (b *tabButton) set(name string, count int, active bool) {
	fg := theme.Color(theme.ColorNameForeground)
	b.bg.FillColor = theme.Color(theme.ColorNameButton)
	if active {
		fg = theme.Color(theme.ColorNameForegroundOnPrimary)
		b.bg.FillColor = theme.Color(theme.ColorNamePrimary)
	}
	b.name.Text, b.name.Color = name, fg
	b.count.Text, b.count.Color = fmt.Sprintf("(%d)", count), fade(fg, 0x99)

	b.bg.Refresh()
	b.name.Refresh()
	b.count.Refresh()
	// The text changed width. Re-centre the pair: the centring container
	// sized and placed it from the old text, and is not told on its own.
	b.center.Refresh()
}

func (b *tabButton) CreateRenderer() fyne.WidgetRenderer {
	// Padded twice: the same height as a regular button.
	inner := container.NewPadded(container.NewPadded(b.center))
	return widget.NewSimpleRenderer(container.NewStack(b.bg, inner))
}

func (b *tabButton) Tapped(*fyne.PointEvent) {
	if b.onTap != nil {
		b.onTap()
	}
}
