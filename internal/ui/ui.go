package ui

import (
	"fmt"
	"image/color"
	"log"
	"slices"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	fynedesktop "fyne.io/fyne/v2/driver/desktop" // renamed: workflow-orchestrator has its own desktop package
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"workflow-orchestrator/internal/config"
	"workflow-orchestrator/internal/launcher"
	"workflow-orchestrator/internal/wm"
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
func shiftHeld() bool { return held(fyne.KeyModifierShift) }

// ctrlHeld reports whether Ctrl is down right now: see shiftHeld.
func ctrlHeld() bool { return held(fyne.KeyModifierControl) }

func held(m fyne.KeyModifier) bool {
	d, ok := fyne.CurrentApp().Driver().(fynedesktop.Driver)
	return ok && d.CurrentKeyModifiers()&m != 0
}

// row is one line of the list: a number (Windows tab), a mark, the title,
// and on the right a subtitle or badges.
//
// It handles its own taps so that a click activates the row, the way Enter
// does. Leaving clicks to the List does not work for two reasons: List.Select
// ignores a click on the row that is already selected (and row 0 always is),
// and a click on a list item moves keyboard focus off the search box.
type row struct {
	widget.BaseWidget
	num     *canvas.Text      // 1-9 on the Windows tab: Ctrl+N picks the row
	mark    *canvas.Text      // ★ pinned, › command; blank for the rest
	tile    *canvas.Rectangle // a window's app: a coloured square, until icons
	initial *canvas.Text
	title   *widget.RichText // rich: the name, then the detail lighter
	right   *fyne.Container  // the subtitle, or a window's badges
	box     *fyne.Container
	onTap   func()
}

func newRow() *row {
	r := &row{
		num:     canvas.NewText("", color.Black),
		mark:    canvas.NewText("", color.Black),
		tile:    canvas.NewRectangle(color.Transparent),
		initial: canvas.NewText("", color.White),
		title:   widget.NewRichText(),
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
	left := container.NewHBox(container.New(fixedWidth(theme.TextSize()), r.num), markColumn)
	r.box = container.NewBorder(nil, nil, left, r.right, r.title)
	r.ExtendBaseWidget(r)
	return r
}

// set fills the row in; number is "" or "1"-"9". A container lays itself out
// from its children's sizes when it is laid out, not when a label's text
// changes, so it is refreshed here; without that, a recycled row keeps the
// layout of its previous text and the right-hand side is cut off.
func (r *row) set(item launcher.Item, number string) {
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

	style := widget.RichTextStyleInline
	if item.Kind == launcher.KindWindow {
		style = widget.RichTextStyleStrong // the app is what you look for; the title second
	}
	r.title.Segments = []widget.RichTextSegment{&widget.TextSegment{Text: item.Title, Style: style}}
	if item.Detail != "" {
		r.title.Segments = append(r.title.Segments, &widget.TextSegment{Text: "  " + item.Detail, Style: dimStyle})
	}
	r.title.Refresh()

	r.right.Objects = nil
	if item.Kind == launcher.KindWindow {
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
	} else {
		sub := widget.NewRichText(&widget.TextSegment{Text: subtitle(item), Style: dimStyle})
		r.right.Add(sub)
	}
	r.right.Refresh()
	r.box.Refresh()
}

// badge is a small rounded label: a window's workspace, or "needs you".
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
	// Here is true when what you chose shows on the workspace workflow-orchestrator opened
	// on: a window brought here, an app started, a command run.
	Here bool
	// Window and Workspace are the window switched to, if you switched to
	// one (Enter on a window, Ctrl+G). Zero when you didn't.
	Window    int64
	Workspace string
}

// RestoreFullscreen reports whether game, the fullscreen window workflow-orchestrator
// took out of fullscreen to show itself, should go back to fullscreen now
// that workflow-orchestrator has closed. Yes when you closed workflow-orchestrator (Esc, clicking away,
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

// Run opens the launcher window on startTab, with startQuery already typed
// into the search box, and blocks until it is closed. requests carries the
// -mode of each workflow-orchestrator started while this one is open (see view.request);
// a nil channel never delivers. It returns how the launcher was left.
func Run(m launcher.Model, startTab launcher.Tab, startQuery string, requests <-chan string) Result {
	a := app.New()
	a.Settings().SetTheme(newTheme(m.Config.Theme))
	// The title becomes the window's X11 class too (see wm.Self), which the
	// i3 rule matches on: keep it wm.Self.
	w := a.NewWindow(wm.Self)
	v := build(w, m, startTab, startQuery)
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
	content fyne.CanvasObject
	// request handles another workflow-orchestrator key pressed while this one is open:
	// it switches to that -mode, or closes if it shows that mode already.
	request func(mode string)
	result  *Result // how it was left, filled in as it closes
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
	cfg, st := m.Config, m.Store
	// The whole window is derived from these. Every key handler changes one
	// of them and then calls refresh.
	tab := startTab
	open := ""  // group drilled into in Browse, "" when not
	query := "" // the entry's text
	var rows []launcher.Item
	selected := 0
	var tagging *launcher.Item // the app being tagged; nil when not tagging
	confirm := -1              // a careful window's row, after one Shift+Delete
	status := ""               // a one-off message: "Pinned Firefox", an error
	result := &Result{}        // how the launcher was left, for Run to return
	if n := len(cfg.Warnings); n > 0 {
		// Load printed the details to stderr, which nobody sees when i3
		// starts workflow-orchestrator. Say here that there is something to look at.
		status = fmt.Sprintf("%d problem(s) in workflow-orchestrator.conf: run workflow-orchestrator in a terminal to see", n)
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
				selected = i
				list.Select(i)
				w.Canvas().Focus(input) // keep typing working after a click
				activate(false)
			}
		},
	)
	list.OnSelected = func(i widget.ListItemID) {
		selected = i
		// A click on the list gives it the keyboard focus, and a focused list
		// keeps every key, Esc included, from the search box. Take it back.
		w.Canvas().Focus(input)
	}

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
		confirm = -1
		if len(rows) > 0 {
			list.Select(0) // also scrolls the row into view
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
		input.SetPlaceHolder(placeholder(tab, open))
		switch {
		case tagging != nil:
			segments = []widget.RichTextSegment{&widget.TextSegment{
				Text:  fmt.Sprintf("Tag %s: pick a group or type a new one", tagging.Title),
				Style: widget.RichTextStyleInline,
			}}
			setHint("Enter add / remove · Esc cancel")
			input.SetPlaceHolder("Group name...")
		case tab == launcher.TabSearch && launcher.IsCommand(query):
			setHint("Enter run · Shift+Enter in a terminal · Esc close")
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
			setHint("Enter switch · Ctrl+Enter bring here · " + next + urgent + " · Shift+Del close") // the row numbers show Ctrl+1–9
		default:
			setHint(fmt.Sprintf("Enter open · %s pin · %s tag · > run a command · Tab next tab", cfg.Keys.Pin, cfg.Keys.Tag))
		}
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
		if selected < 0 || selected >= len(rows) {
			return launcher.Item{}, false
		}
		return rows[selected], true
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
		i := min(max(selected+delta, 0), len(rows)-1)
		selected = i
		confirm = -1
		list.Select(i)
	}

	// refreshKeep refreshes but keeps the selection where it was, or as near
	// as the list now allows: for a status message, or after closing a row.
	refreshKeep := func() {
		keep := selected
		refresh()
		move(keep)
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
			run := item.Run
			if inTerminal && item.Terminal != nil {
				run = item.Terminal
			}
			if err := run(); err != nil {
				// Stay open and say why. Started from an i3 binding, stderr
				// goes nowhere anyone will look, so the window says it too.
				log.Printf("workflow-orchestrator: %v", err)
				status = "Could not start: " + err.Error()
				refresh()
				return
			}
			if item.Kind == launcher.KindWindow {
				result.Window, result.Workspace = item.Window, item.Workspace
			} else {
				result.Here = true // an app or a command: it opens where you are
			}
			w.Close() // the launcher's job is done; get out of the way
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
	// opened workflow-orchestrator on, instead of going to it.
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
			log.Printf("workflow-orchestrator: %v", err)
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
		// $mod+1-9 (workspaces) before workflow-orchestrator would ever see them.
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

	// Another workflow-orchestrator key while this one is open. $mod+Tab over Search goes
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
		w.RequestFocus()
	}

	setQuery(startQuery)
	return view{input: input, list: list, content: content, request: request, result: result}
}

// placeholder is the search box's hint while it is empty.
func placeholder(tab launcher.Tab, open string) string {
	switch {
	case tab == launcher.TabWindows:
		return "Find a window..."
	case tab == launcher.TabBrowse && open != "":
		return "Search " + open + "..."
	case tab == launcher.TabBrowse:
		return "Find a group..."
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
// a pinned app, a chevron for a command. A window has its tile there instead;
// everything else leaves the column blank.
func mark(item launcher.Item) (string, color.Color) {
	switch {
	case item.Pinned:
		return "★", theme.Color(theme.ColorNamePrimary)
	case item.Kind == launcher.KindCommand:
		return "›", theme.Color(theme.ColorNamePlaceHolder)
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
