// Package proto is the wire format between the desk client and the desk server.
//
// The client is a thin relay: it sends the terminal's size and raw input bytes,
// and writes whatever the server renders. Every message is a 1-byte type, a
// 4-byte big-endian length and the payload.
package proto

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// Message types.
const (
	Hello  byte = 1 // client→server: size, then the client's environment (TERM, COLORTERM)
	Input  byte = 2 // client→server: raw bytes typed into the client terminal
	Resize byte = 3 // client→server: new size
	Output byte = 4 // server→client: bytes to write to the client terminal
	Exit   byte = 5 // server→client: the session is over for this client; payload is a reason
)

const maxPayload = 16 << 20

// Write sends one message.
func Write(w io.Writer, typ byte, payload []byte) error {
	var hdr [5]byte
	hdr[0] = typ
	binary.BigEndian.PutUint32(hdr[1:], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// Read receives one message.
func Read(r *bufio.Reader) (byte, []byte, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(hdr[1:])
	if n > maxPayload {
		return 0, nil, errors.New("proto: message too large")
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		return 0, nil, err
	}
	return hdr[0], p, nil
}

// Size encodes a terminal size.
func Size(cols, rows int) []byte {
	var b [4]byte
	binary.BigEndian.PutUint16(b[0:], uint16(cols))
	binary.BigEndian.PutUint16(b[2:], uint16(rows))
	return b[:]
}

// ParseSize decodes a terminal size from the start of p.
func ParseSize(p []byte) (cols, rows int, ok bool) {
	if len(p) < 4 {
		return 0, 0, false
	}
	return int(binary.BigEndian.Uint16(p[0:])), int(binary.BigEndian.Uint16(p[2:])), true
}

// Restart is the Exit reason a desktop sends when it is older than the desk
// attaching and has no windows open: it stops, and the client starts the new
// version in its place.
const Restart = "\x00restart"

// Version is desk's version, set by main. The client sends it when it
// attaches, so a desktop started by an older desk can say it needs a restart.
var Version string

// SocketPath is where this user's desk server listens. The directory is private
// to the user (0700).
func SocketPath() (string, error) {
	dir := filepath.Join(os.TempDir(), "desk-"+strconv.Itoa(os.Getuid()))
	// A socket path is limited to about 100 bytes (104 on macOS); a deep
	// XDG_RUNTIME_DIR would make the server unable to listen.
	if x := os.Getenv("XDG_RUNTIME_DIR"); x != "" && len(filepath.Join(x, "desk", "desk.sock")) < 100 {
		dir = filepath.Join(x, "desk")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "desk.sock"), nil
}
