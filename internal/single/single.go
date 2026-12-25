// Package single keeps one apptray open at a time. A second apptray hands its
// request to the open one and exits: the open one switches to the mode asked
// for, or closes if it is showing that mode already, so the key that opens
// apptray also closes it, as with rofi.
//
// The first apptray listens on a Unix socket. A second one connects, writes
// one line (its -mode), and exits without opening a window. When the first exits, the
// socket goes with it; a socket left behind by a crash refuses connections,
// and the next apptray replaces it.
package single

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultPath is $XDG_RUNTIME_DIR/apptray.sock: a folder only you can read,
// emptied at logout. Without it, a per-user name in the temp folder.
func DefaultPath() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "apptray.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("apptray-%d.sock", os.Getuid()))
}

// Instance is the apptray that holds the socket.
type Instance struct {
	ln net.Listener
	// Requests receives the line each later apptray sent: its -mode.
	Requests <-chan string
}

// Claim makes this apptray the one that is open, or, when one is open
// already, sends it request (one line, such as "windows").
//
// It returns (nil, nil) when another apptray was open: it has the request,
// and this one should exit. An error means neither worked out (say, the folder
// is not writable); apptray then just runs without the toggle.
func Claim(path, request string) (*Instance, error) {
	if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(time.Second))
		if _, err := fmt.Fprintln(conn, request); err != nil {
			return nil, fmt.Errorf("single instance: telling the open apptray: %w", err)
		}
		return nil, nil
	}
	// Nobody answered: no socket, or one left by a crash. Take its place.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("single instance: %w", err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("single instance: %w", err)
	}
	requests := make(chan string, 4)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return // Release closed the listener
			}
			requests <- readLine(conn)
		}
	}()
	return &Instance{ln: ln, Requests: requests}, nil
}

// readLine is the one line a later apptray sends, or "" if it sent none in
// time. "" is no mode at all, which the open apptray takes as "close".
func readLine(conn net.Conn) string {
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(time.Second))
	line, _ := bufio.NewReader(conn).ReadString('\n')
	return strings.TrimSpace(line)
}

// Release gives up the socket, removing its file, so the next apptray opens
// a window instead of sending to this one.
func (in *Instance) Release() {
	if in != nil {
		in.ln.Close() // a Unix listener removes its socket file on Close
	}
}
