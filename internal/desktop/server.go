package desktop

import (
	"bufio"
	"bytes"
	"errors"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/gak4u/tui-desk/internal/config"
	"github.com/gak4u/tui-desk/internal/proto"
)

// The terminal modes a client runs in while attached: alternate screen,
// mouse reporting of clicks, drags and plain movement (for hover) in SGR form,
// bracketed paste.
const (
	attachSeq = "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1003h\x1b[?1006h\x1b[?2004h"
	detachSeq = "\x1b[?2004l\x1b[?1006l\x1b[?1003l\x1b[?1000l\x1b[0m\x1b[?25h\x1b[?1049l"
)

const frameInterval = time.Second / 60

type client struct {
	conn net.Conn
	r    *uv.TerminalRenderer
	out  *bytes.Buffer
	full bool // next frame redraws everything
}

type event struct {
	kind  byte // proto message type, or evAttach / evGone
	conn  net.Conn
	p     []byte
	hello []byte
}

const (
	evAttach byte = 100
	evGone   byte = 101
)

type server struct {
	ln       net.Listener
	sock     string
	desk     *Desktop
	cl       *client
	events   chan event
	wake     chan struct{}
	stopping bool
}

// Serve runs the desktop server until the desktop is shut down.
func Serve() error {
	sock, err := proto.SocketPath()
	if err != nil {
		return err
	}
	if c, err := net.Dial("unix", sock); err == nil {
		c.Close()
		return errors.New("a desk server is already running for this user")
	}
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	_ = os.Chmod(sock, 0o600)

	s := &server{ln: ln, sock: sock, events: make(chan event, 256), wake: make(chan struct{}, 1)}
	s.desk = New(s.notify)
	s.desk.OnLogout = s.logout
	s.desk.OnShutdown = s.shutdown
	go s.accept()
	log.Printf("desk server listening on %s", sock)
	s.loop()
	_ = os.Remove(sock)
	log.Printf("desk server stopped")
	return nil
}

func (s *server) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *server) accept() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.read(conn)
	}
}

// read turns one client connection's messages into events for the loop.
func (s *server) read(conn net.Conn) {
	r := bufio.NewReader(conn)
	typ, p, err := proto.Read(r)
	if err != nil || typ != proto.Hello {
		conn.Close()
		return
	}
	s.events <- event{kind: evAttach, conn: conn, hello: p}
	for {
		typ, p, err := proto.Read(r)
		if err != nil {
			s.events <- event{kind: evGone, conn: conn}
			return
		}
		s.events <- event{kind: typ, conn: conn, p: p}
	}
}

func (s *server) loop() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var last time.Time
	lastMinute := -1
	dirty := true
	frame := time.NewTimer(time.Hour)

	for {
		select {
		case ev := <-s.events:
			s.handle(ev)
			dirty = true
		case <-s.wake:
			s.desk.Reap()
			dirty = true
		case now := <-tick.C:
			if m := now.Minute(); m != lastMinute {
				lastMinute = m
				dirty = true
			}
			if s.desk.notice != "" {
				dirty = true
			}
			if config.Refresh() { // Settings changed the theme, wallpaper or icons
				s.desk.ApplyConfig()
				if s.cl != nil {
					s.cl.full = true
				}
			}
			s.desk.RefreshShortcuts() // the desktop file may be edited by hand
			s.desk.SampleSystem()     // the tray's CPU meter
			dirty = true
			if s.desk.pop != nil && s.desk.pop.kind == "cpu" {
				s.desk.refreshSystemPanel()
			}
			if now.Second()%5 == 0 { // the tray's network status
				s.desk.RefreshNet()
				dirty = true
			}
		case <-frame.C:
		}

		if s.stopping {
			s.desk.Reap()
			if s.desk.Empty() {
				return
			}
			continue
		}
		if dirty && s.cl != nil {
			if wait := frameInterval - time.Since(last); wait > 0 {
				frame.Reset(wait)
				continue
			}
			s.render()
			last = time.Now()
			dirty = false
		}
	}
}

func (s *server) handle(ev event) {
	switch ev.kind {
	case evAttach:
		s.attach(ev.conn, ev.hello)
	case evGone:
		if s.cl != nil && s.cl.conn == ev.conn {
			s.cl = nil
		}
		ev.conn.Close()
	case proto.Input:
		if s.cl != nil && s.cl.conn == ev.conn {
			s.desk.Input(ev.p)
		}
	case proto.Resize:
		if s.cl != nil && s.cl.conn == ev.conn {
			if c, r, ok := proto.ParseSize(ev.p); ok {
				s.desk.Resize(c, r)
				s.cl.r.Resize(c, r)
				s.cl.full = true
			}
		}
	}
}

// attach makes conn the desktop's client. A desktop shows on one terminal at a
// time, so a client already attached is sent away.
func (s *server) attach(conn net.Conn, hello []byte) {
	if s.cl != nil {
		s.send(s.cl, detachSeq)
		_ = proto.Write(s.cl.conn, proto.Exit, []byte("desk: the desktop was opened from another terminal."))
		s.cl.conn.Close()
	}
	cols, rows, ok := proto.ParseSize(hello)
	if !ok {
		cols, rows = 80, 24
	}
	env := strings.Split(string(hello[min(4, len(hello)):]), "\n")
	out := new(bytes.Buffer)
	r := uv.NewTerminalRenderer(out, env)
	r.SetColorProfile(profileFor(env))
	r.SetFullscreen(true)
	r.Resize(cols, rows)
	s.cl = &client{conn: conn, r: r, out: out, full: true}
	s.desk.Resize(cols, rows)
	s.desk.hoverX, s.desk.hoverY = -1, -1 // the new terminal's pointer is not known yet
	for _, kv := range env {
		// The desk binary was updated since this desktop started. With nothing
		// open, step aside so the client starts the new version; otherwise say
		// how to update (the desktop keeps running so its apps do).
		v, ok := strings.CutPrefix(kv, "DESK_VERSION=")
		if !ok || v == "" || v == proto.Version {
			continue
		}
		if s.desk.Empty() {
			log.Printf("desk %s attached and nothing is open: stopping so it can start", v)
			_ = s.ln.Close()
			_ = os.Remove(s.sock)
			_ = proto.Write(conn, proto.Exit, []byte(proto.Restart))
			conn.Close()
			s.cl = nil
			s.stopping = true
			return
		}
		s.desk.sayFor("desk "+v+" is installed; this desktop runs "+proto.Version+
			". To update: Start ▸ Shut down desktop, then run desk again.", time.Minute)
	}
	s.send(s.cl, attachSeq)
	log.Printf("client attached (%dx%d, %s)", cols, rows, strings.Join(env, " "))
}

// profileFor picks the colour depth from the client's TERM and COLORTERM. The
// renderer cannot detect it: it writes to a buffer, not a terminal.
func profileFor(env []string) colorprofile.Profile {
	var term, colorterm string
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "TERM="); ok {
			term = v
		}
		if v, ok := strings.CutPrefix(kv, "COLORTERM="); ok {
			colorterm = v
		}
	}
	switch {
	case colorterm == "truecolor" || colorterm == "24bit" || strings.Contains(term, "direct") ||
		strings.Contains(term, "kitty") || strings.Contains(term, "ghostty") || strings.Contains(term, "wezterm"):
		return colorprofile.TrueColor
	case strings.Contains(term, "256color"):
		return colorprofile.ANSI256
	default:
		return colorprofile.ANSI
	}
}

func (s *server) render() {
	c := s.cl
	buf := uv.NewRenderBuffer(s.desk.w, s.desk.h)
	cx, cy, cursor := s.desk.Render(buf)
	if c.full {
		c.r.Redraw(buf)
		c.full = false
	} else {
		c.r.Render(buf)
	}
	if cursor {
		c.r.MoveTo(cx, cy)
		_, _ = c.r.WriteString("\x1b[?25h")
	} else {
		_, _ = c.r.WriteString("\x1b[?25l")
	}
	_ = c.r.Flush()
	if c.out.Len() > 0 {
		if err := proto.Write(c.conn, proto.Output, c.out.Bytes()); err != nil {
			s.cl = nil
		}
		c.out.Reset()
	}
}

func (s *server) send(c *client, seq string) {
	_ = proto.Write(c.conn, proto.Output, []byte(seq))
}

// logout detaches the client; the desktop and its apps keep running.
func (s *server) logout() {
	if s.cl == nil {
		return
	}
	s.send(s.cl, detachSeq)
	_ = proto.Write(s.cl.conn, proto.Exit, []byte("Logged out. Your apps are still running: log in again to return to them."))
	s.cl.conn.Close()
	s.cl = nil
}

// shutdown closes every app and stops the server once they are gone.
func (s *server) shutdown() {
	if s.cl != nil {
		s.send(s.cl, detachSeq)
		_ = proto.Write(s.cl.conn, proto.Exit, []byte("Desktop shut down."))
		s.cl.conn.Close()
		s.cl = nil
	}
	_ = s.ln.Close()
	s.stopping = true
	s.desk.CloseAll()
	go func() { // stop waiting after a few seconds even if an app ignores SIGHUP and SIGKILL
		time.Sleep(4 * time.Second)
		os.Remove(s.sock)
		os.Exit(0)
	}()
}
