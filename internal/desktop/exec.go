package desktop

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"workflow-orchestrator/internal/spawn"
)

// fieldCodes are the %-placeholders the desktop entry spec allows in Exec=.
// They stand for files, URLs and icons passed to the app; we launch with no
// arguments, so every one of them is dropped rather than expanded.
//
// Leaving them in is not harmless: Firefox given a literal "%u" opens a tab
// for a file named "%u".
var fieldCodes = map[string]bool{
	"%f": true, "%F": true, // a file / a list of files
	"%u": true, "%U": true, // a URL / a list of URLs
	"%d": true, "%D": true, // deprecated
	"%n": true, "%N": true, // deprecated
	"%i": true,             // expands to --icon <Icon>
	"%c": true,             // the translated Name
	"%k": true,             // the .desktop file's own path
	"%v": true, "%m": true, // deprecated
}

// Command splits an Exec= value into argv the way the spec says to: arguments
// separated by spaces, double quotes around arguments that contain spaces,
// backslash escapes inside those quotes, and field codes removed.
//
// It returns an error for an unterminated quote or an Exec= that holds nothing
// but field codes, because both mean we have no program to run.
func Command(execLine string) ([]string, error) {
	var (
		args     []string
		cur      strings.Builder
		inQuote  bool
		hasToken bool // distinguishes `foo ""` (two args) from `foo ` (one)
	)

	for i := 0; i < len(execLine); i++ {
		c := execLine[i]
		switch {
		case inQuote && c == '\\' && i+1 < len(execLine):
			// Inside quotes the spec escapes ", `, $ and \ with a backslash.
			i++
			cur.WriteByte(execLine[i])
			hasToken = true
		case c == '"':
			inQuote = !inQuote
			hasToken = true
		case !inQuote && (c == ' ' || c == '\t'):
			if hasToken {
				args = append(args, cur.String())
				cur.Reset()
				hasToken = false
			}
		default:
			cur.WriteByte(c)
			hasToken = true
		}
	}
	if inQuote {
		return nil, fmt.Errorf("unterminated quote in Exec=%q", execLine)
	}
	if hasToken {
		args = append(args, cur.String())
	}

	argv := make([]string, 0, len(args))
	for _, a := range args {
		if fieldCodes[a] {
			continue
		}
		// "%%" is how the spec writes a literal percent sign.
		argv = append(argv, strings.ReplaceAll(a, "%%", "%"))
	}
	if len(argv) == 0 {
		return nil, errors.New("Exec= has no command to run")
	}
	return argv, nil
}

// Launch starts the app and returns as soon as it has been handed to the OS.
// It does not wait for the app to finish — workflow-orchestrator is about to close.
//
// An app marked Terminal=true (htop, nvim) draws in a terminal and has no
// window of its own, so it is started inside one; otherwise it would run
// with nowhere to show itself.
//
// An app marked StartupNotify=true is started through i3 (spawn.StartHere),
// so its window opens on the workspace you launched it from, even if you
// switch workspace while it loads. Not a terminal app: whether the terminal
// announces itself is up to the terminal, and when it doesn't, i3 shows a
// busy cursor for a minute.
func (e Entry) Launch() error {
	argv, err := Command(e.Exec)
	if err != nil {
		return fmt.Errorf("%s: %w", e.ID, err)
	}
	if e.Terminal {
		if argv, err = spawn.InTerminal(argv); err != nil {
			return fmt.Errorf("%s: %w", e.ID, err)
		}
	}
	if e.StartupNotify && !e.Terminal {
		return spawn.StartHere(e.ID, argv)
	}
	return spawn.Start(e.ID, argv)
}

// OwnsWindow reports whether a window with this class (X11 WM_CLASS, or a
// Wayland app_id) belongs to the app: is one of its open windows.
//
// StartupWMClass says so outright, when the app sets it. Otherwise the class
// is usually the app's ID ("brave-browser" for Brave-browser), the last part
// of a reverse-DNS ID ("firefox" in org.mozilla.firefox), the program it runs
// ("code"), or its name ("Steam"). Case never matters.
func (e Entry) OwnsWindow(class string) bool {
	if class == "" {
		return false
	}
	if e.StartupWMClass != "" {
		return strings.EqualFold(class, e.StartupWMClass)
	}
	candidates := []string{e.ID, e.ID[strings.LastIndex(e.ID, ".")+1:], e.Name}
	if argv, err := Command(e.Exec); err == nil {
		candidates = append(candidates, filepath.Base(argv[0]))
	}
	for _, c := range candidates {
		if c != "" && strings.EqualFold(class, c) {
			return true
		}
	}
	return false
}
