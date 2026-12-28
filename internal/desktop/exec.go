package desktop

import (
	"errors"
	"fmt"
	"strings"

	"apptray/internal/spawn"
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

// Command splits an Exec= value into argv, field codes removed.
//
// It reads the value as the spec does, in two steps, and as forgivingly as
// GLib, which GNOME and rofi use, so an entry that starts from those starts
// from apptray too:
//
//  1. The escapes every desktop-file string may hold are undone: \s, \n,
//     \t, \r and \\. That is why Wine writes a backslash in a path as four.
//  2. The result is split on spaces. Double quotes group an argument and,
//     inside them, a backslash escapes ", `, $ and \. Single quotes group
//     one and take everything literally; the spec leaves them out, but
//     hand-written entries use them ("sh -c 'cd ~/game && ./run.sh'").
//     Outside quotes, a backslash makes the next character ordinary.
//
// It returns an error for an unterminated quote or an Exec= that holds nothing
// but field codes, because both mean we have no program to run.
func Command(execLine string) ([]string, error) {
	line := unescape(execLine)
	var (
		args     []string
		cur      strings.Builder
		quote    byte // '"' or '\'' while inside quotes, else 0
		hasToken bool // distinguishes `foo ""` (two args) from `foo ` (one)
	)

	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
		case quote == '"':
			switch {
			case c == '"':
				quote = 0
			case c == '\\' && i+1 < len(line) && strings.IndexByte("\"`$\\", line[i+1]) >= 0:
				i++
				cur.WriteByte(line[i])
			default:
				cur.WriteByte(c)
			}
		case c == '"' || c == '\'':
			quote, hasToken = c, true
		case c == '\\' && i+1 < len(line):
			i++
			cur.WriteByte(line[i])
			hasToken = true
		case c == ' ' || c == '\t':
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
	if quote != 0 {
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
		return nil, errors.New("no command to run in Exec=")
	}
	return argv, nil
}

// unescape undoes the escapes the desktop entry spec allows in any string
// value: \s, \n, \t, \r and \\. Any other backslash is left for Command's
// quoting rules, which give \" and \$ their meaning.
func unescape(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		switch s[i+1] {
		case 's':
			b.WriteByte(' ')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '\\':
			b.WriteByte('\\')
		default:
			b.WriteString(s[i : i+2])
		}
		i++
	}
	return b.String()
}

// Launch starts the app and returns as soon as it has been handed to the OS.
// It does not wait for the app to finish — apptray is about to close.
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

// Match is how surely a window class names an app, from NoMatch up to
// ByWMClass. Several apps can match one class, and the surer match wins:
// the Steam client's window (class "steam") is matched by Steam's own ID,
// and must not go to a game whose shortcut merely runs "steam".
type Match int

const (
	NoMatch   Match = iota
	ByProgram       // the program its Exec runs: "code"
	ByName          // its name: "Steam"
	ByIDTail        // the last part of a reverse-DNS ID: "firefox" in org.mozilla.firefox
	ByID            // its ID: "brave-browser" for Brave-browser
	ByWMClass       // its StartupWMClass: the app says so outright
)

// WindowMatch reports how surely a window with this class (X11 WM_CLASS,
// or a Wayland app_id) is one of the app's windows. Case never matters.
//
// StartupWMClass says so outright, when the app sets it, and then decides
// alone. Otherwise the class is usually the app's ID, the last part of a
// reverse-DNS ID, its name, or the program it runs, surest first.
func (e Entry) WindowMatch(class string) Match {
	if class == "" {
		return NoMatch
	}
	if e.StartupWMClass != "" {
		if strings.EqualFold(class, e.StartupWMClass) {
			return ByWMClass
		}
		return NoMatch
	}
	switch {
	case strings.EqualFold(class, e.ID):
		return ByID
	case strings.EqualFold(class, e.ID[strings.LastIndex(e.ID, ".")+1:]):
		return ByIDTail
	case e.Name != "" && strings.EqualFold(class, e.Name):
		return ByName
	case e.ProgramName() != "" && strings.EqualFold(class, e.ProgramName()):
		return ByProgram
	}
	return NoMatch
}
