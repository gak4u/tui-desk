package desktop

import (
	"fmt"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/gak4u/tui-desk/internal/config"
	"github.com/gak4u/tui-desk/internal/icons"
)

// startLabel is the Start button's face.
func startLabel() string { return icons.Get().Start }

const (
	btnW     = 3 // each title-bar button is three cells wide
	btnsW    = 3 * btnW
	taskMaxW = 24
)

// Render draws the whole desktop into buf and says where the terminal cursor
// belongs (the focused app's cursor), if anywhere.
func (d *Desktop) Render(buf *uv.RenderBuffer) (cx, cy int, cursor bool) {
	a := d.area()
	d.drawWallpaper(buf)
	if d.allMinimized() && config.Get().Welcome != "hide" {
		d.drawWelcome(buf, a)
	}
	d.drawShortcuts(buf)

	focused := d.Focused()
	for _, w := range d.windows {
		if w.Minimized {
			continue
		}
		// Shadow on the right and below, over whatever is underneath.
		shade(buf, rect{w.X + w.W, w.Y + 1, 1, w.H}, a)
		shade(buf, rect{w.X + 1, w.Y + w.H, w.W, 1}, a)
		d.drawFrame(buf, w, w == focused)
		iw, ih := innerSize(w.W, w.H)
		w.drawContent(buf, intersect(rect{w.X + 1, w.Y + 1, iw, ih}, a))
		if w.scroll > 0 { // how far back the view is
			badge := fmt.Sprintf(" ↑ %d lines back · type or scroll down to return ", w.scroll)
			if ansi.StringWidth(badge) > iw {
				badge = fmt.Sprintf(" ↑ %d ", w.scroll)
			}
			text(buf, w.X+1+iw-ansi.StringWidth(badge), w.Y+1, badge, style(accentFg, accent, 0), intersect(w.frame(), a))
		}
	}

	if d.notice != "" && time.Since(d.noticeAt) < d.noticeFor {
		msg := " " + d.notice + " "
		text(buf, max(0, (a.W-ansi.StringWidth(msg))/2), a.H-2, msg, style(noticeFg, noticeBg, uv.AttrBold), a)
	}

	d.drawTaskbar(buf)
	d.drawTooltip(buf)
	if d.pop != nil {
		d.drawPopup(buf, d.pop)
		if d.pop.search != nil {
			return d.searchCursor()
		}
		return 0, 0, false
	}
	if focused != nil && d.drag == nil {
		if x, y, ok := focused.cursor(); ok && inside(x, y, a) && d.topAt(x, y) == focused {
			return x, y, true
		}
	}
	return 0, 0, false
}

// topAt is the window drawn on top at (x, y), if any.
func (d *Desktop) topAt(x, y int) *Window {
	for i := len(d.windows) - 1; i >= 0; i-- {
		w := d.windows[i]
		if !w.Minimized && inside(x, y, w.frame()) {
			return w
		}
	}
	return nil
}

func (d *Desktop) drawWelcome(buf *uv.RenderBuffer, a rect) {
	lines := []struct {
		s     string
		attrs uint8
	}{
		{"t u i - d e s k", uv.AttrBold},
		{"", 0},
		{"Click " + icons.Get().StartGlyph + " or press Ctrl+Space, then type to search apps and programs.", 0},
		{"Right-click a program to add it to the Start menu or the desktop.", 0},
		{"Hide this message in Personalize.", 0},
	}
	y0 := a.H/2 - len(lines)/2 - 1
	for i, l := range lines {
		y := y0 + i
		x := (a.W - ansi.StringWidth(l.s)) / 2
		for _, r := range l.s { // each letter on the wallpaper colour under it
			g := string(r)
			text(buf, x, y, g, style(wallText, d.wallBg(x, y), l.attrs), a)
			x += ansi.StringWidth(g)
		}
	}
}

// titleButtons are the x positions of a window's minimize, maximize and close
// buttons on its title bar.
func titleButtons(w *Window) (minX, maxX, closeX int) {
	right := w.X + w.W - 1 // the frame's right edge stays clear
	closeX = right - btnW
	maxX = closeX - btnW
	minX = maxX - btnW
	return
}

// drawFrame draws a window's title bar, side borders and bottom border.
func (d *Desktop) drawFrame(buf *uv.RenderBuffer, w *Window, focused bool) {
	a := d.area()
	clip := intersect(w.frame(), a)
	bg, fg, edge := titleIdle, titleTextDim, edgeIdle
	if focused {
		bg, fg, edge = titleFocus, titleText, edgeFocus
	}
	bar := style(fg, bg, 0)
	fill(buf, rect{w.X, w.Y, w.W, 1}, " ", bar)

	// Title: the app's icon, then its name.
	minX, maxX, closeX := titleButtons(w)
	iconSt := style(edgeIdle, bg, 0)
	if focused {
		iconSt = style(accent, bg, 0)
	}
	icon := appIcon(App{Name: w.Title, Icon: w.Icon})
	text(buf, w.X+2, w.Y, icon, iconSt, clip)
	text(buf, w.X+4, w.Y, truncate(w.Title, minX-w.X-6), style(fg, bg, uv.AttrBold), clip)

	ic := icons.Get()
	maxGlyph := ic.Max
	if w.Maximized {
		maxGlyph = ic.Restore
	}
	hov := d.hoverPart(w)
	button := func(x int, glyph string, p part, hoverBg uiColor) {
		st := bar
		if hov == p {
			st = style(titleText, hoverBg, uv.AttrBold)
		}
		text(buf, x, w.Y, " "+glyph+" ", st, clip)
	}
	button(minX, ic.Min, partMin, btnHover)
	button(maxX, maxGlyph, partMax, btnHover)
	button(closeX, ic.Close, partClose, closeHover)

	line := style(edge, nil, 0)
	for y := w.Y + 1; y < w.Y+w.H-1; y++ {
		text(buf, w.X, y, "│", line, clip)
		text(buf, w.X+w.W-1, y, "│", line, clip)
	}
	text(buf, w.X, w.Y+w.H-1, "╰"+strings.Repeat("─", max(0, w.W-2))+"╯", line, clip)
}

// hoverPart is the part of w under the pointer, when w is the top window there.
func (d *Desktop) hoverPart(w *Window) part {
	if d.pop != nil || d.drag != nil {
		return partNone
	}
	hw, p := d.hit(d.hoverX, d.hoverY)
	if hw != w {
		return partNone
	}
	return p
}

// taskButton is a window's place on the taskbar.
type taskButton struct {
	win  *Window
	x, w int
}

func (d *Desktop) taskButtons() []taskButton {
	x := ansi.StringWidth(startLabel()) + 1
	limit := d.trayLeft() - 1
	var out []taskButton
	for _, win := range d.windowsByID() {
		bw := min(ansi.StringWidth(win.Title)+6, taskMaxW)
		if x+bw > limit {
			break
		}
		out = append(out, taskButton{win, x, bw})
		x += bw + 1
	}
	return out
}

// windowsByID is the windows in the order they were opened, so taskbar
// buttons do not jump around when the stacking order changes.
func (d *Desktop) windowsByID() []*Window {
	out := append([]*Window(nil), d.windows...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].ID < out[j-1].ID; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func (d *Desktop) drawTaskbar(buf *uv.RenderBuffer) {
	y := d.h - 1
	full := rect{0, y, d.w, 1}
	fill(buf, full, " ", style(barText, barBg, 0))
	onBar := d.hoverY == y && d.pop == nil

	// Start
	sw := ansi.StringWidth(startLabel())
	startSt := style(accentFg, accent, uv.AttrBold)
	switch {
	case d.pop != nil && d.pop.kind == "start":
		startSt = style(accentFg, accentDim, uv.AttrBold)
	case onBar && d.hoverX < sw:
		startSt = style(accentFg, accentHi, uv.AttrBold)
	}
	text(buf, 0, y, startLabel(), startSt, full)

	// Window buttons: an accent bar marks the focused window.
	focused := d.Focused()
	for _, b := range d.taskButtons() {
		bg, fg, attrs := taskBg, barText, uint8(0)
		switch {
		case b.win.Minimized:
			fg = barDim
		case b.win == focused:
			bg, attrs = taskFocusBg, uv.AttrBold
		}
		if onBar && d.hoverX >= b.x && d.hoverX < b.x+b.w {
			bg = barHover
			if b.win == focused {
				bg = taskFocusHover
			}
		}
		fill(buf, rect{b.x, y, b.w, 1}, " ", style(fg, bg, attrs))
		marker := " "
		if b.win == focused {
			marker = "▎"
		}
		text(buf, b.x, y, marker, style(accent, bg, 0), full)
		icon := appIcon(App{Name: b.win.Title, Icon: b.win.Icon})
		iconFg := fg
		if b.win == focused {
			iconFg = accentHi
		}
		text(buf, b.x+1, y, icon, style(iconFg, bg, 0), full)
		text(buf, b.x+3, y, truncate(b.win.Title, b.w-4), style(fg, bg, attrs), full)
	}

	// Tray: CPU, network and clock.
	for _, it := range d.trayItems() {
		hot := (d.pop != nil && d.pop.kind == it.kind) || (onBar && d.hoverX >= it.x && d.hoverX < it.x+it.w)
		x := it.x
		for _, s := range it.spans {
			st := s.st
			if hot {
				st.Bg = barHover
			}
			text(buf, x, y, s.text, st, full)
			x += ansi.StringWidth(s.text)
		}
	}
	text(buf, d.trayLeft(), y, "│", style(barHover, barBg, 0), full)
}

// drawTooltip names what the pointer is over, for parts that show only a
// symbol: the Start button, the status area, taskbar buttons whose title is
// cut short, and the title-bar buttons.
func (d *Desktop) drawTooltip(buf *uv.RenderBuffer) {
	if d.pop != nil || d.drag != nil || d.hoverY < 0 {
		return
	}
	tip, x, y := d.tooltip()
	if tip == "" {
		return
	}
	s := " " + tip + " "
	w := ansi.StringWidth(s)
	x = clamp(x-w/2, 0, d.w-w)
	text(buf, x, y, s, style(tipText, tipBg, 0), rect{0, 0, d.w, d.h})
}

// tooltip is the text for the part under the pointer, centred on x on row y.
func (d *Desktop) tooltip() (string, int, int) {
	hx, hy := d.hoverX, d.hoverY
	if hy == d.h-1 {
		above := d.h - 2
		if hx < ansi.StringWidth(startLabel()) {
			return "Apps and programs  (Ctrl+Space)", ansi.StringWidth(startLabel()) / 2, above
		}
		for _, it := range d.trayItems() {
			if hx >= it.x && hx < it.x+it.w {
				return d.trayTip(it.kind), it.x + it.w/2, above
			}
		}
		for _, b := range d.taskButtons() {
			if hx >= b.x && hx < b.x+b.w && ansi.StringWidth(b.win.Title) > b.w-4 {
				return b.win.Title, b.x + b.w/2, above
			}
		}
		return "", 0, 0
	}
	w, p := d.hit(hx, hy)
	if w == nil || hy+1 >= d.h-1 {
		return "", 0, 0
	}
	minX, maxX, closeX := titleButtons(w)
	switch p {
	case partMin:
		return "Minimize", minX + 1, hy + 1
	case partMax:
		if w.Maximized {
			return "Restore", maxX + 1, hy + 1
		}
		return "Maximize", maxX + 1, hy + 1
	case partClose:
		return "Close  (Alt+F4)", closeX + 1, hy + 1
	}
	return "", 0, 0
}

// Drawing helpers. Everything is clipped to clip.

func fill(buf *uv.RenderBuffer, r rect, s string, st uv.Style) {
	c := &uv.Cell{Content: s, Width: 1, Style: st}
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if x >= 0 && y >= 0 && x < buf.Width() && y < buf.Height() {
				buf.SetCell(x, y, c)
			}
		}
	}
}

func text(buf *uv.RenderBuffer, x, y int, s string, st uv.Style, clip rect) {
	if y < clip.Y || y >= clip.Y+clip.H || y < 0 || y >= buf.Height() {
		return
	}
	for _, r := range s {
		g := string(r)
		w := ansi.StringWidth(g)
		if w == 0 {
			continue
		}
		if x >= clip.X && x+w <= clip.X+clip.W && x >= 0 && x+w <= buf.Width() {
			buf.SetCell(x, y, &uv.Cell{Content: g, Width: w, Style: st})
		}
		x += w
	}
}

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

func intersect(a, b rect) rect {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	x1, y1 := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	if x1 <= x0 || y1 <= y0 {
		return rect{}
	}
	return rect{x0, y0, x1 - x0, y1 - y0}
}

func inside(x, y int, r rect) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}
