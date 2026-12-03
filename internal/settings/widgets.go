package settings

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gak4u/tui-desk/internal/icons"
	"github.com/gak4u/tui-desk/internal/sys"
)

// field is a one-line text input.
type field struct {
	value  string
	cursor int // in runes
	width  int
	hint   string
}

// key edits the field and reports whether it used the key.
func (f *field) key(k tea.KeyPressMsg) bool {
	r := []rune(f.value)
	f.cursor = min(max(f.cursor, 0), len(r))
	switch k.String() {
	case "left":
		f.cursor = max(0, f.cursor-1)
	case "right":
		f.cursor = min(len(r), f.cursor+1)
	case "home", "ctrl+a":
		f.cursor = 0
	case "end", "ctrl+e":
		f.cursor = len(r)
	case "backspace":
		if f.cursor > 0 {
			r = append(r[:f.cursor-1], r[f.cursor:]...)
			f.cursor--
		}
	case "delete", "ctrl+d":
		if f.cursor < len(r) {
			r = append(r[:f.cursor], r[f.cursor+1:]...)
		}
	case "ctrl+u":
		r, f.cursor = nil, 0
	default:
		t := k.Key().Text
		if t == "" || strings.ContainsAny(t, "\r\n\t") {
			return false
		}
		ins := []rune(t)
		r = append(r[:f.cursor], append(ins, r[f.cursor:]...)...)
		f.cursor += len(ins)
	}
	f.value = string(r)
	return true
}

func (f *field) view(focused bool) string {
	r := []rune(f.value)
	w := max(f.width, len(r)+1)
	st := sField
	if focused {
		st = sFieldOn
	}
	if !focused {
		return st.Render(" " + padRight(f.value, w) + " ")
	}
	c := min(max(f.cursor, 0), len(r))
	before, at, after := string(r[:c]), " ", ""
	if c < len(r) {
		at, after = string(r[c]), string(r[c+1:])
	}
	cur := lipgloss.NewStyle().Reverse(true)
	pad := strings.Repeat(" ", max(0, w-len(r)-1))
	if c < len(r) {
		pad = strings.Repeat(" ", max(0, w-len(r)))
	}
	return st.Render(" "+before) + cur.Render(at) + st.Render(after+pad+" ")
}

// zonePicker chooses a time zone: type to filter, arrows or the wheel to move.
type zonePicker struct {
	all    []string
	filter field
	sel    int
	top    int
}

func newZonePicker() *zonePicker {
	p := &zonePicker{all: sys.Zones(), filter: field{width: 24, hint: "type a city or region"}}
	_, cur := sys.Zone()
	for i, z := range p.all {
		if z == cur {
			p.sel = i
			p.top = max(0, i-3)
		}
	}
	return p
}

func (p *zonePicker) matches() []string {
	q := strings.ToLower(strings.TrimSpace(p.filter.value))
	if q == "" {
		return p.all
	}
	var out []string
	for _, z := range p.all {
		if strings.Contains(strings.ToLower(z), q) {
			out = append(out, z)
		}
	}
	return out
}

func (p *zonePicker) move(n int) {
	ms := p.matches()
	if len(ms) == 0 {
		return
	}
	p.sel = min(max(p.sel+n, 0), len(ms)-1)
}

func (m *model) pickerKey(k tea.KeyPressMsg) tea.Cmd {
	p := m.picker
	switch k.String() {
	case "esc":
		m.picker = nil
		return nil
	case "up":
		p.move(-1)
	case "down":
		p.move(1)
	case "pgup":
		p.move(-10)
	case "pgdown":
		p.move(10)
	case "enter":
		if ms := p.matches(); p.sel < len(ms) {
			return m.chooseZone(ms[p.sel])
		}
	default:
		if p.filter.key(k) {
			p.sel, p.top = 0, 0
		}
	}
	return nil
}

func (m *model) pickerLines() []lineFn {
	p := m.picker
	ms := p.matches()
	rows := max(3, m.h-12)
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+rows {
		p.top = p.sel - rows + 1
	}
	ls := []lineFn{
		text("Time zone", sHead), blank(),
		func(c *canvas, r *row) {
			r.pad(1).add(icons.Get().Search+" Search  ", sDim).add(p.filter.view(true), lipgloss.NewStyle())
			r.pad(2).add(fmt.Sprintf("%d zones", len(ms)), sDim)
		},
		blank(),
	}
	for i := p.top; i < min(len(ms), p.top+rows); i++ {
		i := i
		ls = append(ls, func(c *canvas, r *row) {
			st := sBase
			if i == p.sel {
				st = sNavOn
			}
			r.pad(1)
			c.zone(r, "tz:"+ms[i], padRight(" "+ms[i], 34), st)
		})
	}
	if len(ms) == 0 {
		ls = append(ls, text(" No time zone matches.", sDim))
	}
	ls = append(ls, blank(), func(c *canvas, r *row) {
		r.pad(1)
		c.zone(r, "cancel", " Cancel ", sBtn)
		r.pad(2).add("Enter chooses · Esc cancels", sDim)
	})
	return ls
}
