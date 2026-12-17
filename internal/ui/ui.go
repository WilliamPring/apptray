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
	"apptray/internal/desktop"
	"apptray/internal/launcher"
	"apptray/internal/store"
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
	title, subtitle *widget.Label
	box             *fyne.Container
	onTap           func()
}

func newRow() *row {
	r := &row{title: widget.NewLabel(""), subtitle: widget.NewLabel("")}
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
	r.subtitle.SetText(subtitle)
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
func Run(entries []desktop.Entry, cfg config.Config, st *store.Store, startTab launcher.Tab) {
	a := app.New()
	w := a.NewWindow("apptray") // i3 will match on this title
	build(w, entries, cfg, st, startTab)
	w.Resize(fyne.NewSize(600, 400))
	w.CenterOnScreen()
	w.ShowAndRun()
}

// build puts the launcher into w and returns the search box, which holds the
// focus and receives every key. It is separate from Run so the window can be
// built without being shown: the README demo (demo_test.go) drives it with
// Fyne's test driver and records what it draws.
func build(w fyne.Window, entries []desktop.Entry, cfg config.Config, st *store.Store, startTab launcher.Tab) *searchEntry {
	// The whole window is derived from these. Every key handler changes one
	// of them and then calls refresh.
	tab := startTab
	open := ""  // category drilled into, "" when not
	query := "" // the entry's text
	var rows []launcher.Item
	selected := 0
	var tagging *launcher.Item // the app being tagged; nil when not tagging
	status := ""               // a one-off message: "Pinned Firefox", an error

	// Declared ahead of their values because the closures below refer to
	// each other: a row's tap calls activate, activate refreshes the list.
	var (
		list     *widget.List
		activate func()
		buttons  []*widget.Button
	)
	input := newSearchEntry()
	breadcrumb := widget.NewLabel("")
	hint := widget.NewLabel("")
	hint.Importance = widget.LowImportance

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
				activate()
			}
		},
	)
	list.OnSelected = func(i widget.ListItemID) { selected = i }

	// The one place the list is rebuilt. Every handler below ends here.
	refresh := func() {
		if tagging != nil {
			rows = launcher.TagRows(entries, cfg, st, tagging.ID, query)
		} else {
			rows = launcher.Rows(entries, cfg, st, tab, open, query)
		}
		list.UnselectAll()
		list.Refresh()

		selected = 0
		if len(rows) > 0 {
			list.Select(0) // also scrolls the row into view
		}

		text := crumb(tab, open, len(rows))
		hint.SetText("Enter open · Ctrl+P pin · Ctrl+T tag · Tab switch · Esc back")
		if tagging != nil {
			text = fmt.Sprintf("Tag %s: pick a group or type a new one", tagging.Title)
			hint.SetText("Enter add / remove · Esc cancel")
		}
		if status != "" {
			text += "  ·  " + status
		}
		breadcrumb.SetText(text)

		// Counts change as you tag (a new group adds a category), so the
		// labels are rebuilt here rather than once at startup.
		counts := launcher.Counts(entries, cfg, st)
		for i, b := range buttons {
			b.SetText(fmt.Sprintf("%s (%d)", launcher.TabNames[i], counts[i]))
			b.Importance = widget.MediumImportance
			if launcher.Tab(i) == tab {
				b.Importance = widget.HighImportance
			}
			b.Refresh()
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
		input.SetPlaceHolder("Search apps...")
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
	activate = func() {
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
			if err := item.Run(); err != nil {
				// Stay open and say why. Started from an i3 binding, stderr
				// goes nowhere anyone will look, so the window says it too.
				log.Printf("apptray: %v", err)
				status = "Could not launch: " + err.Error()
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
		input.SetPlaceHolder("Group name...")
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
			activate()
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
		if s.Modifier != fyne.KeyModifierControl {
			return false
		}
		switch s.KeyName {
		case fyne.KeyP:
			togglePin()
		case fyne.KeyT:
			startTagging()
		default:
			return false
		}
		return true
	}
	input.SetPlaceHolder("Search apps...")
	input.OnChanged = func(s string) {
		query = s
		status = "" // a message is about what you just did; typing moves on
		refresh()
	}

	cells := make([]fyne.CanvasObject, launcher.TabCount())
	buttons = make([]*widget.Button, launcher.TabCount())
	for i := range launcher.TabNames {
		b := widget.NewButton("", func() { setTab(launcher.Tab(i)) }) // label set by refresh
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

func crumb(tab launcher.Tab, open string, n int) string {
	path := launcher.TabNames[tab]
	if open != "" {
		path += " / " + open
	}
	return fmt.Sprintf("%s (%d)", path, n)
}
