package desktop

import (
	"os"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/gak4u/tui-desk/internal/theme"
)

// Desktop shortcuts are programs placed on the wallpaper, in columns from the
// top left. They are kept in ~/.config/desk/desktop, in the apps file format.
// Click one to select it, double-click (or Enter) to open it, right-click for
// its menu.

const (
	tileW = 12 // a shortcut's cell: an icon row, two rows of name and a gap
	tileH = 4
)

type tileClick struct {
	i  int
	at time.Time
}

func (d *Desktop) loadShortcuts() {
	path := userFile("desktop")
	d.desk = nil
	if st, err := os.Stat(path); err == nil {
		d.deskStamp = st.ModTime()
		d.desk = readApps(path)
	}
	if d.selTile >= len(d.desk) {
		d.selTile = -1
	}
}

// RefreshShortcuts rereads the desktop file if it changed (it may be edited by
// hand). It reports whether it did.
func (d *Desktop) RefreshShortcuts() bool {
	st, err := os.Stat(userFile("desktop"))
	switch {
	case err != nil && d.desk == nil:
		return false
	case err == nil && st.ModTime().Equal(d.deskStamp):
		return false
	}
	d.loadShortcuts()
	return true
}

func (d *Desktop) onDesktop(a App) bool { return contains(d.desk, a) }

func (d *Desktop) addShortcut(a App) {
	if d.onDesktop(a) {
		d.say(a.Name + " is already on the desktop.")
		return
	}
	if d.saveList(userFile("desktop"), "Desktop shortcuts", append(append([]App(nil), d.desk...), a)) {
		d.say(a.Name + " added to the desktop.")
	}
}

func (d *Desktop) removeShortcut(a App) {
	var kept []App
	for _, b := range d.desk {
		if !sameApp(a, b) {
			kept = append(kept, b)
		}
	}
	if d.saveList(userFile("desktop"), "Desktop shortcuts", kept) {
		d.say(a.Name + " removed from the desktop.")
	}
}

// tileRect is where shortcut i sits: down the first column, then the next.
func (d *Desktop) tileRect(i int) rect {
	a := d.area()
	rows := max(1, (a.H-1)/tileH)
	return rect{1 + (i/rows)*(tileW+1), 1 + (i%rows)*tileH, tileW, tileH - 1}
}

// shortcutAt is the shortcut under (x, y), or -1. Windows cover shortcuts.
func (d *Desktop) shortcutAt(x, y int) int {
	if w, _ := d.hit(x, y); w != nil || y >= d.h-1 {
		return -1
	}
	for i := range d.desk {
		if inside(x, y, d.tileRect(i)) {
			return i
		}
	}
	return -1
}

func (d *Desktop) drawShortcuts(buf *uv.RenderBuffer) {
	a := d.area()
	hover := -1
	if d.pop == nil && d.drag == nil {
		hover = d.shortcutAt(d.hoverX, d.hoverY)
	}
	for i, app := range d.desk {
		r := d.tileRect(i)
		if r.X+r.W > a.W {
			break // no room for more columns
		}
		hue := cur.Wall[i%len(cur.Wall)]
		pill := mix(cur.Crust, hue, 0.35)
		iconFg := mix(hue, theme.Hex("#ffffff"), 0.35)
		if cur.Light {
			pill, iconFg = mix(cur.Base, hue, 0.25), mix(hue, cur.Crust, 0.2)
		}
		sel := i == d.selTile
		if sel || i == hover {
			pill = mix(pill, hue, 0.35)
		}
		// The icon on a small coloured pill.
		px := r.X + (tileW-5)/2
		fill(buf, rect{px, r.Y, 5, 1}, " ", style(nil, pill, 0))
		text(buf, px+2, r.Y, appIcon(app), style(iconFg, pill, 0), a)

		// The name, on up to two lines, on a plate that keeps it readable
		// over any wallpaper.
		for li, line := range wrapName(app.Name, tileW-1) {
			y := r.Y + 1 + li
			rs := []rune(line)
			nx := r.X + (tileW-len(rs))/2
			for x := nx - 1; x < nx+len(rs)+1; x++ {
				bg := mix(d.wallBg(x, y), cur.Crust, 0.55)
				fg := wallText
				switch {
				case sel:
					bg, fg = accent, accentFg
				case i == hover:
					bg = mix(d.wallBg(x, y), cur.Surface1, 0.8)
				}
				ch := " "
				if x >= nx && x-nx < len(rs) {
					ch = string(rs[x-nx])
				}
				text(buf, x, y, ch, style(fg, bg, 0), a)
			}
		}
	}
}

// wrapName breaks a shortcut's name into at most two lines of w cells, at
// spaces where it can, cutting the rest short.
func wrapName(name string, w int) []string {
	if ansi.StringWidth(name) <= w {
		return []string{name}
	}
	words := strings.Fields(name)
	first := ""
	for len(words) > 0 {
		next := strings.TrimSpace(first + " " + words[0])
		if ansi.StringWidth(next) > w {
			break
		}
		first, words = next, words[1:]
	}
	if first == "" { // one long word
		rs := []rune(name)
		return []string{string(rs[:w]), truncate(string(rs[w:]), w)}
	}
	if len(words) == 0 {
		return []string{first}
	}
	return []string{first, truncate(strings.Join(words, " "), w)}
}

// shortcutPress handles a click on shortcut i.
func (d *Desktop) shortcutPress(i int, m uv.Mouse) {
	app := d.desk[i]
	switch m.Button {
	case uv.MouseRight:
		d.selTile = i
		d.openPopup(d.appMenu(app, m.X, m.Y))
	case uv.MouseLeft:
		double := d.lastTile.i == i && time.Since(d.lastTile.at) < 400*time.Millisecond
		d.selTile, d.lastTile = i, tileClick{i, time.Now()}
		if double {
			d.lastTile = tileClick{-1, time.Time{}}
			d.Open(app)
		}
	}
}

// shortcutKey moves the selection or opens the selected shortcut, while no
// window has the keyboard. It reports whether it used the key.
func (d *Desktop) shortcutKey(k uv.Key) bool {
	if d.Focused() != nil || len(d.desk) == 0 {
		return false
	}
	switch k.Code {
	case uv.KeyEnter:
		if d.selTile >= 0 {
			d.Open(d.desk[d.selTile])
			return true
		}
	case uv.KeyDown, uv.KeyRight:
		d.selTile = min(len(d.desk)-1, d.selTile+1)
		return true
	case uv.KeyUp, uv.KeyLeft:
		d.selTile = max(0, d.selTile-1)
		return true
	}
	return false
}
