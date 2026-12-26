package ui

import (
	"image/color"
	"math"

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
	case theme.ColorNameSeparator:
		// No lines between rows: spacing separates them well enough, and
		// a ruled list reads as a table rather than a launcher.
		return color.Transparent
	case theme.ColorNameInputBackground, theme.ColorNameButton, theme.ColorNameHeaderBackground,
		theme.ColorNameInputBorder:
		return c.Surface
	case theme.ColorNameForeground:
		return c.Text
	case theme.ColorNamePlaceHolder:
		// The muted colour is for text: counts, subtitles, the key hints.
		return readable(c.Muted, c.Text, c.Background)
	case theme.ColorNameDisabled:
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

// minContrast is the WCAG AA contrast for body text.
const minContrast = 4.5

// readable is muted, moved toward text just far enough to read on bg: a
// contrast of minContrast. Many palettes' muted colour is their "comment"
// colour, chosen to recede in an editor, and some recede too far to read
// as the counts, subtitles and hints apptray writes in it: Tokyo Night's
// #565f89 on #1a1b26 is 2.7:1. One that already passes is left exactly as
// the theme has it. nil (a colour the theme leaves to Fyne) stays nil.
func readable(muted, text, bg color.Color) color.Color {
	if muted == nil || text == nil || bg == nil {
		return muted
	}
	from := color.NRGBAModel.Convert(muted).(color.NRGBA)
	to := color.NRGBAModel.Convert(text).(color.NRGBA)
	for step := 0; step <= 20; step++ {
		c := mix(from, to, float64(step)/20)
		if contrastRatio(c, bg) >= minContrast {
			return c
		}
	}
	return to
}

// mix is the colour f of the way from a to b.
func mix(a, b color.NRGBA, f float64) color.NRGBA {
	ch := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*f + 0.5) }
	return color.NRGBA{ch(a.R, b.R), ch(a.G, b.G), ch(a.B, b.B), ch(a.A, b.A)}
}

// contrastRatio is the WCAG contrast between two colours, from 1 (the same)
// to 21 (black on white).
func contrastRatio(a, b color.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// luminance is c's relative luminance, as WCAG defines it.
func luminance(c color.Color) float64 {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(n.R) + 0.7152*lin(n.G) + 0.0722*lin(n.B)
}

// fade scales c's opacity by alpha/255: 0x80 is half as opaque as c was.
func fade(c color.Color, alpha uint8) color.Color {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	n.A = uint8(uint16(n.A) * uint16(alpha) / 0xff)
	return n
}

// dimStyle is how secondary text, such as the "(11)" after the breadcrumb, is
// written: in the placeholder colour, so the text next to it reads first.
var dimStyle = widget.RichTextStyle{Inline: true, ColorName: theme.ColorNamePlaceHolder}

// codeStyle is dimStyle in monospace: a command in the key hints.
var codeStyle = widget.RichTextStyle{Inline: true, ColorName: theme.ColorNamePlaceHolder,
	TextStyle: fyne.TextStyle{Monospace: true}}

// headerStyle is a section's name on the System tab: small, bold and dim,
// a label for the rows under it rather than a row of its own.
var headerStyle = widget.RichTextStyle{Inline: true, ColorName: theme.ColorNamePlaceHolder,
	SizeName: theme.SizeNameCaptionText, TextStyle: fyne.TextStyle{Bold: true}}

// tabButton is one cell of the tab strip: the name, and under the active one
// a short bar in the accent colour. Deliberately quiet: the strip is for
// finding your way, the list is what you look at.
type tabButton struct {
	widget.BaseWidget
	name  *canvas.Text
	bar   *canvas.Rectangle
	onTap func()
}

func newTabButton(onTap func()) *tabButton {
	b := &tabButton{
		name:  canvas.NewText("", color.Black),
		bar:   canvas.NewRectangle(color.Transparent),
		onTap: onTap,
	}
	b.name.Alignment = fyne.TextAlignCenter
	b.bar.SetMinSize(fyne.NewSize(0, 2))
	b.bar.CornerRadius = 1
	b.ExtendBaseWidget(b)
	return b
}

// set fills the button in. Colours are looked up here, on every refresh,
// rather than once, so they follow the theme.
func (b *tabButton) set(name string, active bool) {
	b.name.Text = name
	b.name.Color = theme.Color(theme.ColorNamePlaceHolder)
	b.name.TextStyle = fyne.TextStyle{}
	b.bar.FillColor = color.Transparent
	if active {
		b.name.Color = theme.Color(theme.ColorNameForeground)
		b.name.TextStyle = fyne.TextStyle{Bold: true}
		b.bar.FillColor = theme.Color(theme.ColorNamePrimary)
	}
	b.name.Refresh()
	b.bar.Refresh()
}

func (b *tabButton) CreateRenderer() fyne.WidgetRenderer {
	// The bar spans the middle half of the cell, under the name.
	bar := container.New(middleHalf{}, b.bar)
	return widget.NewSimpleRenderer(container.NewPadded(container.NewBorder(nil, bar, nil, nil, b.name)))
}

func (b *tabButton) Tapped(*fyne.PointEvent) {
	if b.onTap != nil {
		b.onTap()
	}
}

// middleHalf lays each object out across the middle half of the space, at
// its own minimum height.
type middleHalf struct{}

func (middleHalf) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var h float32
	for _, o := range objects {
		h = max(h, o.MinSize().Height)
	}
	return fyne.NewSize(0, h)
}

func (middleHalf) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Move(fyne.NewPos(size.Width/4, 0))
		o.Resize(fyne.NewSize(size.Width/2, size.Height))
	}
}
