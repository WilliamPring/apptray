package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"workflow-orchestrator/internal/config"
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

// dimStyle is how secondary text, such as the "(11)" after the breadcrumb, is
// written: in the placeholder colour, so the text next to it reads first.
var dimStyle = widget.RichTextStyle{Inline: true, ColorName: theme.ColorNamePlaceHolder}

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
