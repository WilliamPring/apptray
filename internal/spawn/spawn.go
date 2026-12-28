// Package spawn starts programs the way a launcher must: detached from
// apptray, which closes straight after, with their output kept in a log.
// Desktop apps and typed commands both start here.
package spawn

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"apptray/internal/wm"
)

// Start runs argv and returns as soon as it has been handed to the OS. It
// does not wait for the program to finish; apptray is about to close. label
// names the program in the log ("firefox", "run").
func Start(label string, argv []string) error {
	if len(argv) == 0 {
		return errors.New("nothing to run")
	}
	cmd := exec.Command(argv[0], argv[1:]...)

	// Send the program's output to a log file instead of /dev/null. One that
	// starts and then dies at once never gives apptray an error to show, so
	// this file is the only place left to find out why.
	//
	// It must be an *os.File: the child then writes to the file directly. Any
	// other io.Writer makes Go copy through a pipe from a goroutine in apptray,
	// and that pipe breaks as soon as apptray exits, killing the program too.
	if log := openLog(); log != nil {
		defer log.Close() // the child has its own copy of the descriptor
		fmt.Fprintf(log, "\n%s %s: %q\n", time.Now().Format(time.RFC3339), label, argv)
		cmd.Stdout, cmd.Stderr = log, log
	}

	// Setsid puts the program in its own session. Without it, it is a child
	// of apptray: it dies with us, or keeps our terminal alive, depending on
	// how apptray was started. A launcher must outlive neither.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", label, err)
	}
	// Nothing else calls Wait, so reap the child in the background rather
	// than leave a zombie behind if the window happens to stay open.
	go cmd.Wait()
	return nil
}

// StartHere is Start for an app that tells the window manager when its
// window appears (StartupNotify=true): i3 runs it, notes the workspace you
// are on, and opens the app's window there, even if you switch workspace
// while it loads. Started by apptray itself, the window would open wherever
// you happen to be when it finally appears.
//
// The output still goes to the log. Without i3 (sway, another window
// manager) it falls back to Start.
func StartHere(label string, argv []string) error {
	if len(argv) == 0 {
		return errors.New("nothing to run")
	}
	line := "exec " + shellQuote(argv) // exec: the app replaces the shell i3 starts
	log := openLog()
	if log != nil {
		defer log.Close()
		line += " >>" + shellQuote([]string{log.Name()}) + " 2>&1"
	}
	if err := wmExec(line); err != nil {
		return Start(label, argv) // no i3 to ask: start it ourselves
	}
	if log != nil {
		fmt.Fprintf(log, "\n%s %s (through i3): %q\n", time.Now().Format(time.RFC3339), label, argv)
	}
	return nil
}

// wmExec is wm.Exec, swapped out by the tests.
var wmExec = wm.Exec

// shellQuote joins argv into one sh command line, each argument in single
// quotes, so nothing in it is expanded. A single quote inside an argument
// closes the quotes, adds an escaped quote and reopens them:
//
//	it's  ->  'it'\''s'
func shellQuote(argv []string) string {
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

// Shell wraps a typed command line to run through sh, as dmenu_run does,
// so pipes, quotes, ~ and $VARS work exactly as they would in a terminal.
func Shell(line string) []string {
	return []string{"sh", "-c", line}
}

// InTerminal wraps argv to run inside a terminal window: for programs that
// draw in a terminal (htop, nvim) and would otherwise run invisibly.
func InTerminal(argv []string) ([]string, error) {
	term, err := terminal()
	if err != nil {
		return nil, err
	}
	return append(term, argv...), nil
}

// lookPath is exec.LookPath, swapped out by the tests.
var lookPath = exec.LookPath

// knownTerminals are tried in order when $TERMINAL is not set.
// i3-sensible-terminal comes late: it picks a terminal itself, but passes
// our arguments on untranslated, so the ones we know come first.
var knownTerminals = []string{
	"alacritty", "kitty", "foot", "wezterm", "xfce4-terminal",
	"gnome-terminal", "konsole", "i3-sensible-terminal", "xterm",
}

// execArgs is what each terminal wants between its own name and the
// command to run. Most take "-e"; these are the exceptions.
var execArgs = map[string][]string{
	"kitty":          nil,
	"foot":           nil,
	"wezterm":        {"start", "--"},
	"gnome-terminal": {"--"},
	"xfce4-terminal": {"-x"}, // its -e takes the whole command as one string
	"terminator":     {"-x"},
}

// terminal returns the start of a terminal command line, ready for the
// program's argv to be appended: $TERMINAL if set (the convention i3 and
// most launchers follow), otherwise the first known terminal installed.
func terminal() ([]string, error) {
	if t := strings.Fields(os.Getenv("TERMINAL")); len(t) > 0 {
		return append(t, argsFor(t[0])...), nil
	}
	for _, name := range knownTerminals {
		if _, err := lookPath(name); err == nil {
			return append([]string{name}, argsFor(name)...), nil
		}
	}
	return nil, errors.New("no terminal found: set $TERMINAL, e.g. TERMINAL=alacritty")
}

func argsFor(term string) []string {
	if args, ok := execArgs[filepath.Base(term)]; ok {
		return args
	}
	return []string{"-e"}
}

// LogPath returns where started programs' output goes:
// $XDG_STATE_HOME/apptray/launch.log, falling back to
// ~/.local/state/apptray/launch.log, or "" if neither can be determined.
func LogPath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "apptray", "launch.log")
}

// openLog opens the log for appending, creating it if needed, after
// trimming it if it has grown too big (see trimLog). It returns nil rather
// than an error: failing to log is never a reason not to start the program,
// whose output then goes to /dev/null.
func openLog() *os.File {
	path := LogPath()
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil
	}
	trimLog(path)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil
	}
	return f
}

// maxLog is how big the log may grow before the next launch trims it. A
// variable so tests can make it small.
var maxLog int64 = 1 << 20 // 1 MiB

// trimLog starts the log at path afresh once it is bigger than maxLog,
// keeping its last maxLog bytes, from the first whole line, in path.1. The
// log holds the output of every app apptray started, for as long as each
// runs, and some (Steam, Chromium, Electron apps) never stop talking: left
// alone it grows without end.
//
// It empties the file rather than renaming it. Apps still running write to
// it through descriptors opened for appending, which carry on at the new end
// of the same file; a renamed log would keep growing out of sight under
// them. Whatever they write between the copy and the truncation is lost, a
// few lines at most.
func trimLog(path string) {
	if info, err := os.Stat(path); err != nil || info.Size() <= maxLog {
		return
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return
	}
	tail := make([]byte, maxLog)
	n, err := f.ReadAt(tail, info.Size()-maxLog)
	if err != nil && !errors.Is(err, io.EOF) {
		return
	}
	tail = tail[:n]
	if i := bytes.IndexByte(tail, '\n'); i >= 0 {
		tail = tail[i+1:] // start at a whole line
	}
	if err := os.WriteFile(path+".1", tail, 0o644); err != nil {
		return // keep everything rather than lose it
	}
	f.Truncate(0)
}
