package ui

import (
	"fmt"
	"log"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	fynedesktop "fyne.io/fyne/v2/driver/desktop" // renamed: apptray has its own desktop package
	"fyne.io/fyne/v2/widget"

	"apptray/internal/config"
	"apptray/internal/launcher"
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

// TypedShortcut is where Ctrl+P and Ctrl+T arrive: Fyne turns a key pressed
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
func shiftHeld() bool {
	d, ok := fyne.CurrentApp().Driver().(fynedesktop.Driver)
	return ok && d.CurrentKeyModifiers()&fyne.KeyModifierShift != 0
}

// row is one line of the list: a title on the left, a subtitle on the right.
//
// It handles its own taps so that a click activates the row, the way Enter
// does. Leaving clicks to the List does not work for two reasons: List.Select
// ignores a click on the row that is already selected (and row 0 always is),
// and a click on a list item moves keyboard focus off the search box.
type row struct {
	widget.BaseWidget
	title    *widget.Label
	subtitle *widget.RichText // rich, so it can be lighter than the title
	box      *fyne.Container
	onTap    func()
}

func newRow() *row {
	r := &row{title: widget.NewLabel(""), subtitle: widget.NewRichText()}
	r.title.Truncation = fyne.TextTruncateEllipsis // a long name gives way, not the subtitle
	// Border: the subtitle keeps its natural width on the right edge and the
	// title gets whatever is left.
	r.box = container.NewBorder(nil, nil, nil, r.subtitle, r.title)
	r.ExtendBaseWidget(r)
	return r
}

// set fills the row in. A container lays itself out from its children's sizes
// when it is laid out, not when a label's text changes, so it is refreshed
// here; without that, a recycled row keeps the layout of its previous, or
// empty, text and the subtitle is cut off at the edge.
func (r *row) set(title, subtitle string) {
	r.title.SetText(title)
	// Lighter than the title, like the counts: the name is what you scan for.
	r.subtitle.Segments = []widget.RichTextSegment{&widget.TextSegment{Text: subtitle, Style: dimStyle}}
	r.subtitle.Refresh()
	r.box.Refresh()
}

func (r *row) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(r.box)
}

func (r *row) Tapped(*fyne.PointEvent) {
	if r.onTap != nil {
		r.onTap()
	}
}

// Run opens the launcher window on startTab and blocks until it is closed.
func Run(m launcher.Model, startTab launcher.Tab) {
	a := app.New()
	a.Settings().SetTheme(newTheme(m.Config.Theme))
	w := a.NewWindow("apptray") // i3 will match on this title
	build(w, m, startTab)
	if m.Config.CloseOnUnfocus {
		// Clicking or switching away closes the launcher, as rofi does:
		// the moment you look elsewhere you have changed your mind.
		a.Lifecycle().SetOnExitedForeground(w.Close)
	}
	w.Resize(fyne.NewSize(600, 400))
	w.CenterOnScreen()
	w.ShowAndRun()
}

// build puts the launcher into w and returns the search box, which holds the
// focus and receives every key. It is separate from Run so the window can be
// built without being shown: the README demo (demo_test.go) drives it with
// Fyne's test driver and records what it draws.
func build(w fyne.Window, m launcher.Model, startTab launcher.Tab) *searchEntry {
	cfg, st := m.Config, m.Store
	// The whole window is derived from these. Every key handler changes one
	// of them and then calls refresh.
	tab := startTab
	open := ""  // category drilled into, "" when not
	query := "" // the entry's text
	var rows []launcher.Item
	selected := 0
	var tagging *launcher.Item // the app being tagged; nil when not tagging
	status := ""               // a one-off message: "Pinned Firefox", an error
	if n := len(cfg.Warnings); n > 0 {
		// Load printed the details to stderr, which nobody sees when i3
		// starts apptray. Say here that there is something to look at.
		status = fmt.Sprintf("%d problem(s) in apptray.conf: run apptray in a terminal to see", n)
	}

	// Declared ahead of their values because the closures below refer to
	// each other: a row's tap calls activate, activate refreshes the list.
	var (
		list     *widget.List
		activate func(inTerminal bool)
		buttons  []*tabButton
	)
	input := newSearchEntry()
	breadcrumb := widget.NewRichText() // rich, so the count can be lighter
	breadcrumb.Truncation = fyne.TextTruncateEllipsis
	hint := widget.NewRichText() // the key reminder, in the same lighter text as the counts
	setHint := func(text string) {
		hint.Segments = []widget.RichTextSegment{&widget.TextSegment{Text: text, Style: dimStyle}}
		hint.Refresh()
	}

	list = widget.NewList(
		func() int { return len(rows) },
		func() fyne.CanvasObject { return newRow() },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			r := o.(*row)
			r.set(title(rows[i]), subtitle(rows[i]))
			// Rows are recycled as the list scrolls, so the tap handler is
			// rebound to this index every time the row is filled in.
			r.onTap = func() {
				selected = i
				list.Select(i)
				w.Canvas().Focus(input) // keep typing working after a click
				activate(false)
			}
		},
	)
	list.OnSelected = func(i widget.ListItemID) { selected = i }

	// The one place the list is rebuilt. Every handler below ends here.
	refresh := func() {
		if tagging != nil {
			rows = m.TagRows(tagging.ID, query)
		} else {
			rows = m.Rows(tab, open, query)
		}
		list.UnselectAll()
		list.Refresh()

		selected = 0
		if len(rows) > 0 {
			list.Select(0) // also scrolls the row into view
		}

		// The breadcrumb: where you are, then how many rows, in lighter text.
		segments := []widget.RichTextSegment{
			&widget.TextSegment{Text: crumb(tab, open), Style: widget.RichTextStyleInline},
			&widget.TextSegment{Text: fmt.Sprintf(" (%d)", len(rows)), Style: dimStyle},
		}
		setHint(fmt.Sprintf("Enter open · %s pin · %s tag · Tab switch · Esc back", cfg.Keys.Pin, cfg.Keys.Tag))
		if tab == launcher.TabRun {
			setHint("Enter run · Shift+Enter in a terminal · Tab switch · Esc back")
		}
		input.SetPlaceHolder(placeholder(tab))
		if tagging != nil {
			segments = []widget.RichTextSegment{&widget.TextSegment{
				Text:  fmt.Sprintf("Tag %s: pick a group or type a new one", tagging.Title),
				Style: widget.RichTextStyleInline,
			}}
			setHint("Enter add / remove · Esc cancel")
			input.SetPlaceHolder("Group name...")
		}
		if status != "" {
			segments = append(segments,
				&widget.TextSegment{Text: "  ·  ", Style: dimStyle},
				&widget.TextSegment{Text: status, Style: widget.RichTextStyleInline})
		}
		breadcrumb.Segments = segments
		breadcrumb.Refresh()

		// Counts change as you tag (a new group adds a category), so the
		// labels are rebuilt here rather than once at startup.
		counts := m.Counts()
		for i, b := range buttons {
			b.set(launcher.TabNames[i], counts[i], launcher.Tab(i) == tab)
		}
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
		if selected < 0 || selected >= len(rows) {
			return launcher.Item{}, false
		}
		return rows[selected], true
	}

	// stopTagging puts the search box back to searching. It does not refresh;
	// every caller goes on to change something else and refreshes then.
	stopTagging := func() {
		tagging = nil
		input.SetPlaceHolder(placeholder(tab))
		input.SetText("") // fires OnChanged only if there was text
	}

	// setTab wraps in both directions. The query survives the switch on
	// purpose: tabbing out of a category turns a scoped search into a global
	// one. The open category does not — you have left it.
	setTab := func(t launcher.Tab) {
		if tagging != nil {
			stopTagging()
		}
		n := launcher.TabCount()
		tab = launcher.Tab(((int(t) % n) + n) % n)
		open = ""
		status = ""
		refresh()
		w.Canvas().Focus(input) // a button tap steals focus; take it back
	}

	move := func(delta int) {
		if len(rows) == 0 {
			return
		}
		i := min(max(selected+delta, 0), len(rows)-1)
		selected = i
		list.Select(i)
	}

	// Enter asks two questions, in order: do you have a Folder? then do you
	// have a Run? The row answers; the window never asks what kind it is.
	// Shift+Enter (inTerminal) asks a third first: do you have a Terminal?
	// Rows without one, such as apps, just do what Enter does.
	activate = func(inTerminal bool) {
		item, ok := current()
		if !ok {
			return
		}
		if tagging != nil {
			// Tag rows carry their own Run, which toggles the tag. A row
			// without one ("already in") has nothing to do.
			if item.Run == nil {
				return
			}
			app := tagging.Title
			err := item.Run()
			stopTagging()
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
			input.SetText("") // the query picked the group; inside it, start fresh
			refresh()
		case item.Run != nil:
			run := item.Run
			if inTerminal && item.Terminal != nil {
				run = item.Terminal
			}
			if err := run(); err != nil {
				// Stay open and say why. Started from an i3 binding, stderr
				// goes nowhere anyone will look, so the window says it too.
				log.Printf("apptray: %v", err)
				status = "Could not start: " + err.Error()
				refresh()
				return
			}
			w.Close() // the launcher's job is done; get out of the way
		}
	}

	// Ctrl+P: pin or unpin the selected app.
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

	// Ctrl+T: the search box becomes a group picker for the selected app.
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
		input.SetText("")
		status = ""
		refresh()
	}

	// One key always goes backwards, and only closes the window when there is
	// nothing left to back out of.
	escape := func() {
		switch {
		case tagging != nil:
			stopTagging()
			refresh()
		case query != "":
			input.SetText("") // fires OnChanged, which refreshes
		case open != "":
			open = ""
			refresh()
		case tab != launcher.TabSearch:
			tab = launcher.TabSearch
			refresh()
		default:
			w.Close()
		}
	}

	input.onKey = func(key *fyne.KeyEvent) bool {
		switch key.Name {
		case fyne.KeyEscape:
			escape()
		case fyne.KeyReturn, fyne.KeyEnter:
			activate(shiftHeld())
		case fyne.KeyDown:
			move(1)
		case fyne.KeyUp:
			move(-1)
		case fyne.KeyTab:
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
		switch {
		case pressed(s, cfg.Keys.Pin): // checked first: if both share a key, it pins
			togglePin()
		case pressed(s, cfg.Keys.Tag):
			startTagging()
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
	content := container.NewBorder(header, container.NewVBox(hint, strip), nil, nil, list)
	if cfg.TabsAt == config.TabsTop {
		content = container.NewBorder(container.NewVBox(strip, header), hint, nil, nil, list)
	}

	w.SetContent(content)
	w.Canvas().Focus(input) // start typing immediately

	// Esc also works when focus has moved off the entry (e.g. onto the list).
	w.Canvas().SetOnTypedKey(func(key *fyne.KeyEvent) {
		if key.Name == fyne.KeyEscape {
			escape()
		}
	})

	refresh()
	return input
}

// placeholder is the search box's hint while it is empty, per tab.
func placeholder(tab launcher.Tab) string {
	if tab == launcher.TabRun {
		return "Run a command..."
	}
	return "Search apps..."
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

// title is the left-hand label: the row's title, starred when pinned.
func title(item launcher.Item) string {
	if item.Pinned {
		return "★ " + item.Title
	}
	return item.Title
}

// subtitle is what the right-hand label shows: how many apps a category holds,
// otherwise whatever the row carries (an app's groups, a power command).
func subtitle(item launcher.Item) string {
	if item.Folder != "" {
		return launcher.AppCount(item.Count)
	}
	return item.Subtitle
}

// crumb is where you are: "Search", or "Categories / Work" inside a group.
func crumb(tab launcher.Tab, open string) string {
	path := launcher.TabNames[tab]
	if open != "" {
		path += " / " + open
	}
	return path
}
