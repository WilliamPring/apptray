package ui

import (
	"fmt"
	"log"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	fynedesktop "fyne.io/fyne/v2/driver/desktop" // renamed: apptray has its own desktop package
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"apptray/internal/config"
	"apptray/internal/desktop"
	"apptray/internal/launcher"
)

// searchEntry is a text entry that hands the navigation keys back to the
// launcher instead of swallowing them like widget.Entry does.
type searchEntry struct {
	widget.Entry
	onKey func(*fyne.KeyEvent) bool // true: handled, don't pass it on
}

func newSearchEntry(onKey func(*fyne.KeyEvent) bool) *searchEntry {
	e := &searchEntry{onKey: onKey}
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
	onTap           func()
}

func newRow() *row {
	r := &row{title: widget.NewLabel(""), subtitle: widget.NewLabel("")}
	r.ExtendBaseWidget(r)
	return r
}

func (r *row) CreateRenderer() fyne.WidgetRenderer {
	// The spacer pushes the subtitle to the right edge.
	return widget.NewSimpleRenderer(container.NewHBox(r.title, layout.NewSpacer(), r.subtitle))
}

func (r *row) Tapped(*fyne.PointEvent) {
	if r.onTap != nil {
		r.onTap()
	}
}

// Run opens the launcher window on startTab and blocks until it is closed.
func Run(entries []desktop.Entry, cfg config.Config, startTab launcher.Tab) {
	a := app.New()
	w := a.NewWindow("apptray") // i3 will match on this title

	// The whole window is derived from these four. Every key handler changes
	// one of them and then calls refresh.
	tab := startTab
	open := ""  // category drilled into, "" when not
	query := "" // the entry's text
	var rows []launcher.Item
	selected := 0

	// Declared ahead of their values because the closures below refer to
	// each other: a row's tap calls activate, activate refreshes the list.
	var (
		input    *searchEntry
		list     *widget.List
		activate func()
		buttons  []*widget.Button
	)

	breadcrumb := widget.NewLabel("")

	list = widget.NewList(
		func() int { return len(rows) },
		func() fyne.CanvasObject { return newRow() },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			r := o.(*row)
			r.title.SetText(rows[i].Title)
			r.subtitle.SetText(subtitle(rows[i]))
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
		rows = launcher.Rows(entries, cfg, tab, open, query)
		list.UnselectAll()
		list.Refresh()

		selected = 0
		if len(rows) > 0 {
			list.Select(0) // also scrolls the row into view
		}

		breadcrumb.SetText(crumb(tab, open, len(rows)))
		for i, b := range buttons {
			b.Importance = widget.MediumImportance
			if launcher.Tab(i) == tab {
				b.Importance = widget.HighImportance
			}
			b.Refresh()
		}
	}

	// setTab wraps in both directions. The query survives the switch on
	// purpose: tabbing out of a category turns a scoped search into a global
	// one. The open category does not — you have left it.
	setTab := func(t launcher.Tab) {
		n := launcher.TabCount()
		tab = launcher.Tab(((int(t) % n) + n) % n)
		open = ""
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
		if selected < 0 || selected >= len(rows) {
			return
		}
		item := rows[selected]
		switch {
		case item.Folder != "":
			open = item.Folder
			input.SetText("") // the query picked the group; inside it, start fresh
			refresh()
		case item.Run != nil:
			if err := item.Run(); err != nil {
				// Stay open and keep the error on stderr: the user can pick
				// something else instead of the window vanishing silently.
				// Say so in the window too: started from an i3 binding,
				// stderr goes nowhere anyone will look.
				log.Printf("apptray: %v", err)
				breadcrumb.SetText("Could not launch: " + err.Error())
				return
			}
			w.Close() // the launcher's job is done; get out of the way
		}
	}

	// One key always goes backwards, and only closes the window when there is
	// nothing left to back out of.
	escape := func() {
		switch {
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

	input = newSearchEntry(func(key *fyne.KeyEvent) bool {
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
	})
	input.SetPlaceHolder("Search apps...")
	input.OnChanged = func(s string) {
		query = s
		refresh()
	}

	counts := launcher.Counts(entries, cfg)
	cells := make([]fyne.CanvasObject, launcher.TabCount())
	buttons = make([]*widget.Button, launcher.TabCount())
	for i, name := range launcher.TabNames {
		b := widget.NewButton(fmt.Sprintf("%s (%d)", name, counts[i]), func() {
			setTab(launcher.Tab(i))
		})
		buttons[i] = b
		cells[i] = b
	}
	strip := container.NewGridWithColumns(launcher.TabCount(), cells...)

	// Input on top, list fills the rest: this is the rofi layout. cfg.TabsAt
	// only decides which edge the strip is glued to.
	header := container.NewVBox(input, breadcrumb)
	content := container.NewBorder(header, strip, nil, nil, list)
	if cfg.TabsAt == config.TabsTop {
		content = container.NewBorder(container.NewVBox(strip, header), nil, nil, nil, list)
	}

	w.SetContent(content)
	w.Resize(fyne.NewSize(600, 400))
	w.CenterOnScreen()
	w.Canvas().Focus(input) // start typing immediately

	// Esc also works when focus has moved off the entry (e.g. onto the list).
	w.Canvas().SetOnTypedKey(func(key *fyne.KeyEvent) {
		if key.Name == fyne.KeyEscape {
			escape()
		}
	})

	refresh()
	w.ShowAndRun()
}

// subtitle is what the right-hand label shows: how many apps a category holds,
// otherwise whatever the row carries (an app's groups, a power command).
func subtitle(item launcher.Item) string {
	if item.Folder != "" {
		return fmt.Sprintf("%d apps", item.Count)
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
