package desktop

import (
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/gak4u/tui-desk/internal/icons"
)

// A popup is any floating panel: the Start menu, a right-click menu, or the
// network and clock panels. It has rows of entries; items can be chosen with
// the mouse or the keyboard.
type popup struct {
	kind    string // "start", "context", "net", "clock": the same kind toggles closed
	r       rect   // outer frame, including the border
	entries []entry
	sel     int     // selected item, -1 for none
	search  *search // the search field's state, for the Start menu and pickers
}

type entryKind int

const (
	itemEntry  entryKind = iota // can be chosen
	textEntry                   // information
	headEntry                   // title row
	sepEntry                    // a rule
	inputEntry                  // the search field (see search)
)

type entry struct {
	kind  entryKind
	icon  string
	label string
	hint  string // right-aligned: a shortcut or a value
	spans []span // instead of label: text with mixed styles (the calendar)
	dim   bool
	act   func()
	app   *App // the app an item opens: its right-click menu adds it to the Start menu or desktop
}

type span struct {
	text string
	st   uv.Style
}

func item(icon, label, hint string, act func()) entry {
	return entry{kind: itemEntry, icon: icon, label: label, hint: hint, act: act}
}
func info(label, hint string) entry { return entry{kind: textEntry, label: label, hint: hint} }
func head(label, hint string) entry { return entry{kind: headEntry, label: label, hint: hint} }
func sep() entry                    { return entry{kind: sepEntry} }

func (e entry) width() int {
	w := 0
	if e.spans != nil {
		for _, s := range e.spans {
			w += ansi.StringWidth(s.text)
		}
		return w
	}
	if e.icon != "" {
		w += ansi.StringWidth(e.icon) + 2
	}
	w += ansi.StringWidth(e.label)
	if e.hint != "" {
		w += ansi.StringWidth(e.hint) + 3
	}
	return w
}

// newPopup sizes a popup for its entries and places it with its top-left at
// (x, y), moved to stay on the desktop above the taskbar.
func (d *Desktop) newPopup(kind string, x, y int, entries []entry) *popup {
	w := 22
	for _, e := range entries {
		w = max(w, e.width()+4)
	}
	a := d.area()
	w = min(w, a.W)
	h := min(len(entries)+2, a.H)
	p := &popup{kind: kind, entries: entries, sel: -1}
	p.r = rect{clamp(x, 0, a.W-w), clamp(y, 0, a.H-h), w, h}
	return p
}

// openPopup shows p, or closes it if a popup of the same kind is open.
func (d *Desktop) openPopup(p *popup) {
	if d.pop != nil && d.pop.kind == p.kind && p.kind != "context" {
		d.pop = nil
		return
	}
	d.pop = p
}

// rowOf is the entry index at screen row y, or -1.
func (p *popup) rowOf(x, y int) int {
	if !inside(x, y, rect{p.r.X + 1, p.r.Y + 1, p.r.W - 2, p.r.H - 2}) {
		return -1
	}
	i := y - p.r.Y - 1
	if i < 0 || i >= len(p.entries) {
		return -1
	}
	return i
}

func (p *popup) selectable(i int) bool {
	return i >= 0 && i < len(p.entries) && p.entries[i].kind == itemEntry && p.entries[i].act != nil
}

func (p *popup) move(delta int) {
	n := len(p.entries)
	if n == 0 {
		return
	}
	i := p.sel
	for range n {
		i = ((i+delta)%n + n) % n
		if p.selectable(i) {
			p.sel = i
			return
		}
	}
}

func (d *Desktop) popupKey(k uv.Key) {
	p := d.pop
	if p.search != nil {
		d.searchKey(k)
		return
	}
	switch k.Code {
	case uv.KeyEscape:
		d.pop = nil
	case uv.KeyUp:
		p.move(-1)
	case uv.KeyDown, uv.KeyTab:
		p.move(1)
	case uv.KeyHome:
		p.sel = -1
		p.move(1)
	case uv.KeyEnd:
		p.sel = len(p.entries)
		p.move(-1)
	case uv.KeyEnter, uv.KeySpace:
		d.choose(p.sel)
	default:
		if k.Text == "" {
			return
		}
		want := strings.ToLower(k.Text[:1])
		for i := 1; i <= len(p.entries); i++ {
			j := ((p.sel+i)%len(p.entries) + len(p.entries)) % len(p.entries)
			if p.selectable(j) && strings.HasPrefix(strings.ToLower(p.entries[j].label), want) {
				p.sel = j
				return
			}
		}
	}
}

func (d *Desktop) choose(i int) {
	p := d.pop
	if p == nil || !p.selectable(i) {
		return
	}
	d.pop = nil
	p.entries[i].act()
}

func (d *Desktop) drawPopup(buf *uv.RenderBuffer, p *popup) {
	a := rect{0, 0, d.w, d.h - 1}
	r := p.r
	shade(buf, rect{r.X + 1, r.Y + r.H, r.W, 1}, a)
	shade(buf, rect{r.X + r.W, r.Y + 1, 1, r.H}, a)

	body := style(popText, popBg, 0)
	edge := style(popEdge, popBg, 0)
	fill(buf, r, " ", body)
	text(buf, r.X, r.Y, "╭"+strings.Repeat("─", r.W-2)+"╮", edge, a)
	text(buf, r.X, r.Y+r.H-1, "╰"+strings.Repeat("─", r.W-2)+"╯", edge, a)
	for y := r.Y + 1; y < r.Y+r.H-1; y++ {
		text(buf, r.X, y, "│", edge, a)
		text(buf, r.X+r.W-1, y, "│", edge, a)
	}

	inner := rect{r.X + 1, r.Y + 1, r.W - 2, r.H - 2}
	for i, e := range p.entries {
		y := r.Y + 1 + i
		if y >= r.Y+r.H-1 {
			break
		}
		x := inner.X + 1
		st, iconSt, hintSt := body, style(popIcon, popBg, 0), style(popDim, popBg, 0)
		switch e.kind {
		case sepEntry:
			text(buf, inner.X, y, strings.Repeat("─", inner.W), edge, a)
			continue
		case inputEntry:
			d.drawSearchField(buf, p, inner, y)
			continue
		case headEntry:
			st = style(titleText, popHead, uv.AttrBold)
			hintSt = style(popDim, popHead, 0)
			fill(buf, rect{inner.X, y, inner.W, 1}, " ", st)
		case textEntry:
			if e.dim {
				st = style(popDim, popBg, 0)
			}
		case itemEntry:
			if i == p.sel {
				st = style(accentFg, popSel, uv.AttrBold)
				iconSt, hintSt = st, style(accentFg, popSel, 0)
				fill(buf, rect{inner.X, y, inner.W, 1}, " ", st)
			} else if e.act == nil {
				st, iconSt = style(popDim, popBg, 0), style(popDim, popBg, 0)
			}
		}
		if e.spans != nil {
			for _, s := range e.spans {
				text(buf, x, y, s.text, s.st, inner)
				x += ansi.StringWidth(s.text)
			}
			continue
		}
		room := inner.X + inner.W - 1 - x
		if e.hint != "" {
			hw := ansi.StringWidth(e.hint)
			text(buf, inner.X+inner.W-1-hw, y, e.hint, hintSt, inner)
			room -= hw + 2
		}
		if e.icon != "" {
			text(buf, x, y, e.icon, iconSt, inner)
			x += ansi.StringWidth(e.icon) + 1
			room -= ansi.StringWidth(e.icon) + 1
		}
		text(buf, x, y, truncate(e.label, room), st, inner)
	}
}

// drawSearchField draws a popup's search field: the query, the completion Tab
// would add, or a hint when empty.
func (d *Desktop) drawSearchField(buf *uv.RenderBuffer, p *popup, inner rect, y int) {
	a := rect{0, 0, d.w, d.h}
	field := style(popText, popHead, 0)
	fill(buf, rect{inner.X, y, inner.W, 1}, " ", field)
	ic := icons.Get()
	x := inner.X + 1
	text(buf, x, y, ic.Search, style(popIcon, popHead, 0), inner)
	x += ansi.StringWidth(ic.Search) + 1
	s := p.search
	if s.query == "" {
		hint := "Search apps and programs"
		if s.purpose != "" {
			hint = "Type a program's name"
		}
		text(buf, x+1, y, hint, style(popDim, popHead, 0), inner)
		return
	}
	text(buf, x, y, truncate(s.query, inner.X+inner.W-x-1), field, inner)
	x += ansi.StringWidth(s.query)
	if s.ghost != "" {
		text(buf, x, y, truncate(s.ghost, inner.X+inner.W-x-1), style(popDim, popHead, 0), a)
	}
}
