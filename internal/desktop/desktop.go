// Package desktop is the desk window system: floating windows that each run an
// app on a PTY, a taskbar along the bottom with a Start button, and a Start
// menu. All state lives on one goroutine (the server loop); window goroutines
// only signal that something changed.
package desktop

import (
	"math"
	"os"
	"os/user"
	"time"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/gak4u/tui-desk/internal/config"
	"github.com/gak4u/tui-desk/internal/sys"
	"github.com/gak4u/tui-desk/internal/theme"
)

// Desktop is the window system's state.
type Desktop struct {
	w, h    int
	windows []*Window // stacking order: bottom first, top (focused) last
	nextID  int
	apps    []App
	cascade int

	wallStyle string     // the wallpaper style from the preferences
	wall      *wallpaper // the wallpaper painted for the current theme, style and size

	desk      []App     // desktop shortcuts
	deskStamp time.Time // when the shortcuts file last changed
	selTile   int       // the selected shortcut, -1 for none
	lastTile  tileClick // for double-clicks on shortcuts

	pop            *popup // the open popup (Start menu, right-click menu, tray panel)
	net            sys.Net
	cpuPrev        sys.CPUTimes
	cpu            []float64 // busy %: all CPUs, then each core
	cpuHist        []float64 // recent totals, for the tray sparkline
	mem            sys.Mem
	hoverX, hoverY int // last pointer position, for hover highlights

	drag    *drag
	capture *Window // window receiving a mouse drag that started in its content
	click   lastClick
	pending []byte // input bytes that end mid-sequence
	decoder uv.EventDecoder

	host, user string
	notice     string // one-line message shown on the desktop (e.g. an app failed to start)
	noticeAt   time.Time
	noticeFor  time.Duration

	changed    func()
	OnLogout   func()
	OnShutdown func()
}

type dragKind int

const (
	dragMove dragKind = iota
	dragResize
)

type drag struct {
	win            *Window
	kind           dragKind
	offX, offY     int  // pointer offset from the frame origin (move)
	left, right    bool // which edges a resize moves
	bottom         bool
	start          rect
	startX, startY int
}

type lastClick struct {
	at   time.Time
	x, y int
}

// New makes an empty desktop. changed is called from any goroutine when a
// window's content changes or its app exits.
func New(changed func()) *Desktop {
	d := &Desktop{w: 80, h: 24, apps: loadApps(), changed: changed, hoverX: -1, hoverY: -1, selTile: -1, lastTile: tileClick{i: -1}}
	d.loadShortcuts()
	d.ApplyConfig()
	d.RefreshNet()
	d.SampleSystem()
	d.host, _ = os.Hostname()
	if u, err := user.Current(); err == nil {
		d.user = u.Username
	}
	return d
}

// ApplyConfig puts the user's preferences (theme, wallpaper, icons) into
// effect, on the desktop and in the apps already open.
func (d *Desktop) ApplyConfig() {
	c := config.Get()
	applyTheme(theme.ByID(c.Theme))
	d.wallStyle = c.Wallpaper
	d.wall = nil
	for _, w := range d.windows {
		w.setTheme(cur)
	}
}

// Size of the desktop area above the taskbar.
func (d *Desktop) area() rect { return rect{0, 0, d.w, max(1, d.h-1)} }

// Resize follows the client terminal's size. Windows keep their place as a
// share of the screen, so the layout scales with the terminal it is shown on.
func (d *Desktop) Resize(w, h int) {
	d.w, d.h = max(w, 20), max(h, 6)
	d.pop = nil  // popups are placed for the old size
	d.drag = nil // so is a move or resize in progress
	for _, win := range d.windows {
		if win.Maximized {
			win.setFrame(d.area())
		} else {
			win.setFrame(d.fromRel(win))
		}
	}
}

// relRect is a frame as fractions of the desktop area: left, top, right, bottom.
type relRect struct{ x0, y0, x1, y1 float64 }

func (d *Desktop) toRel(r rect) relRect {
	a := d.area()
	fw, fh := float64(a.W), float64(a.H)
	return relRect{float64(r.X) / fw, float64(r.Y) / fh, float64(r.X+r.W) / fw, float64(r.Y+r.H) / fh}
}

// fromRel is win's normal frame at the current desktop size. An app that asked
// for a size is not scaled below it while the desktop has room.
func (d *Desktop) fromRel(win *Window) rect {
	a := d.area()
	fw, fh := float64(a.W), float64(a.H)
	x0, x1 := int(math.Round(win.rel.x0*fw)), int(math.Round(win.rel.x1*fw))
	y0, y1 := int(math.Round(win.rel.y0*fh)), int(math.Round(win.rel.y1*fh))
	r := rect{x0, y0, x1 - x0, y1 - y0}
	r.W = max(r.W, min(win.prefW, a.W))
	r.H = max(r.H, min(win.prefH, a.H))
	return d.fit(r)
}

// fit keeps a frame on the desktop: no larger than the area above the taskbar,
// and wholly inside it.
func (d *Desktop) fit(r rect) rect {
	a := d.area()
	r.W = clamp(r.W, min(minW, a.W), a.W)
	r.H = clamp(r.H, min(minH, a.H), a.H)
	r.X = clamp(r.X, 0, a.W-r.W)
	r.Y = clamp(r.Y, 0, a.H-r.H)
	return r
}

// place moves and resizes a window that is not maximized, kept on the desktop,
// and remembers the place for when the desktop size changes.
func (d *Desktop) place(win *Window, r rect) {
	r = d.fit(r)
	win.setFrame(r)
	win.rel = d.toRel(r)
}

// Focused is the window that receives the keyboard: the top visible one.
func (d *Desktop) Focused() *Window {
	for i := len(d.windows) - 1; i >= 0; i-- {
		if !d.windows[i].Minimized {
			return d.windows[i]
		}
	}
	return nil
}

// Open starts an app in a new window on top of the others.
func (d *Desktop) Open(app App) {
	a := d.area()
	w := clamp(a.W*3/5, min(60, a.W), a.W)
	h := clamp(a.H*3/5, min(16, a.H), a.H)
	if app.W > 0 {
		w = min(app.W, a.W)
	}
	if app.H > 0 {
		h = min(app.H, a.H)
	}
	step := d.cascade % 8
	d.cascade++
	x := clamp(4+step*3, 0, max(0, a.W-w))
	y := clamp(1+step*2, 0, max(0, a.H-h))
	d.nextID++
	win, err := startWindow(d.nextID, app, rect{x, y, w, h}, d.changed)
	if err != nil {
		d.say("Could not start " + app.Name + ": " + err.Error())
		return
	}
	win.prefW, win.prefH = app.W, app.H
	win.setTheme(cur)
	win.rel = d.toRel(win.frame())
	d.windows = append(d.windows, win)
}

// raise brings win to the top, restoring it if it was minimized. The top
// window has the keyboard.
func (d *Desktop) raise(win *Window) {
	win.Minimized = false
	for i, w := range d.windows {
		if w == win {
			d.windows = append(append(d.windows[:i:i], d.windows[i+1:]...), win)
			return
		}
	}
}

func (d *Desktop) minimize(win *Window) {
	win.Minimized = true
	if d.capture == win {
		d.capture = nil
	}
}

func (d *Desktop) toggleMaximize(win *Window) {
	if win.Maximized {
		win.Maximized = false
		win.setFrame(d.fromRel(win))
		return
	}
	win.Maximized = true
	win.setFrame(d.area())
}

func (d *Desktop) closeWindow(win *Window) { win.close() }

// cycle brings the bottom-most window to the top (Alt+Tab).
func (d *Desktop) cycle() {
	if len(d.windows) > 1 {
		d.raise(d.windows[0])
	}
}

// Reap removes windows whose app has exited. It reports whether any went.
func (d *Desktop) Reap() bool {
	kept := d.windows[:0]
	gone := false
	for _, w := range d.windows {
		if w.Exited() {
			w.release()
			if d.capture == w {
				d.capture = nil
			}
			if d.drag != nil && d.drag.win == w {
				d.drag = nil
			}
			gone = true
			continue
		}
		kept = append(kept, w)
	}
	d.windows = kept
	return gone
}

// CloseAll asks every app to quit (desktop shutdown).
func (d *Desktop) CloseAll() {
	for _, w := range d.windows {
		w.close()
	}
}

// Empty reports whether no windows are left.
func (d *Desktop) Empty() bool { return len(d.windows) == 0 }

func (d *Desktop) say(msg string) { d.sayFor(msg, 8*time.Second) }

// sayFor shows msg on the desktop for a while.
func (d *Desktop) sayFor(msg string, dur time.Duration) {
	d.notice, d.noticeAt, d.noticeFor = msg, time.Now(), dur
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return max(lo, min(v, hi))
}
