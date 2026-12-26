package spawn

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Run is Start for a quick command whose outcome you want to know, such as
// a quick setting's toggle: it waits up to wait for argv to finish and
// returns an error when it exits non-zero, carrying the last line it wrote
// to stderr ("gammastep isn't running"), so the window can say why instead
// of closing as if it worked.
//
// A command still running after wait is not stopped and not an error: it
// is taken to have started something that lasts, and is left running in
// its own session, as Start would leave it. Its stdout goes to the log.
func Run(label string, argv []string, wait time.Duration) error {
	if len(argv) == 0 {
		return errors.New("nothing to run")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	log := openLog()
	if log != nil {
		defer log.Close()
		fmt.Fprintf(log, "\n%s %s: %q\n", time.Now().Format(time.RFC3339), label, argv)
		cmd.Stdout = log
	}
	// stderr goes to a file, not a pipe: a pipe would break if the command
	// outlives apptray, killing it (see Start). Read back once it exits.
	errFile, err := os.CreateTemp("", "apptray-stderr-")
	if err == nil {
		defer os.Remove(errFile.Name())
		defer errFile.Close()
		cmd.Stderr = errFile
	} else if log != nil {
		cmd.Stderr = log
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", label, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		if err == nil {
			return nil
		}
		reason := err.Error() // "exit status 1"
		if errFile != nil {
			if line := lastLine(errFile.Name()); line != "" {
				reason = line
			}
			if log != nil {
				if b, rerr := os.ReadFile(errFile.Name()); rerr == nil {
					log.Write(b)
				}
			}
		}
		return errors.New(reason)
	case <-time.After(wait):
		return nil // still going: started something that lasts
	}
}

// lastLine is the last non-blank line of the file at path, or "".
func lastLine(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	last := ""
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			last = l
		}
	}
	return last
}
