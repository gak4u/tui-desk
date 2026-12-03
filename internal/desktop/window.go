package desktop

import (
	"image/color"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
	"tuios.dev/vt"

	"github.com/gak4u/tui-desk/internal/theme"
)

// Window is one app on the desktop: a process on a PTY, and the terminal
// emulator that keeps the screen the process draws.
//
// X, Y, W, H is the outer frame: a one-row title bar, one-cell side borders and
// a one-row bottom border, so the app gets (W-2) x (H-2) cells.
type Window struct {
	ID    int
	Title string
	Icon  string

	X, Y, W, H int
	Minimized  bool
	Maximized  bool
	rel        relRect // where the window sits as a share of the desktop (its normal frame when maximized)
	prefW      int     // the size the app asked for, kept while the desktop has room
	prefH      int

	// Scrollback view: how many lines up from the live screen the window
	// shows (0 is live), and the history length it was last drawn with, so
	// new output does not move what is being read.
	scroll, seenHistory int

	mu   sync.Mutex // guards emu
	emu  *vt.Emulator
	ptmx *os.File
	cmd  *exec.Cmd
	done chan struct{} // closed when the process has exited
}

type rect struct{ X, Y, W, H int }

// Minimum outer size of a window.
const (
	minW = 20
	minH = 5
)

func innerSize(w, h int) (int, int) { return max(1, w-2), max(1, h-2) }

// startWindow starts app in a new window. changed is called (from any
// goroutine) whenever the window's screen changes or its process exits.
func startWindow(id int, app App, r rect, changed func()) (*Window, error) {
	iw, ih := innerSize(r.W, r.H)
	cmd := app.command()
	cmd.Env = appEnv()
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(iw), Rows: uint16(ih)})
	if err != nil {
		return nil, err
	}
	w := &Window{
		ID: id, Title: app.Name, Icon: app.Icon,
		X: r.X, Y: r.Y, W: r.W, H: r.H,
		emu: vt.NewEmulator(iw, ih), ptmx: ptmx, cmd: cmd,
		done: make(chan struct{}),
	}

	// Program output → emulator.
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				w.mu.Lock()
				_, _ = w.emu.Write(buf[:n])
				w.mu.Unlock()
				changed()
			}
			if err != nil {
				return
			}
		}
	}()
	// Emulator replies (cursor reports, encoded mouse, typed keys) → program.
	go func() { _, _ = io.Copy(ptmx, w.emu) }()
	// Process exit closes the window.
	go func() {
		_ = cmd.Wait()
		close(w.done)
		changed()
	}()
	return w, nil
}

// Exited reports whether the window's process has ended.
func (w *Window) Exited() bool {
	select {
	case <-w.done:
		return true
	default:
		return false
	}
}

// Type sends keyboard bytes to the app, as typed.
func (w *Window) Type(p []byte) {
	w.scroll = 0 // typing goes back to the live screen, as in a terminal
	_, _ = w.ptmx.Write(p)
}

// scrollBy moves the scrollback view up (positive) or down by n lines. Only
// the main screen has history; full-screen apps scroll themselves.
func (w *Window) scrollBy(n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.emu.IsAltScreen() {
		w.scroll = 0
		return
	}
	w.seenHistory = w.emu.ScrollbackLen()
	w.scroll = clamp(w.scroll+n, 0, w.seenHistory)
}

// SendMouse forwards a mouse event (in window-content coordinates), encoded the
// way the app asked for.
func (w *Window) SendMouse(m vt.Mouse) {
	w.mu.Lock()
	w.emu.SendMouse(m)
	w.mu.Unlock()
}

// Modes the app has set that change how input is delivered to it.
func (w *Window) modes() (mouse, appCursor, paste bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.emu.HasMouseMode(), w.emu.ApplicationCursorKeys(), w.emu.BracketedPasteEnabled()
}

// allMotion reports whether the app wants every pointer movement (DEC 1003).
func (w *Window) allMotion() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.emu.HasAllMotionMode()
}

func (w *Window) altScreen() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.emu.IsAltScreen()
}

// setFrame moves and resizes the window, resizing the app if its size changed.
func (w *Window) setFrame(r rect) {
	r.W, r.H = max(r.W, minW), max(r.H, minH)
	resized := r.W != w.W || r.H != w.H
	w.X, w.Y, w.W, w.H = r.X, r.Y, r.W, r.H
	if !resized {
		return
	}
	iw, ih := innerSize(r.W, r.H)
	w.mu.Lock()
	w.emu.Resize(iw, ih)
	w.mu.Unlock()
	_ = pty.Setsize(w.ptmx, &pty.Winsize{Cols: uint16(iw), Rows: uint16(ih)})
}

func (w *Window) frame() rect { return rect{w.X, w.Y, w.W, w.H} }

// close asks the app to quit (SIGHUP, as when a terminal closes) and kills it
// if it has not gone after a moment.
func (w *Window) close() {
	if w.cmd.Process == nil {
		return
	}
	pgid := -w.cmd.Process.Pid
	_ = syscall.Kill(pgid, syscall.SIGHUP)
	go func() {
		select {
		case <-w.done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(pgid, syscall.SIGKILL)
		}
	}()
}

// release frees the PTY and emulator once the process is gone.
func (w *Window) release() {
	_ = w.ptmx.Close()
	w.mu.Lock()
	_ = w.emu.Close()
	w.mu.Unlock()
}

// drawContent copies the app's screen into buf at the window's content origin,
// clipped to clip.
func (w *Window) drawContent(buf *uv.RenderBuffer, clip rect) {
	iw, ih := innerSize(w.W, w.H)
	ox, oy := w.X+1, w.Y+1
	w.mu.Lock()
	defer w.mu.Unlock()

	// Scrolled back: the top rows come from the history, the rest from the
	// top of the screen. Lines that arrived since keep the view in place.
	history := 0
	if w.scroll > 0 {
		if w.emu.IsAltScreen() {
			w.scroll = 0
		} else {
			history = w.emu.ScrollbackLen()
			if grew := history - w.seenHistory; grew > 0 {
				w.scroll += grew
			}
			w.scroll = min(w.scroll, history)
			w.seenHistory = history
		}
	}
	for y := 0; y < ih; y++ {
		sy := oy + y
		if sy < clip.Y || sy >= clip.Y+clip.H {
			continue
		}
		var line uv.Line // set when this row is from the history
		row := y
		if w.scroll > 0 {
			if l := history - w.scroll + y; l < history {
				line = w.emu.ScrollbackLine(l)
				if line == nil {
					line = uv.Line{}
				}
			} else {
				row = l - history
			}
		}
		for x := 0; x < iw; {
			sx := ox + x
			var c *uv.Cell
			switch {
			case line == nil:
				c = w.emu.CellAt(x, row)
			case x < len(line):
				c = &line[x]
			}
			cw := 1
			if c != nil && c.Width > 1 {
				cw = c.Width
			}
			if sx >= clip.X && sx+cw <= clip.X+clip.W {
				switch {
				case c == nil || c.Width == 0:
					buf.SetCell(sx, sy, &uv.Cell{Content: " ", Width: 1, Style: style(cur.Text, cur.Base, 0)})
				case x+cw > iw: // a wide glyph that would spill onto the border
					buf.SetCell(sx, sy, themedCell(&uv.Cell{Content: " ", Width: 1, Style: c.Style}))
				default:
					buf.SetCell(sx, sy, themedCell(c))
				}
			}
			x += cw
		}
	}
}

// setTheme gives the app the theme's default colours, which it is told when
// it asks the terminal (OSC 10 and 11). Its sixteen ANSI colours are left as
// indices and coloured by the theme when drawn (see themed), so a theme change
// recolours what is already on screen.
func (w *Window) setTheme(t *theme.Theme) {
	w.mu.Lock()
	w.emu.SetThemeColors(t.Text, t.Base, t.Text, [16]color.Color{})
	w.mu.Unlock()
}

// themed is an app's colour in the current theme: the default colour for
// none, the theme's ANSI colour for one of the sixteen.
func themed(c, def color.Color) color.Color {
	switch v := c.(type) {
	case nil:
		return def
	case ansi.BasicColor:
		if v < 16 {
			return cur.ANSI[v]
		}
	case ansi.IndexedColor:
		if v < 16 {
			return cur.ANSI[v]
		}
	}
	return c
}

func themedCell(c *uv.Cell) *uv.Cell {
	n := *c
	n.Style.Fg = themed(n.Style.Fg, cur.Text)
	n.Style.Bg = themed(n.Style.Bg, cur.Base)
	return &n
}

// cursor returns where the app's cursor is on the desktop, if it is showing.
func (w *Window) cursor() (x, y int, visible bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.emu.IsCursorHidden() || w.scroll > 0 {
		return 0, 0, false
	}
	p := w.emu.CursorPosition()
	iw, ih := innerSize(w.W, w.H)
	if p.X < 0 || p.Y < 0 || p.X >= iw || p.Y >= ih {
		return 0, 0, false
	}
	return w.X + 1 + p.X, w.Y + 1 + p.Y, true
}
