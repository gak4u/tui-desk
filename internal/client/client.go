// Package client attaches the current terminal to the user's desk server,
// starting the server first if it is not running.
package client

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/gak4u/tui-desk/internal/proto"
)

// Run attaches to the desktop and returns when the client detaches or the
// desktop shuts down.
func Run() error {
	in, out := os.Stdin, os.Stdout
	if !term.IsTerminal(int(in.Fd())) {
		return errors.New("desk needs a terminal (with ssh, it is allocated by default; do not pass -T)")
	}
	sock, err := proto.SocketPath()
	if err != nil {
		return err
	}
	conn, r, first, err := attach(sock, out)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := out.Write(first); err != nil {
		return err
	}

	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return err
	}
	restore := func() { _ = term.Restore(int(in.Fd()), state) }
	defer restore()

	winch := make(chan os.Signal, 1)
	signal.Notify(winch, syscall.SIGWINCH)
	defer signal.Stop(winch)
	go func() {
		for range winch {
			if c, r, err := term.GetSize(int(out.Fd())); err == nil {
				_ = proto.Write(conn, proto.Resize, proto.Size(c, r))
			}
		}
	}()

	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := in.Read(buf)
			if n > 0 {
				if proto.Write(conn, proto.Input, buf[:n]) != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	for {
		typ, p, err := proto.Read(r)
		if err != nil {
			restore()
			fmt.Fprint(out, resetTerminal)
			return nil // server went away; nothing more to show
		}
		switch typ {
		case proto.Output:
			if _, err := out.Write(p); err != nil {
				return err
			}
		case proto.Exit:
			restore()
			fmt.Fprint(out, resetTerminal)
			if reason := strings.TrimSpace(string(p)); reason != "" {
				fmt.Fprintln(out, reason)
			}
			return nil
		}
	}
}

// attach connects to the desktop, starting it if needed, and returns its first
// output. A desktop older than this desk with nothing open steps aside
// (proto.Restart), and the new version is started in its place.
func attach(sock string, out *os.File) (net.Conn, *bufio.Reader, []byte, error) {
	for try := 0; ; try++ {
		conn, err := dialOrStart(sock)
		if err != nil {
			return nil, nil, nil, err
		}
		cols, rows, err := term.GetSize(int(out.Fd()))
		if err != nil {
			cols, rows = 80, 24
		}
		env := "TERM=" + os.Getenv("TERM") + "\nCOLORTERM=" + os.Getenv("COLORTERM") + "\nDESK_VERSION=" + proto.Version
		if err := proto.Write(conn, proto.Hello, append(proto.Size(cols, rows), env...)); err != nil {
			conn.Close()
			return nil, nil, nil, err
		}
		r := bufio.NewReaderSize(conn, 64*1024)
		typ, p, err := proto.Read(r)
		if err != nil {
			conn.Close()
			return nil, nil, nil, fmt.Errorf("the desktop did not answer: %w", err)
		}
		switch {
		case typ == proto.Output:
			return conn, r, p, nil
		case typ == proto.Exit && string(p) == proto.Restart && try < 2:
			conn.Close()
			waitGone(sock)
			continue
		case typ == proto.Exit:
			conn.Close()
			return nil, nil, nil, errors.New(strings.TrimSpace(string(p)))
		}
		conn.Close()
		return nil, nil, nil, fmt.Errorf("unexpected message %d from the desktop", typ)
	}
}

// waitGone waits for a desktop that is stopping to release its socket.
func waitGone(sock string) {
	for i := 0; i < 50; i++ {
		c, err := net.Dial("unix", sock)
		if err != nil {
			return
		}
		c.Close()
		time.Sleep(100 * time.Millisecond)
	}
}

// resetTerminal undoes the modes the server turns on, in case it could not.
const resetTerminal = "\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?2004l\x1b[?25h\x1b[0m\x1b[?1049l"

func dialOrStart(sock string) (net.Conn, error) {
	if c, err := net.Dial("unix", sock); err == nil {
		return c, nil
	}
	if err := startServer(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.Dial("unix", sock); err == nil {
			return c, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, fmt.Errorf("desk server did not start; see %s", LogPath())
}

// LogPath is the server's log file.
func LogPath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "desk", "server.log")
}

// startServer runs `desk server` in its own session so it outlives this
// client and the SSH connection that started it.
func startServer() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	logPath := LogPath()
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return err
	}
	logf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	devnull, err := os.Open(os.DevNull)
	if err != nil {
		return err
	}
	defer devnull.Close()
	cmd := exec.Command(self, "server")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = devnull, logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
