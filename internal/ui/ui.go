package ui

import (
	"fmt"
	"image/color"
	"log"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	fynedesktop "fyne.io/fyne/v2/driver/desktop" // renamed: apptray has its own desktop package
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"apptray/internal/action"
	"apptray/internal/config"
	"apptray/internal/launcher"
	"apptray/internal/wm"
)

// searchEntry is a text entry that hands the navigation keys back to the
// launcher instead of swallowing them like widget.Entry does.
type searchEntry struct {
	widget.Entry
	onKey      func(*fyne.KeyEvent) bool              // true: handled, don't pass it on
	onShortcut func(*fynedesktop.CustomShortcut) bool // the same, for Ctrl+key
}

func newSearchEntry() *searchEntry {
	e := &searchEntry{}
	e.ExtendBaseWidget(e)
	return e
}

// AcceptsTab reports true so Tab reaches TypedKey, where onKey turns it into a
// mode switch.
//
// It reads backwards, but false is the trap: when the focused widget does not
// accept Tab, Fyne uses the key itself to move focus to the next widget and
// never calls TypedKey. Focus lands on the list or a tab button, and from then
// on Enter goes there instead of to the launcher.
func (e *searchEntry) AcceptsTab() bool { return true }

func (e *searchEntry) TypedKey(key *fyne.KeyEvent) {
	if e.onKey(key) {
		return
	}
	e.Entry.TypedKey(key)
}

// TypedShortcut is where the pin and tag keys, and Ctrl+N/P, arrive: Fyne turns a key pressed
// with Ctrl (or Alt, or Super) into a CustomShortcut instead of a TypedKey.
// Anything we do not claim, such as Ctrl+V, goes on to widget.Entry as usual.
func (e *searchEntry) TypedShortcut(s fyne.Shortcut) {
	if cs, ok := s.(*fynedesktop.CustomShortcut); ok && e.onShortcut != nil && e.onShortcut(cs) {
		return
	}
	e.Entry.TypedShortcut(s)
}

// shiftHeld reports whether Shift is down right now.
//
// fyne.KeyEvent carries no modifiers, and Fyne only turns key combinations into
// shortcuts when something other than Shift is held, so Shift-Tab arrives at
// TypedKey looking exactly like Tab. The desktop driver does track modifiers,
// though, and updates them before it delivers the key, so we ask it.
//
// A variable so tests, whose driver tracks no modifiers, can hold Shift.
var shiftHeld = func() bool { return held(fyne.KeyModifierShift) }

// background runs f on a goroutine of its own: a setting's check, which
// can take up to a second. f hands what it found back with fyne.Do.
//
// A variable so tests can run f in place. Fyne's test driver runs fyne.Do
// on whichever goroutine calls it, not on one of its own as the real
// driver does, so a real goroutine there would race the test.
var background = func(f func()) { go f() }

// ctrlHeld reports whether Ctrl is down right now: see shiftHeld.
func ctrlHeld() bool { return held(fyne.KeyModifierControl) }

func held(m fyne.KeyModifier) bool {
	d, ok := fyne.CurrentApp().Driver().(fynedesktop.Driver)
	return ok && d.CurrentKeyModifiers()&m != 0
}

// row is one line of the list: a number (Windows tab), a mark, the title,
// and on the right a subtitle or badges. Or, on the System tab, the name of
// the section below it: a header.
//
// It handles its own taps so that a click activates the row, the way Enter
// does. Leaving clicks to the List does not work for two reasons: List.Select
// ignores a click on the row that is already selected (and row 0 always is),
// and a click on a list item moves keyboard focus off the search box.
type row struct {
	widget.BaseWidget
	num     *canvas.Text      // 1-9 on the Windows tab: Ctrl+N picks the row
	mark    *canvas.Text      // ★ pinned, › command, ! asks twice; blank for the rest
	tile    *canvas.Rectangle // a window's app: a coloured square, until icons
	initial *canvas.Text
	title   *widget.RichText // rich: the name, then the detail lighter
	sub     *widget.RichText // the subtitle, kept and refilled: rows are refilled at every key
	right   *fyne.Container  // the subtitle, or a window's badges
	left    *fyne.Container  // the number and the mark
	box     *fyne.Container
	onTap   func()
	shows   rowKey // what the row shows now: set skips a refill that changes nothing
}

// rowKey is everything about an item that changes how its row looks.
type rowKey struct {
	number, title, detail, subtitle string
	kind                            launcher.Kind
	pinned, urgent, current, folder bool
	confirm                         bool
	count                           int
	state                           string
	stateOn, setting                bool
}

func newRow() *row {
	r := &row{
		num:     canvas.NewText("", color.Black),
		mark:    canvas.NewText("", color.Black),
		tile:    canvas.NewRectangle(color.Transparent),
		initial: canvas.NewText("", color.White),
		title:   widget.NewRichText(),
		sub:     widget.NewRichText(),
		right:   container.NewHBox(),
	}
	r.num.TextSize = theme.TextSize() * 0.8
	r.num.TextStyle = fyne.TextStyle{Monospace: true}
	r.num.Alignment = fyne.TextAlignTrailing
	r.mark.Alignment = fyne.TextAlignCenter
	r.tile.CornerRadius = 5
	r.initial.Alignment = fyne.TextAlignCenter
	r.initial.TextStyle = fyne.TextStyle{Bold: true}
	r.initial.TextSize = theme.TextSize() * 0.85
	r.title.Truncation = fyne.TextTruncateEllipsis // a long name gives way, not the badges
	tileSize := theme.TextSize() * 1.7
	// The mark and the tile share one column, the same width on every row,
	// so titles line up whether or not they carry one.
	markColumn := container.New(fixedWidth(2*theme.TextSize()),
		r.mark,
		container.NewCenter(container.NewGridWrap(fyne.NewSize(tileSize, tileSize), container.NewStack(r.tile, container.NewCenter(r.initial)))))
	r.left = container.NewHBox(container.New(fixedWidth(theme.TextSize()), r.num), markColumn)
	r.box = container.NewBorder(nil, nil, r.left, r.right, r.title)
	r.ExtendBaseWidget(r)
	return r
}

// set fills the row in; number is "" or "1"-"9". A container lays itself out
// from its children's sizes when it is laid out, not when a label's text
// changes, so it is refreshed here; without that, a recycled row keeps the
// layout of its previous text and the right-hand side is cut off.
//
// A row that already shows item is left alone. Refilling one is far from
// free: Fyne lays its text out again (shaping it, to find where to cut it
// short with "…"), and the list refills every visible row at every key
// and every move of the selection, when most of them have not changed.
func (r *row) set(item launcher.Item, number string) {
	key := rowKey{number, item.Title, item.Detail, item.Subtitle, item.Kind,
		item.Pinned, item.Urgent, item.Current, item.Folder != "", item.Confirm != "", item.Count,
		item.State, item.StateOn, item.Check != nil}
	if key == r.shows {
		return
	}
	r.shows = key
	muted := theme.Color(theme.ColorNamePlaceHolder)
	r.num.Text, r.num.Color = number, muted
	r.num.Refresh()

	r.mark.Text, r.mark.Color = mark(item)
	r.mark.Refresh()
	r.tile.FillColor, r.initial.Text = color.Transparent, ""
	if item.Kind == launcher.KindWindow {
		r.tile.FillColor, r.initial.Text = tileColor(item.Title), initial(item.Title)
	}
	r.tile.Refresh()
	r.initial.Refresh()

	// The right-hand side first: what is left of the row is the title's.
	r.right.Objects = nil
	if item.Kind == launcher.KindHeader {
		// A label for the rows below, not a row: small, dim, nothing else.
		r.title.Segments = []widget.RichTextSegment{&widget.TextSegment{Text: item.Title, Style: headerStyle}}
		r.title.Truncation = fyne.TextTruncateOff
		r.title.Refresh()
		r.right.Refresh()
		r.box.Refresh()
		return
	}
	switch {
	case item.Kind == launcher.KindWindow:
		if item.Urgent {
			accent := theme.Color(theme.ColorNamePrimary)
			r.right.Add(badge("needs you", accent, contrast(accent), true))
		}
		if item.Current {
			t := canvas.NewText("current", muted)
			t.TextStyle = fyne.TextStyle{Italic: true}
			t.TextSize = theme.TextSize() * 0.85
			r.right.Add(container.NewCenter(t))
		}
		r.right.Add(badge(item.Subtitle, theme.Color(theme.ColorNameInputBackground), muted, false))
	case item.State != "":
		// A setting's state: filled with the accent when it is on, so the
		// settings that are on stand out down the list.
		bg, fg := theme.Color(theme.ColorNameInputBackground), muted
		if item.StateOn {
			bg = theme.Color(theme.ColorNamePrimary)
			fg = contrast(bg)
		}
		r.right.Add(badge(item.State, bg, fg, true))
	default:
		r.sub.Segments = []widget.RichTextSegment{&widget.TextSegment{Text: subtitle(item), Style: dimStyle}}
		r.sub.Refresh()
		r.right.Add(r.sub)
	}

	style := widget.RichTextStyleInline
	if item.Kind == launcher.KindWindow {
		style = widget.RichTextStyleStrong // the app is what you look for; the title second
	}
	detail := ""
	r.title.Segments = []widget.RichTextSegment{&widget.TextSegment{Text: item.Title, Style: style}}
	if item.Detail != "" {
		detail = "  " + item.Detail
		r.title.Segments = append(r.title.Segments, &widget.TextSegment{Text: detail, Style: dimStyle})
	}
	// A long name gives way, not the badges: cut short with "…". But only
	// when it has to: Fyne works out where to cut by shaping the text
	// afresh each time, the slowest part of refilling a row, while
	// measuring it, to see that it fits, comes from Fyne's cache.
	r.title.Truncation = fyne.TextTruncateEllipsis
	if r.fits(item.Title, style.TextStyle, detail) {
		r.title.Truncation = fyne.TextTruncateOff
	}
	r.title.Refresh()

	r.right.Refresh()
	r.box.Refresh()
}

// badge is a small rounded label: a window's workspace, "needs you", or a
// setting's state.
func badge(text string, bg, fg color.Color, bold bool) fyne.CanvasObject {
	t := canvas.NewText(text, fg)
	t.TextSize = theme.TextSize() * 0.8
	t.TextStyle = fyne.TextStyle{Bold: bold, Monospace: !bold}
	t.Alignment = fyne.TextAlignCenter
	rect := canvas.NewRectangle(bg)
	rect.CornerRadius = 4
	if bold {
		rect.CornerRadius = 9
	}
	pad := theme.Padding()
	inner := container.New(layout.NewCustomPaddedLayout(pad/2, pad/2, pad*1.5, pad*1.5), t)
	return container.NewCenter(container.NewStack(rect, inner))
}

// tileColor picks a window's tile colour from its app's name, so one app keeps
// one colour. Deep enough that the white initial on it stays readable.
func tileColor(app string) color.Color {
	palette := []color.NRGBA{
		{0x1b, 0x5f, 0x8c, 0xff}, {0xc2, 0x41, 0x0c, 0xff}, {0xa1, 0x62, 0x07, 0xff},
		{0x1d, 0x6f, 0xb8, 0xff}, {0x9f, 0x12, 0x39, 0xff}, {0x15, 0x80, 0x3d, 0xff},
		{0x7c, 0x3a, 0xed, 0xff}, {0x0e, 0x74, 0x90, 0xff},
	}
	var h uint32
	for _, c := range strings.ToLower(app) {
		h = h*31 + uint32(c)
	}
	return palette[h%uint32(len(palette))]
}

// initial is the first letter of name, upper case.
func initial(name string) string {
	for _, c := range name {
		return strings.ToUpper(string(c))
	}
	return ""
}

// fits reports whether the title and detail fit beside the right-hand side
// as it is now, with a letter to spare. Before the row has been laid out it
// has no width, and nothing fits.
func (r *row) fits(title string, style fyne.TextStyle, detail string) bool {
	w := r.Size().Width
	if w <= 0 {
		return false
	}
	size := theme.TextSize()
	room := w - r.left.MinSize().Width - r.right.MinSize().Width - 2*theme.Padding() - 2*theme.InnerPadding()
	need := fyne.MeasureText(title, size, style).Width + size
	if detail != "" {
		need += fyne.MeasureText(detail, size, fyne.TextStyle{}).Width
	}
	return need <= room
}

// Resize lets a narrower row cut its title short again: whether it fits
// was worked out for the old width.
func (r *row) Resize(size fyne.Size) {
	if size.Width < r.Size().Width && r.title.Truncation == fyne.TextTruncateOff {
		r.title.Truncation = fyne.TextTruncateEllipsis
		r.title.Refresh()
	}
	if size.Width != r.Size().Width {
		r.shows = rowKey{} // refill at the next set, to decide again
	}
	r.BaseWidget.Resize(size)
}

func (r *row) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(r.box)
}

func (r *row) Tapped(*fyne.PointEvent) {
	if r.onTap != nil {
		r.onTap()
	}
}

// fixedWidth lays its objects out on top of each other, all exactly this
// wide and as tall as the tallest wants.
type fixedWidth float32

func (f fixedWidth) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var h float32
	for _, o := range objects {
		h = max(h, o.MinSize().Height)
	}
	return fyne.NewSize(float32(f), h)
}

func (f fixedWidth) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(size)
	}
}

// Result is how the launcher was left, for main to tidy up after it: put a
// fullscreen game back into fullscreen, unless that would hide what you
// went for.
type Result struct {
	// Here is true when what you chose shows on the workspace apptray opened
	// on: a window brought here, an app started, a command run.
	Here bool
	// Window and Workspace are the window switched to, if you switched to
	// one (Enter on a window, Ctrl+G). Zero when you didn't.
	Window    int64
	Workspace string
}

// RestoreFullscreen reports whether game, the fullscreen window apptray
// took out of fullscreen to show itself, should go back to fullscreen now
// that apptray has closed. Yes when you closed apptray (Esc, clicking away,
// the key again), went back to the game, or switched to another workspace,
// where the game waits fullscreen for you. No when what you chose is on the
// game's workspace: fullscreen would cover it. Press $mod+f there yourself.
func (r Result) RestoreFullscreen(game wm.Window) bool {
	switch {
	case r.Here:
		return false
	case r.Window == 0, r.Window == game.ID:
		return true
	}
	return r.Workspace != game.Workspace
}

// visibleRows is how many rows the window is sized to show.
const visibleRows = 9

// Launcher is the GUI toolkit started and the window made, not yet shown.
type Launcher struct {
	app    fyne.App
	window fyne.Window
	// OnShown, if set, runs once the window is up and has the keyboard.
	OnShown func()
}

// New starts the GUI toolkit and makes the window, hidden. This is most of
// what it costs to open a window (connecting to the X server, reading the
// monitors and the keyboard map), and none of it needs the apps or the open
// windows, so main does it while those are still being read.
//
// It must run on the main goroutine, as must Run.
func New(th config.Theme) *Launcher {
	a := app.New()
	a.Settings().SetTheme(newTheme(th))
	// The title becomes the window's X11 class too (see wm.Self), which the
	// i3 rule matches on: keep it wm.Self.
	return &Launcher{app: a, window: a.NewWindow(wm.Self)}
}

// Run shows the launcher in mode, a -mode value that launcher.ParseMode
// accepts, and blocks until it is closed. requests carries the -mode of
// each apptray started while this one is open (see view.request); a nil
// channel never delivers. It returns how the launcher was left.
func (l *Launcher) Run(m launcher.Model, mode string, requests <-chan string) Result {
	a, w := l.app, l.window
	startTab, startQuery, _ := launcher.ParseMode(mode)
	v := build(w, m, startTab, startQuery)
	if k, ok := launcher.ModeFocus(mode); ok {
		v.focus(k)
	}
	shown := false
	a.Lifecycle().SetOnEnteredForeground(func() {
		if !shown {
			if l.OnShown != nil {
				l.OnShown()
			}
			if action.AnySetting(m.Actions) {
				// Asked once the window is up, all at once and in the
				// background, so a slow check never holds the window back.
				// The states fill in when they come; one that never does
				// leaves its row showing no state.
				background(func() {
					states := action.CheckAll(m.Actions, launcher.CheckTimeout)
					fyne.Do(func() { v.setStates(states) })
				})
			}
		}
		shown = true
	})
	if m.Config.CloseOnUnfocus {
		// Clicking or switching away closes the launcher, as rofi does:
		// the moment you look elsewhere you have changed your mind.
		a.Lifecycle().SetOnExitedForeground(w.Close)
	}
	go func() {
		for mode := range requests {
			fyne.Do(func() { v.request(mode) }) // Fyne's widgets belong to its own goroutine
		}
	}()
	w.Resize(fyne.NewSize(600, v.heightFor(visibleRows)))
	w.CenterOnScreen()
	w.ShowAndRun()
	return *v.result
}

// view is what build makes: the parts Run and the demo need afterwards.
type view struct {
	input   *searchEntry // holds the focus and receives every key
	list    *widget.List
	crumb   *widget.RichText // where you are, the row count, and any message
	hint    *widget.RichText // the key reminder under the list
	content fyne.CanvasObject
	// request handles another apptray key pressed while this one is open:
	// it switches to that -mode, or closes if it shows that mode already.
	request func(mode string)
	// focus selects the first row of a kind: Lock screen, for -mode power.
	focus func(launcher.Kind)
	// setStates shows what the settings' checks said, by name.
	setStates func(map[string]action.State)
	result    *Result // how it was left, filled in as it closes
}

// heightFor is the window height that shows exactly n rows: never a row cut
// in half at the bottom edge, which makes a list look broken.
func (v view) heightFor(n int) float32 {
	// The window pads its content on every side; MinSize does not count that.
	chrome := v.content.MinSize().Height - v.list.MinSize().Height + 2*theme.Padding()
	pitch := newRow().MinSize().Height + theme.Padding() // the list puts padding between rows
	return chrome + float32(n)*pitch - theme.Padding()
}

// build puts the launcher into w. It is separate from Run so the window can be
// built without being shown: the README demo (demo_test.go) drives it with
// Fyne's test driver and records what it draws.
//
// startTab and startQuery are where it opens: -mode windows, or -mode run
// (Search with ">" typed).
func build(w fyne.Window, m launcher.Model, startTab launcher.Tab, startQuery string) view {
	m = m.Prepared() // rows are rebuilt at every key: work out what can be once
	m.States = maps.Clone(m.States)
	if m.States == nil {
		m.States = map[string]action.State{} // filled in as checks answer
	}
	cfg, st := m.Config, m.Store
	// The whole window is derived from these. Every key handler changes one
	// of them and then calls refresh.
	tab := startTab
	open := ""  // group drilled into in Browse, "" when not
	query := "" // the entry's text
	var rows []launcher.Item
	selected := 0
	listSelected := -1         // the row the List itself has selected; -1 none
	var tagging *launcher.Item // the app being tagged; nil when not tagging
	confirm := -1              // a careful window's row, after one Shift+Delete
	confirmRun := -1           // a row that asks twice (Reboot), after one Enter
	running := false           // a setting or power action is being waited on
	status := ""               // a one-off message: "Pinned Firefox", an error
	result := &Result{}        // how the launcher was left, for Run to return
	// What went wrong while starting up, shown once the window is built (see
	// the end of build). The details went to stderr, which nobody sees when
	// i3 starts apptray, so the window says it too: a startup problem in
	// full, the config's as a count, since there can be many.
	notes := slices.Clone(m.Warnings)
	if n := len(cfg.Warnings); n > 0 {
		notes = append(notes, fmt.Sprintf("%d problem(s) in apptray.conf: run apptray in a terminal to see", n))
	}

	// Declared ahead of their values because the closures below refer to
	// each other: a row's tap calls activate, activate refreshes the list.
	var (
		list       *widget.List
		activate   func(inTerminal bool)
		updateHint func()
		buttons    []*tabButton
	)
	input := newSearchEntry()
	breadcrumb := widget.NewRichText()     // rich, so the count can be lighter
	var crumbOnly []widget.RichTextSegment // the breadcrumb without the status
	breadcrumb.Truncation = fyne.TextTruncateEllipsis
	hint := widget.NewRichText() // the key reminder, in the same lighter text as the counts
	// Cut short rather than widening the window: it can end in a command
	// of any length.
	hint.Truncation = fyne.TextTruncateEllipsis
	hintShows := ""
	// setHint shows text, then command, if any, in monospace: what Enter
	// will run.
	setHint := func(text, command string) {
		if text+"\x00"+command == hintShows {
			return // it is set at every move: refill only on a change
		}
		hintShows = text + "\x00" + command
		hint.Segments = []widget.RichTextSegment{&widget.TextSegment{Text: text, Style: dimStyle}}
		if command != "" {
			hint.Segments = append(hint.Segments, &widget.TextSegment{Text: command, Style: codeStyle})
		}
		hint.Refresh()
	}
	empty := widget.NewRichText() // shown over the list when it has no rows

	list = widget.NewList(
		func() int { return len(rows) },
		func() fyne.CanvasObject { return newRow() },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			r := o.(*row)
			number := ""
			if tab == launcher.TabWindows && tagging == nil && i < 9 {
				number = strconv.Itoa(i + 1)
			}
			r.set(rows[i], number)
			// Rows are recycled as the list scrolls, so the tap handler is
			// rebound to this index every time the row is filled in.
			r.onTap = func() {
				if i < len(rows) && rows[i].Kind == launcher.KindHeader {
					w.Canvas().Focus(input) // a header is not a thing to act on
					return
				}
				selected = i
				list.Select(i)
				w.Canvas().Focus(input) // keep typing working after a click
				activate(false)
			}
		},
	)
	list.OnSelected = func(i widget.ListItemID) {
		if i < len(rows) && rows[i].Kind == launcher.KindHeader && selected != i {
			list.Select(selected) // a header cannot be selected: stay put
			return
		}
		selected, listSelected = i, i
		// A click on the list gives it the keyboard focus, and a focused list
		// keeps every key, Esc included, from the search box. Take it back.
		w.Canvas().Focus(input)
		updateHint()
	}

	// The one place the list is rebuilt. Every handler below ends here.
	refresh := func() {
		if tagging != nil {
			rows = m.TagRows(tagging.ID, query)
		} else {
			rows = m.Rows(tab, open, query)
		}
		// Back to the first row you can act on (a header cannot be
		// selected), with one refill of the list, not three: Select refills
		// it itself (and scrolls), but does nothing at all for the row
		// already selected, so that case refills here.
		selected = firstSelectable(rows)
		confirm, confirmRun = -1, -1
		if len(rows) > 0 && listSelected != selected {
			if selected > 0 {
				list.ScrollToTop() // so the header above it shows too
			}
			list.Select(selected)
		} else {
			list.ScrollToTop()
			list.Refresh()
		}
		if len(rows) > 0 {
			empty.Hide()
		} else {
			empty.Segments = []widget.RichTextSegment{&widget.TextSegment{Text: m.Empty(tab, open, query), Style: dimStyle}}
			empty.Refresh()
			empty.Show()
		}

		// The breadcrumb: where you are, then how many rows, in lighter text.
		segments := []widget.RichTextSegment{
			&widget.TextSegment{Text: crumb(tab, open, query), Style: widget.RichTextStyleInline},
			&widget.TextSegment{Text: fmt.Sprintf(" (%d)", len(rows)), Style: dimStyle},
		}
		input.SetPlaceHolder(placeholder(tab, open, len(m.Actions) > 0))
		if tagging != nil {
			segments = []widget.RichTextSegment{&widget.TextSegment{
				Text:  fmt.Sprintf("Tag %s: pick a group or type a new one", tagging.Title),
				Style: widget.RichTextStyleInline,
			}}
			input.SetPlaceHolder("Group name...")
		}
		updateHint()
		crumbOnly = slices.Clip(segments)
		if status != "" {
			segments = append(segments,
				&widget.TextSegment{Text: "  ·  ", Style: dimStyle},
				&widget.TextSegment{Text: status, Style: widget.RichTextStyleInline})
		}
		breadcrumb.Segments = segments
		breadcrumb.Refresh()

		for i, b := range buttons {
			b.set(launcher.TabNames[i], launcher.Tab(i) == tab)
		}
	}

	// setQuery puts q in the search box with the cursor after it, so typing
	// carries on from there, and refreshes. SetText leaves the cursor where it
	// was, and fires OnChanged (which refreshes) only if the text changed.
	setQuery := func(q string) {
		if input.Text == q {
			refresh()
		} else {
			input.SetText(q)
		}
		input.CursorColumn = len([]rune(q))
		input.Refresh()
	}

	// selectID moves the selection to the app id, if it is in the list.
	// Pinning reorders the list; the selection should follow the app.
	selectID := func(id string) {
		for i, r := range rows {
			if r.ID == id {
				selected = i
				list.Select(i)
				return
			}
		}
	}

	// current is the selected row, or false when the list is empty.
	current := func() (launcher.Item, bool) {
		if selected < 0 || selected >= len(rows) || rows[selected].Kind == launcher.KindHeader {
			return launcher.Item{}, false
		}
		return rows[selected], true
	}

	// The key reminder under the list: for the tab, or for the row, when
	// what Enter does depends on it. A command of your own shows what it
	// runs, as a power action does on its row; a setting has its state
	// there instead.
	updateHint = func() {
		item, _ := current()
		switch {
		case tagging != nil:
			setHint("Enter add / remove · Esc cancel", "")
		case item.Kind == launcher.KindAction && item.Check != nil:
			setHint("Enter run · Shift+Enter run and stay open · ", item.Command)
		case item.Kind == launcher.KindAction:
			setHint("Enter run · ", item.Command)
		case tab == launcher.TabSearch && launcher.IsCommand(query):
			setHint("Enter run · Shift+Enter in a terminal · Esc close", "")
		case tab == launcher.TabWindows:
			next := "Down next"
			if startTab == launcher.TabWindows {
				next = "Tab next"
			}
			urgent := ""
			for _, win := range m.Windows { // all of them: Ctrl+G works whatever the filter shows
				if win.Urgent {
					urgent = " · Ctrl+G needs you"
					break
				}
			}
			setHint("Enter switch · Ctrl+Enter bring here · "+next+urgent+" · Shift+Del close", "") // the row numbers show Ctrl+1–9
		case tab == launcher.TabSystem:
			setHint("Enter run · log out, reboot and shut down ask twice · Esc close", "")
		default:
			setHint(fmt.Sprintf("Enter open · %s pin · %s tag · > run a command · Tab next tab", cfg.Keys.Pin, cfg.Keys.Tag), "")
		}
	}

	// showStatus puts status back in the breadcrumb, after where you are,
	// without rebuilding the list.
	showStatus := func() {
		segments := crumbOnly
		if status != "" {
			segments = append(slices.Clip(crumbOnly),
				&widget.TextSegment{Text: "  ·  ", Style: dimStyle},
				&widget.TextSegment{Text: status, Style: widget.RichTextStyleInline})
		}
		breadcrumb.Segments = segments
		breadcrumb.Refresh()
	}

	// stopTagging puts the search box back to searching.
	stopTagging := func() {
		tagging = nil
		setQuery("")
	}

	// setTab wraps in both directions. The query survives the switch on
	// purpose: tabbing from Search to Windows narrows the same search. A
	// command does not, as it means nothing outside Search; nor does a group
	// name being typed for a tag. The open group is left behind too.
	setTab := func(t launcher.Tab) {
		wasTagging := tagging != nil
		tagging = nil
		n := launcher.TabCount()
		tab = launcher.Tab(((int(t) % n) + n) % n)
		open = ""
		status = ""
		if wasTagging || launcher.IsCommand(query) {
			setQuery("")
		} else {
			refresh()
		}
		w.Canvas().Focus(input) // a button tap steals focus; take it back
	}

	move := func(delta int) {
		if len(rows) == 0 {
			return
		}
		i := landing(rows, selected, delta)
		selected = i
		if confirm >= 0 || confirmRun >= 0 {
			// The question ("Enter again to reboot") was about the row
			// just left: take it off the screen as well as forgetting it.
			confirm, confirmRun = -1, -1
			status = ""
			breadcrumb.Segments = crumbOnly
			breadcrumb.Refresh()
		}
		list.Select(i)
		updateHint()
	}

	// refreshKeep refreshes but keeps the selection where it was, or as near
	// as the list now allows: for a status message, or after closing a row.
	// refresh selects the first row you can act on, not always row 0, so
	// the move is from there.
	refreshKeep := func() {
		keep := selected
		refresh()
		move(keep - selected)
	}

	// setStates shows what settings' checks said. A state never changes
	// which rows match or their order, only what they show, so the rows are
	// redrawn where they are: the selection stays, and so does a question
	// waiting for its second Enter.
	setStates := func(states map[string]action.State) {
		maps.Copy(m.States, states)
		if tagging != nil || !slices.ContainsFunc(rows, func(r launcher.Item) bool { return r.Check != nil }) {
			return // no setting on screen: nothing to redraw
		}
		rows = m.Rows(tab, open, query)
		list.Refresh()
	}

	// recheck asks a setting its state again, in the background, after
	// Shift+Enter ran it, then shows the answer on its row and, unless you
	// have done something else since, in the breadcrumb: "Night light is
	// off".
	recheck := func(item launcher.Item) {
		check, name, ran := item.Check, item.Title, status
		background(func() {
			state := check()
			fyne.Do(func() {
				setStates(map[string]action.State{name: state})
				if status != ran {
					return
				}
				for _, r := range rows {
					if r.Kind == launcher.KindAction && r.Title == name && r.State != "" {
						status = name + " is " + strings.ToLower(r.State)
						showStatus()
						return
					}
				}
			})
		})
	}

	// Enter asks two questions, in order: do you have a Folder? then do you
	// have a Run? The row answers; the window never asks what kind it is.
	// Shift+Enter (inTerminal) asks a third first: do you have a Terminal?
	// Rows without one, such as apps, just do what Enter does. Except a
	// setting (a row with a Check): Shift+Enter runs it and keeps the window
	// open, to see it change or to change another.
	activate = func(inTerminal bool) {
		item, ok := current()
		if !ok || running {
			return // nothing to act on, or one thing at a time
		}
		if tagging != nil {
			// Tag rows carry their own Run, which toggles the tag. A row
			// without one ("already in") has nothing to do.
			if item.Run == nil {
				return
			}
			app := tagging.Title
			err := item.Run()
			stopTagging() // first: clearing the box clears the status line too
			status = "Tags saved for " + app
			if err != nil {
				status = "Could not save: " + err.Error()
			}
			refresh()
			return
		}
		switch {
		case item.Folder != "":
			open = item.Folder
			setQuery("") // the query picked the group; inside it, start fresh
		case item.Run != nil:
			// Reboot and the like: the first Enter only says what the
			// second will do. Moving, typing or another tab forgets it.
			if item.Confirm != "" && confirmRun != selected {
				status = item.Confirm
				refreshKeep()
				confirmRun = selected
				return
			}
			run := item.Run
			if inTerminal && item.Terminal != nil {
				run = item.Terminal
			}
			stay := inTerminal && item.Check != nil
			// Out of sight first: a command of your own that is not a
			// setting is often a screenshot tool, which would capture
			// apptray, and a power action may lock the screen with apptray
			// still on it. If it fails, the window comes back to say why.
			plain := item.Kind == launcher.KindAction && item.Check == nil
			hide := plain || item.Kind == launcher.KindPower
			// A setting and a power action are waited on, up to two seconds,
			// to catch one that fails at once. The wait is off the UI's
			// goroutine, so the window keeps drawing and says what it is
			// doing, rather than freezing.
			slow := item.Check != nil || item.Kind == launcher.KindPower
			finish := func(err error) {
				if err != nil {
					// Stay open and say why. Started from an i3 binding, stderr
					// goes nowhere anyone will look, so the window says it too.
					log.Printf("apptray: %v", err)
					if hide {
						w.Show()
					}
					status = "Could not start: " + err.Error()
					if item.Kind == launcher.KindAction || item.Kind == launcher.KindPower {
						status = sentence(err.Error()) // it names what failed: "Night light failed: ..."
					}
					refreshKeep()
					return
				}
				if stay {
					status = "Ran " + item.Title // until its state is known again
					refreshKeep()
					recheck(item)
					return
				}
				switch item.Kind {
				case launcher.KindWindow:
					result.Window, result.Workspace = item.Window, item.Workspace
				case launcher.KindPower, launcher.KindAction:
					// Nothing opens here: a fullscreen game goes back to
					// fullscreen, for when you unlock or wake up, or once the
					// night light is on.
				default:
					result.Here = true // an app or a command: it opens where you are
				}
				w.Close() // the launcher's job is done; get out of the way
			}
			if hide {
				w.Hide()
			}
			if !slow {
				finish(run())
				return
			}
			running = true
			if !hide {
				status = "Running " + item.Title + "…"
				showStatus()
			}
			background(func() {
				err := run()
				fyne.Do(func() {
					running = false
					finish(err)
				})
			})
		}
	}

	// The pin key: pin or unpin the selected app.
	togglePin := func() {
		item, ok := current()
		if !ok || tagging != nil {
			return
		}
		if item.ID == "" {
			status = "Only apps can be pinned"
			refresh()
			return
		}
		pinned, err := st.TogglePin(item.ID)
		switch {
		case err != nil:
			status = "Could not save: " + err.Error()
		case pinned:
			status = "Pinned " + item.Title
		default:
			status = "Unpinned " + item.Title
		}
		refresh()
		selectID(item.ID)
	}

	// Shift+Delete: close the selected window. A careful one (a game, where
	// closing loses progress) takes a second press.
	closeWindow := func() {
		item, ok := current()
		if !ok || tagging != nil {
			return
		}
		if item.Close == nil {
			status = "Only windows can be closed"
			refreshKeep()
			return
		}
		if item.Careful && confirm != selected {
			status = "Shift+Delete again to close " + item.Title + ": unsaved progress is lost"
			refreshKeep()
			confirm = selected
			return
		}
		if err := item.Close(); err != nil {
			status = "Could not close: " + err.Error()
			refreshKeep()
			return
		}
		m.Windows = slices.DeleteFunc(slices.Clone(m.Windows), func(w wm.Window) bool { return w.ID == item.Window })
		status = "Closed " + item.Title
		refreshKeep()
	}

	// Ctrl+Enter: bring the selected window here, onto the workspace you
	// opened apptray on, instead of going to it.
	bringHere := func() {
		item, ok := current()
		if !ok || tagging != nil {
			return
		}
		if item.Bring == nil {
			activate(false) // not a window: Ctrl+Enter is just Enter
			return
		}
		if err := item.Bring(); err != nil {
			log.Printf("apptray: %v", err)
			status = "Could not move: " + err.Error()
			refreshKeep()
			return
		}
		result.Here = true
		w.Close()
	}

	// Ctrl+G: switch to the window that wants your attention.
	urgent := func() {
		for _, r := range m.Rows(launcher.TabWindows, "", "") {
			if r.Urgent {
				if err := r.Run(); err != nil {
					status = "Could not switch: " + err.Error()
					refresh()
					return
				}
				result.Window, result.Workspace = r.Window, r.Workspace
				w.Close()
				return
			}
		}
		status = "Nothing needs you right now"
		refreshKeep()
	}

	// The tag key: the search box becomes a group picker for the selected app.
	startTagging := func() {
		item, ok := current()
		if !ok || tagging != nil {
			return
		}
		if item.ID == "" {
			status = "Only apps can be tagged"
			refresh()
			return
		}
		tagging = &item
		status = ""
		setQuery("")
	}

	// Esc closes, in one press, as in rofi and dmenu: it is the key you hit
	// the moment you change your mind, so it must never need a second go.
	// The one exception is tagging, a mode you chose to enter: Esc leaves it.
	// Hide first: it takes the window off screen at once, before Fyne tears
	// it down.
	escape := func() {
		if tagging != nil {
			stopTagging()
			return
		}
		w.Hide()
		w.Close()
	}

	input.onKey = func(key *fyne.KeyEvent) bool {
		switch key.Name {
		case fyne.KeyEscape:
			escape()
		case fyne.KeyBackspace:
			// With nothing left to delete, Backspace steps out of the group
			// you are in, like going up a folder.
			if query != "" || open == "" || tagging != nil {
				return false
			}
			open = ""
			refresh()
		case fyne.KeyReturn, fyne.KeyEnter:
			if ctrlHeld() {
				bringHere()
			} else {
				activate(shiftHeld())
			}
		case fyne.KeyDown:
			move(1)
		case fyne.KeyUp:
			move(-1)
		case fyne.KeyPageDown:
			move(visibleRows - 1)
		case fyne.KeyPageUp:
			move(-(visibleRows - 1))
		case fyne.KeyDelete:
			if !shiftHeld() {
				return false // Delete edits the search text
			}
			closeWindow()
		case fyne.KeyTab:
			// Opened as a window switcher ($mod+Tab), Tab moves down the
			// list, as Alt-Tab does; elsewhere it moves between tabs.
			if startTab == launcher.TabWindows && tab == launcher.TabWindows {
				if shiftHeld() {
					move(-1)
				} else {
					move(1)
				}
				return true
			}
			if shiftHeld() {
				setTab(tab - 1)
			} else {
				setTab(tab + 1)
			}
		case fyne.KeyLeft, fyne.KeyRight:
			// These move the text cursor, so they are only tab switchers
			// while there is no text to move through.
			if query != "" {
				return false
			}
			if key.Name == fyne.KeyLeft {
				setTab(tab - 1)
			} else {
				setTab(tab + 1)
			}
		default:
			return false
		}
		return true
	}
	input.onShortcut = func(s *fynedesktop.CustomShortcut) bool {
		// Your bindings first: if you bind pin to Ctrl+P, as it once was,
		// Ctrl+P pins rather than moving up.
		switch {
		case pressed(s, cfg.Keys.Pin): // checked first: if both share a key, it pins
			togglePin()
		case pressed(s, cfg.Keys.Tag):
			startTagging()
		case s.Modifier == fyne.KeyModifierControl && (s.KeyName == fyne.KeyN || s.KeyName == fyne.KeyJ):
			move(1) // as in rofi, fzf and Emacs
		case s.Modifier == fyne.KeyModifierControl && (s.KeyName == fyne.KeyP || s.KeyName == fyne.KeyK):
			move(-1)
		// Depending on the driver, Ctrl+Enter arrives here or at onKey;
		// both lead to bringHere.
		case s.Modifier == fyne.KeyModifierControl && (s.KeyName == fyne.KeyReturn || s.KeyName == fyne.KeyEnter):
			bringHere()
		case s.Modifier == fyne.KeyModifierControl && s.KeyName == fyne.KeyU:
			setQuery("") // clear the search box, as in a shell
		// Ctrl, not Alt: many i3 setups make Alt the $mod key, and i3 takes
		// $mod+1-9 (workspaces) before apptray would ever see them.
		case s.Modifier == fyne.KeyModifierControl && s.KeyName == fyne.KeyG:
			urgent() // "go to what needs you"
		case s.Modifier == fyne.KeyModifierControl && tab == launcher.TabWindows && s.KeyName >= fyne.Key1 && s.KeyName <= fyne.Key9:
			// Ctrl+N: the row numbered N.
			if n := int(s.KeyName[0] - '1'); n < len(rows) {
				selected = n
				list.Select(n)
				activate(false)
			}
		default:
			return false
		}
		return true
	}
	input.OnChanged = func(s string) {
		query = s
		status = "" // a message is about what you just did; typing moves on
		refresh()
	}

	cells := make([]fyne.CanvasObject, launcher.TabCount())
	buttons = make([]*tabButton, launcher.TabCount())
	for i := range launcher.TabNames {
		b := newTabButton(func() { setTab(launcher.Tab(i)) }) // label set by refresh
		buttons[i] = b
		cells[i] = b
	}
	strip := container.NewGridWithColumns(launcher.TabCount(), cells...)

	// Input on top, list fills the rest: this is the rofi layout. cfg.TabsAt
	// only decides which edge the strip is glued to.
	header := container.NewVBox(input, breadcrumb)
	body := container.NewStack(list, container.NewCenter(empty))
	content := container.NewBorder(header, container.NewVBox(hint, strip), nil, nil, body)
	if cfg.TabsAt == config.TabsTop {
		content = container.NewBorder(container.NewVBox(strip, header), hint, nil, nil, body)
	}

	w.SetContent(content)
	w.Canvas().Focus(input) // start typing immediately

	// Esc also works when focus has moved off the entry (e.g. onto the list).
	w.Canvas().SetOnTypedKey(func(key *fyne.KeyEvent) {
		if key.Name == fyne.KeyEscape {
			escape()
		}
	})

	// focus selects the first row of kind k, if there is one.
	focus := func(k launcher.Kind) {
		for i, r := range rows {
			if r.Kind == k {
				selected = i
				list.Select(i)
				updateHint()
				return
			}
		}
	}

	// Another apptray key while this one is open. $mod+Tab over Search goes
	// to Windows; $mod+d over Search closes, so one key opens and closes.
	// A mode counts as shown when the tab matches and so does whether a
	// command is typed: Search with ">" is the run mode, not search.
	request := func(mode string) {
		t, q, ok := launcher.ParseMode(mode)
		if !ok || (tab == t && launcher.IsCommand(query) == launcher.IsCommand(q)) {
			w.Hide()
			w.Close()
			return
		}
		startTab = t // so Tab behaves as if opened in this mode: down the list in Windows
		setTab(t)    // also stops tagging, and drops a command or a group
		if q != "" {
			setQuery(q)
		}
		if k, ok := launcher.ModeFocus(mode); ok {
			focus(k)
		}
		w.RequestFocus()
	}

	setQuery(startQuery)
	// After the query: typing it (">" for -mode run) clears any status.
	if len(notes) > 0 {
		status = strings.Join(notes, " · ")
		showStatus()
	}
	return view{input: input, list: list, crumb: breadcrumb, hint: hint, content: content, request: request,
		focus: focus, setStates: setStates, result: result}
}

// firstSelectable is the first row that is not a header, or 0.
func firstSelectable(rows []launcher.Item) int {
	for i, r := range rows {
		if r.Kind != launcher.KindHeader {
			return i
		}
	}
	return 0
}

// landing is where a move of delta rows from from ends: that row, kept
// inside the list, and moved on past a header in the direction of travel,
// or back the other way at either end, since a header cannot be selected.
func landing(rows []launcher.Item, from, delta int) int {
	i := min(max(from+delta, 0), len(rows)-1)
	step := 1
	if delta < 0 {
		step = -1
	}
	for _, dir := range []int{step, -step} {
		for j := i; j >= 0 && j < len(rows); j += dir {
			if rows[j].Kind != launcher.KindHeader {
				return j
			}
		}
	}
	return from
}

// sentence starts s with a capital letter: errors are written in lower
// case, to be wrapped; the breadcrumb shows one on its own.
func sentence(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// placeholder is the search box's hint while it is empty. settings is
// whether there are [actions], which Search finds too.
func placeholder(tab launcher.Tab, open string, settings bool) string {
	switch {
	case tab == launcher.TabWindows:
		return "Find a window..."
	case tab == launcher.TabBrowse && open != "":
		return "Search " + open + "..."
	case tab == launcher.TabBrowse:
		return "Find a group..."
	case tab == launcher.TabSystem && settings:
		return "Quick settings, lock, suspend, reboot, shut down..."
	case tab == launcher.TabSystem:
		return "Lock, suspend, log out, reboot, shut down..."
	case settings:
		return "Search windows, apps and settings, or type > to run a command"
	}
	return "Search windows and apps, or type > to run a command"
}

// pressed reports whether the shortcut Fyne delivered is the one k names.
// The modifiers must match exactly, so Ctrl+Shift+P does not also fire Ctrl+P.
func pressed(s *fynedesktop.CustomShortcut, k config.Shortcut) bool {
	var want fyne.KeyModifier
	if k.Ctrl {
		want |= fyne.KeyModifierControl
	}
	if k.Alt {
		want |= fyne.KeyModifierAlt
	}
	if k.Super {
		want |= fyne.KeyModifierSuper
	}
	if k.Shift {
		want |= fyne.KeyModifierShift
	}
	return s.Modifier == want && string(s.KeyName) == k.Key
}

// mark is what goes in a row's left-hand column, and its colour: a star for
// a pinned app, a chevron for a command (yours from [actions] too). A
// window has its tile there instead, and a setting its state on the right;
// everything else leaves the column blank.
func mark(item launcher.Item) (string, color.Color) {
	switch {
	case item.Pinned:
		return "★", theme.Color(theme.ColorNamePrimary)
	case item.Kind == launcher.KindCommand, item.Kind == launcher.KindAction && item.Check == nil:
		return "›", theme.Color(theme.ColorNamePlaceHolder)
	case item.Confirm != "":
		return "!", theme.Color(theme.ColorNamePlaceHolder) // asks twice
	}
	return "", color.Transparent
}

// subtitle is what the right-hand label shows: how many apps a group holds,
// otherwise whatever the row carries (an app's groups, a window's workspace).
func subtitle(item launcher.Item) string {
	if item.Folder != "" {
		return launcher.AppCount(item.Count)
	}
	return item.Subtitle
}

// crumb is where you are: "Search", "Run" once the query is a command, or
// "Browse / Work" inside a group.
func crumb(tab launcher.Tab, open, query string) string {
	if tab == launcher.TabSearch && launcher.IsCommand(query) {
		return "Run"
	}
	path := launcher.TabNames[tab]
	if open != "" {
		path += " / " + open
	}
	return path
}
