package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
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
// It does not wait for the app to finish — apptray is about to close.
func (e Entry) Launch() error {
	argv, err := Command(e.Exec)
	if err != nil {
		return fmt.Errorf("%s: %w", e.ID, err)
	}

	cmd := exec.Command(argv[0], argv[1:]...)

	// Send the app's output to a log file instead of /dev/null. An app that
	// starts and then dies at once never gives apptray an error to show, so
	// this file is the only place left to find out why.
	//
	// It must be an *os.File: the child then writes to the file directly. Any
	// other io.Writer makes Go copy through a pipe from a goroutine in apptray,
	// and that pipe breaks as soon as apptray exits, killing the app with it.
	if log := openLaunchLog(); log != nil {
		defer log.Close() // the child has its own copy of the descriptor
		fmt.Fprintf(log, "\n%s %s: %q\n", time.Now().Format(time.RFC3339), e.ID, argv)
		cmd.Stdout, cmd.Stderr = log, log
	}

	// Setsid puts the app in its own session. Without it the app is a child
	// of apptray: it dies with us, or keeps our terminal alive, depending on
	// how apptray was started. A launcher must outlive neither.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", e.ID, err)
	}

	// Nothing calls Wait, so reap the child in the background rather than
	// leaving a zombie behind if the window happens to stay open.
	go cmd.Wait()
	return nil
}

// LaunchLogPath returns where launched apps' output goes:
// $XDG_STATE_HOME/apptray/launch.log, falling back to
// ~/.local/state/apptray/launch.log, or "" if neither can be determined.
func LaunchLogPath() string {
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

// openLaunchLog opens the launch log for appending, creating it if needed.
// It returns nil rather than an error: failing to log is never a reason not
// to launch, so the app's output just goes to /dev/null as before.
func openLaunchLog() *os.File {
	path := LaunchLogPath()
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil
	}
	return f
}
