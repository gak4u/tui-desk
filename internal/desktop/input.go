package desktop

import (
	"bytes"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Input handles bytes typed into the client terminal. Mouse events drive the
// window system; keys go to the focused app unless they are desktop hotkeys:
//
//	Ctrl+Space          open or close the Start menu
//	Alt+Tab             bring the next window to the front
//	Alt+F4              close the focused window
//	Menu, Shift+F10     the right-click menu for what is under the pointer
func (d *Desktop) Input(p []byte) {
	buf := append(d.pending, p...)
	d.pending = nil
	for len(buf) > 0 {
		n, ev := d.decoder.Decode(buf)
		if n == 0 {
			d.pending = append([]byte(nil), buf...) // an incomplete sequence; wait for the rest
			return
		}
		raw := buf[:n]
		buf = buf[n:]
		d.event(ev, raw)
	}
}

func (d *Desktop) event(ev uv.Event, raw []byte) {
	switch e := ev.(type) {
	case uv.MultiEvent:
		for _, sub := range e {
			d.event(sub, nil)
		}
	case uv.MouseClickEvent:
		d.track(uv.Mouse(e))
		d.mousePress(uv.Mouse(e))
	case uv.MouseMotionEvent:
		d.track(uv.Mouse(e))
		d.mouseMotion(uv.Mouse(e))
	case uv.MouseReleaseEvent:
		d.track(uv.Mouse(e))
		d.mouseRelease(uv.Mouse(e))
	case uv.MouseWheelEvent:
		d.mouseWheel(uv.Mouse(e))
	case uv.FocusEvent, uv.BlurEvent:
		// The client terminal gained or lost focus; nothing to do.
	case uv.PasteEvent:
		if p := d.pop; p != nil && p.search != nil {
			line, _, _ := strings.Cut(e.Content, "\n")
			d.retype(p, p.search.query+strings.TrimSpace(line))
		} else {
			d.forward(raw)
		}
	case uv.PasteStartEvent, uv.PasteEndEvent:
		if w := d.Focused(); w != nil && d.pop == nil {
			if _, _, paste := w.modes(); paste {
				w.Type(raw)
			}
		}
	case uv.KeyPressEvent:
		d.key(uv.Key(e), raw)
	default:
		d.forward(raw)
	}
}

func (d *Desktop) track(m uv.Mouse) { d.hoverX, d.hoverY = m.X, m.Y }

func (d *Desktop) key(k uv.Key, raw []byte) {
	switch {
	case k.Code == uv.KeySpace && k.Mod == uv.ModCtrl, len(raw) == 1 && raw[0] == 0:
		d.openPopup(d.startMenu())
		return
	case k.Code == uv.KeyMenu || (k.Code == uv.KeyF10 && k.Mod == uv.ModShift):
		d.menuKey()
		return
	case d.pop != nil:
		d.popupKey(k)
		return
	case d.shortcutKey(k):
		return
	case k.Code == uv.KeyTab && k.Mod == uv.ModAlt:
		d.cycle()
		return
	case (k.Code == uv.KeyPgUp || k.Code == uv.KeyPgDown) && k.Mod == uv.ModShift && d.Focused() != nil && !d.Focused().altScreen():
		w := d.Focused()
		_, ih := innerSize(w.W, w.H)
		if k.Code == uv.KeyPgUp {
			w.scrollBy(ih - 1)
		} else {
			w.scrollBy(-(ih - 1))
		}
		return
	case k.Code == uv.KeyF4 && k.Mod == uv.ModAlt:
		if w := d.Focused(); w != nil {
			d.closeWindow(w)
		}
		return
	}
	d.forward(raw)
}

// forward sends raw input to the focused app. The client terminal encodes
// cursor keys for its own mode, so they are re-encoded for an app that turned
// on application cursor keys (DECCKM), as vim and less do.
func (d *Desktop) forward(raw []byte) {
	w := d.Focused()
	if w == nil || d.pop != nil || len(raw) == 0 {
		return
	}
	if _, appCursor, _ := w.modes(); appCursor && len(raw) == 3 && raw[0] == 0x1b && raw[1] == '[' &&
		bytes.IndexByte([]byte("ABCDHF"), raw[2]) >= 0 {
		raw = []byte{0x1b, 'O', raw[2]}
	}
	w.Type(raw)
}

// Window parts a pointer can be over.
type part int

const (
	partNone part = iota
	partTitle
	partMin
	partMax
	partClose
	partContent
	partEdge
)

// hit finds the top window under (x, y) and which part of it is there.
func (d *Desktop) hit(x, y int) (*Window, part) {
	if y >= d.h-1 {
		return nil, partNone // the taskbar
	}
	w := d.topAt(x, y)
	if w == nil {
		return nil, partNone
	}
	if y == w.Y {
		minX, maxX, closeX := titleButtons(w)
		switch {
		case x >= minX && x < minX+btnW:
			return w, partMin
		case x >= maxX && x < maxX+btnW:
			return w, partMax
		case x >= closeX && x < closeX+btnW:
			return w, partClose
		}
		return w, partTitle
	}
	if x == w.X || x == w.X+w.W-1 || y == w.Y+w.H-1 {
		return w, partEdge
	}
	return w, partContent
}

func (d *Desktop) mousePress(m uv.Mouse) {
	x, y := m.X, m.Y

	// Ctrl+click is a right-click, as on a Mac: for terminals that keep the
	// right button for their own menu (iTerm2 can be set to pass Ctrl+click
	// on). An app that uses the mouse still gets its Ctrl+click.
	if m.Button == uv.MouseLeft && m.Mod.Contains(uv.ModCtrl) {
		w, p := d.hit(x, y)
		appMouse := false
		if w != nil && p == partContent && d.pop == nil {
			appMouse, _, _ = w.modes()
		}
		if !appMouse {
			m.Button = uv.MouseRight
		}
	}

	// An open popup takes the click: choose an item, or close when clicked outside.
	if p := d.pop; p != nil {
		if inside(x, y, p.r) {
			i := p.rowOf(x, y)
			switch {
			case m.Button == uv.MouseRight && p.selectable(i) && p.entries[i].app != nil:
				d.openPopup(d.appMenu(*p.entries[i].app, x, y))
			case m.Button == uv.MouseLeft || m.Button == uv.MouseRight:
				d.choose(i)
			}
			return
		}
		d.pop = nil
		if y == d.h-1 && d.taskbarKind(x) == p.kind {
			return // clicking the opener again closes it
		}
		if m.Button != uv.MouseRight {
			return // a click outside only dismisses the popup
		}
	}

	if y == d.h-1 {
		d.taskbarClick(x, m.Button)
		return
	}

	w, p := d.hit(x, y)
	if w == nil {
		if i := d.shortcutAt(x, y); i >= 0 {
			d.shortcutPress(i, m)
			return
		}
		d.selTile = -1
		if m.Button == uv.MouseRight {
			d.openPopup(d.desktopMenu(x, y))
		}
		return
	}
	d.selTile = -1

	if m.Button == uv.MouseRight {
		if p == partContent {
			if mouse, _, _ := w.modes(); mouse {
				d.raise(w)
				d.capture = w
				w.SendMouse(uv.MouseClickEvent(d.local(w, m)))
				return
			}
		}
		d.raise(w)
		d.openPopup(d.windowMenu(w, x, y+1))
		return
	}

	if w != d.Focused() {
		d.raise(w)
	}
	switch p {
	case partMin:
		d.minimize(w)
	case partMax:
		d.toggleMaximize(w)
	case partClose:
		d.closeWindow(w)
	case partTitle:
		if m.Button != uv.MouseLeft {
			return
		}
		if d.doubleClick(x, y) {
			d.toggleMaximize(w)
			return
		}
		if w.Maximized { // dragging a maximized window restores it under the pointer
			w.Maximized = false
			r := d.fromRel(w)
			r.X, r.Y = x-r.W/2, y
			d.place(w, r)
		}
		d.drag = &drag{win: w, kind: dragMove, offX: x - w.X, offY: y - w.Y}
	case partEdge:
		if m.Button != uv.MouseLeft || w.Maximized {
			return
		}
		d.drag = &drag{
			win: w, kind: dragResize, start: w.frame(), startX: x, startY: y,
			left: x == w.X, right: x == w.X+w.W-1, bottom: y == w.Y+w.H-1,
		}
	case partContent:
		if mouse, _, _ := w.modes(); mouse {
			d.capture = w
			w.SendMouse(uv.MouseClickEvent(d.local(w, m)))
		}
	}
}

func (d *Desktop) mouseMotion(m uv.Mouse) {
	if p := d.pop; p != nil {
		if i := p.rowOf(m.X, m.Y); p.selectable(i) {
			p.sel = i
		}
		return
	}
	if dr := d.drag; dr != nil {
		a := d.area()
		w := dr.win
		// Windows stay on the desktop: a move stops at the edges, and a
		// resize grows only up to them.
		switch dr.kind {
		case dragMove:
			f := w.frame()
			f.X, f.Y = m.X-dr.offX, m.Y-dr.offY
			d.place(w, f)
		case dragResize:
			s := dr.start
			f := s
			dx, dy := m.X-dr.startX, m.Y-dr.startY
			if dr.right {
				f.W = clamp(s.W+dx, minW, a.W-s.X)
			}
			if dr.left {
				f.X = clamp(s.X+dx, 0, s.X+s.W-minW)
				f.W = s.X + s.W - f.X
			}
			if dr.bottom {
				f.H = clamp(s.H+dy, minH, a.H-s.Y)
			}
			d.place(w, f)
		}
		return
	}
	if w := d.capture; w != nil {
		w.SendMouse(uv.MouseMotionEvent(d.local(w, m)))
		return
	}
	// Plain pointer movement: apps that track all motion (hover effects) get it.
	if m.Button == uv.MouseNone {
		if w, p := d.hit(m.X, m.Y); w != nil && p == partContent && w == d.Focused() && w.allMotion() {
			w.SendMouse(uv.MouseMotionEvent(d.local(w, m)))
		}
	}
}

func (d *Desktop) mouseRelease(m uv.Mouse) {
	d.drag = nil
	if w := d.capture; w != nil {
		w.SendMouse(uv.MouseReleaseEvent(d.local(w, m)))
		d.capture = nil
	}
}

// mouseWheel scrolls the window under the pointer: apps that track the mouse
// get the wheel; full-screen apps that do not (less, man) get arrow keys.
func (d *Desktop) mouseWheel(m uv.Mouse) {
	if d.pop != nil {
		return
	}
	w, p := d.hit(m.X, m.Y)
	if w == nil || p != partContent {
		return
	}
	mouse, appCursor, _ := w.modes()
	switch {
	case mouse:
		w.SendMouse(uv.MouseWheelEvent(d.local(w, m)))
	case !w.altScreen(): // a shell or a program printing: scroll its history
		if m.Button == uv.MouseWheelUp {
			w.scrollBy(3)
		} else {
			w.scrollBy(-3)
		}
	case w.altScreen():
		key := []byte("\x1b[A")
		if m.Button == uv.MouseWheelDown {
			key = []byte("\x1b[B")
		}
		if appCursor {
			key[1] = 'O'
		}
		w.Type(bytes.Repeat(key, 3))
	}
}

// local converts a desktop mouse position to the window's content cells.
func (d *Desktop) local(w *Window, m uv.Mouse) uv.Mouse {
	iw, ih := innerSize(w.W, w.H)
	m.X = clamp(m.X-w.X-1, 0, iw-1)
	m.Y = clamp(m.Y-w.Y-1, 0, ih-1)
	return m
}

// taskbarKind says which taskbar control is at x: "start", "cpu", "net", "clock",
// "task" or "".
func (d *Desktop) taskbarKind(x int) string {
	if x < ansi.StringWidth(startLabel()) {
		return "start"
	}
	for _, it := range d.trayItems() {
		if x >= it.x && x < it.x+it.w {
			return it.kind
		}
	}
	for _, b := range d.taskButtons() {
		if x >= b.x && x < b.x+b.w {
			return "task"
		}
	}
	return ""
}

func (d *Desktop) taskbarClick(x int, button uv.MouseButton) {
	switch d.taskbarKind(x) {
	case "start":
		d.openPopup(d.startMenu())
		return
	case "net":
		for _, it := range d.trayItems() {
			if it.kind == "net" {
				d.RefreshNet()
				d.openPopup(d.netPanel(it.x + it.w))
			}
		}
		return
	case "clock":
		d.openPopup(d.clockPanel())
		return
	case "cpu":
		for _, it := range d.trayItems() {
			if it.kind == "cpu" {
				d.openPopup(d.systemPanel(it.x + it.w))
			}
		}
		return
	}
	for _, b := range d.taskButtons() {
		if x < b.x || x >= b.x+b.w {
			continue
		}
		w := b.win
		if button == uv.MouseRight {
			p := d.windowMenu(w, b.x, 0)
			p.r.Y = d.h - 1 - p.r.H
			d.openPopup(p)
			return
		}
		switch {
		case w.Minimized:
			d.raise(w)
		case w == d.Focused():
			d.minimize(w)
		default:
			d.raise(w)
		}
		return
	}
}

// menuKey opens, from the keyboard, the menu a right-click would: for what is
// under the pointer (a window, a shortcut, a taskbar button, the desktop), or
// for the selected Start menu result. Terminals that do not pass the right
// button on still get every menu this way.
func (d *Desktop) menuKey() {
	if p := d.pop; p != nil {
		if p.selectable(p.sel) && p.entries[p.sel].app != nil {
			d.openPopup(d.appMenu(*p.entries[p.sel].app, p.r.X+2, p.r.Y+2+p.sel))
		}
		return
	}
	x, y := d.hoverX, d.hoverY
	if x < 0 || y < 0 || x >= d.w || y >= d.h {
		x, y = d.w/2, d.h/2
		if w := d.Focused(); w != nil {
			x, y = w.X+2, w.Y
		}
	}
	if y == d.h-1 {
		d.taskbarClick(x, uv.MouseRight)
		return
	}
	if w, _ := d.hit(x, y); w != nil {
		d.raise(w)
		d.openPopup(d.windowMenu(w, x, y+1))
		return
	}
	if i := d.shortcutAt(x, y); i >= 0 {
		d.selTile = i
		d.openPopup(d.appMenu(d.desk[i], x, y))
		return
	}
	d.openPopup(d.desktopMenu(x, y))
}

func (d *Desktop) doubleClick(x, y int) bool {
	now := time.Now()
	dbl := now.Sub(d.click.at) < 400*time.Millisecond && d.click.x == x && d.click.y == y
	d.click = lastClick{now, x, y}
	if dbl {
		d.click = lastClick{}
	}
	return dbl
}
