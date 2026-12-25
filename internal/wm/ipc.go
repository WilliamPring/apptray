package wm

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

// The two i3 IPC messages apptray sends. sway speaks the same protocol.
const (
	msgRunCommand = 0
	msgGetTree    = 4
)

// ipcMagic starts every i3 IPC message, both ways.
const ipcMagic = "i3-ipc"

// socketPath is the window manager's IPC socket: sway's $SWAYSOCK, else
// i3's $I3SOCK, which i3 sets for every program it starts. "" when neither
// is set, and the only way left is to ask i3-msg, which finds the socket on
// the X server.
func socketPath() string {
	if p := os.Getenv("SWAYSOCK"); p != "" {
		return p
	}
	return os.Getenv("I3SOCK")
}

// ask sends one message to the window manager and returns its reply.
//
// It talks to the IPC socket itself when it knows where it is: starting
// i3-msg to do the same costs a new process, a few milliseconds that
// apptray would spend before showing its window and again after every
// Enter. Without the socket, or when it does not answer, i3-msg (or
// swaymsg) is the way.
func ask(msgType uint32, payload string) ([]byte, error) {
	if path := socketPath(); path != "" {
		if reply, err := askSocket(path, msgType, payload); err == nil {
			return reply, nil
		}
	}
	args := []string{payload}
	if msgType == msgGetTree {
		args = []string{"-t", "get_tree"}
	}
	out, err := exec.Command(msgCommand(), args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	return out, err
}

// askSocket is one request and its reply over the IPC socket at path.
//
// A message is the magic string, the payload's length and the message type
// (each a 32-bit integer in the machine's own byte order), then the payload.
// The reply has the same shape.
func askSocket(path string, msgType uint32, payload string) ([]byte, error) {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))

	msg := make([]byte, 0, len(ipcMagic)+8+len(payload))
	msg = append(msg, ipcMagic...)
	msg = binary.NativeEndian.AppendUint32(msg, uint32(len(payload)))
	msg = binary.NativeEndian.AppendUint32(msg, msgType)
	msg = append(msg, payload...)
	if _, err := conn.Write(msg); err != nil {
		return nil, err
	}

	header := make([]byte, len(ipcMagic)+8)
	if _, err := io.ReadFull(conn, header); err != nil {
		return nil, err
	}
	if string(header[:len(ipcMagic)]) != ipcMagic {
		return nil, errors.New("not an i3 IPC reply")
	}
	size := binary.NativeEndian.Uint32(header[len(ipcMagic):])
	if got := binary.NativeEndian.Uint32(header[len(ipcMagic)+4:]); got != msgType {
		return nil, fmt.Errorf("i3 IPC: reply of type %d to a message of type %d", got, msgType)
	}
	reply := make([]byte, size)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return nil, err
	}
	return reply, nil
}

// command runs an i3 command, such as "[con_id=8] focus", and reports the
// first failure i3 reports. doing says what for, in the error.
func command(doing, cmd string) error {
	reply, err := ask(msgRunCommand, cmd)
	if err != nil {
		return fmt.Errorf("%s: %w", doing, err)
	}
	return commandError(doing, reply)
}

// commandError reads a RUN_COMMAND reply: one result per command run,
// [{"success":true}] or [{"success":false,"error":"..."}].
func commandError(doing string, reply []byte) error {
	var results []struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(reply, &results); err != nil {
		return fmt.Errorf("%s: reading the window manager's reply: %w", doing, err)
	}
	for _, r := range results {
		if !r.Success {
			return fmt.Errorf("%s: %s", doing, r.Error)
		}
	}
	return nil
}
