package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/gak4u/tui-desk/internal/icons"
)

// The Start menu has a search field. Typing finds Start menu apps and every
// program on the PATH; Tab completes the top match and Enter runs the choice
// (or the whole line, arguments and all). Any result can be pinned to the
// Start menu or put on the desktop: right-click it, or press Ctrl+S or Ctrl+D.
// The same search, with a purpose, is the "Add program" picker.

// search is the state of a popup with a search field.
type search struct {
	query   string
	purpose string // "" opens the choice; "desktop" and "start" add it there
	ghost   string // what Tab would add: the rest of the top match's name
}

const launcherW = 46

// startMenu is the Start menu with an empty search.
func (d *Desktop) startMenu() *popup { return d.launcher("", "") }

// launcher builds the Start menu (purpose "") or an Add program picker for the
// desktop or the Start menu, for query.
func (d *Desktop) launcher(purpose, query string) *popup {
	ic := icons.Get()
	d.apps = loadApps() // pick up edits to the apps file without a restart
	s := &search{query: query, purpose: purpose}

	var es []entry
	switch purpose {
	case "desktop":
		es = append(es, head(ic.Add+" Add a program to the desktop", ""))
	case "start":
		es = append(es, head(ic.Pin+" Add a program to the Start menu", ""))
	default:
		who := d.user
		if d.host != "" {
			who += "@" + d.host
		}
		es = append(es, head("tui-desk", ic.User+" "+who))
	}
	es = append(es, entry{kind: inputEntry}, sep())

	q := strings.TrimSpace(query)
	switch {
	case q == "" && purpose == "":
		for _, a := range d.apps {
			es = append(es, d.appEntry(a, appIcon(a), a.Name, "", s))
		}
		es = append(es, sep(),
			item(ic.Settings, settingsLabel(), "", func() { d.systemSettings("") }),
			item(ic.Palette, "Personalize", "", func() { d.Open(settingsApp("appearance")) }),
			sep(),
			item(ic.Logout, "Log out", "", func() { d.logout() }),
			item(ic.Power, "Shut down desktop", "", func() { d.shutdown() }),
		)
	case q == "":
		e := info("Type a program's name, or pick an app:", "")
		e.dim = true
		es = append(es, e)
		for _, a := range d.apps {
			es = append(es, d.appEntry(a, appIcon(a), a.Name, "", s))
		}
	default:
		es = append(es, d.results(s, q)...)
		hint := "↵ open  ⇥ complete  ^S pin to Start  ^D desktop"
		if purpose != "" {
			hint = "↵ add  ⇥ complete  esc close"
		}
		e := info(hint, "")
		e.dim = true
		es = append(es, sep(), e)
	}

	kind := "start"
	if purpose != "" {
		kind = "picker"
	}
	p := d.newPopup(kind, 0, 0, es)
	p.search = s
	a := d.area()
	p.r.W = min(a.W, max(p.r.W, launcherW))
	if purpose == "" {
		p.r.X, p.r.Y = 0, d.h-1-p.r.H
	} else {
		p.r.X, p.r.Y = max(0, (a.W-p.r.W)/2), max(0, min(a.H/5, a.H-p.r.H))
	}
	p.sel = -1
	p.move(1)
	return p
}

// results are the rows for a non-empty search: a Run row for a command line
// with arguments, then matching apps, then matching programs.
func (d *Desktop) results(s *search, q string) []entry {
	ic := icons.Get()
	var es []entry
	first, args, _ := strings.Cut(q, " ")
	if args != "" {
		if _, err := exec.LookPath(first); err == nil {
			a := App{Name: filepath.Base(first), Cmd: q}
			es = append(es, d.appEntry(a, ic.Run, "Run  "+q, "", s))
		}
		return es
	}

	var apps []App
	for _, a := range d.apps {
		if score(a.Name, q) >= 0 || (a.Cmd != "" && score(firstWord(a.Cmd), q) >= 0) {
			apps = append(apps, a)
		}
	}
	sort.SliceStable(apps, func(i, j int) bool { return best(apps[i], q) < best(apps[j], q) })
	var appRows []entry
	apps = dropLoose(apps, func(a App) int { return best(a, q) })
	if len(apps) > 0 {
		appRows = append(appRows, label("Apps"))
		for _, a := range apps[:min(len(apps), 5)] {
			appRows = append(appRows, d.appEntry(a, appIcon(a), a.Name, "", s))
		}
	}

	listed := map[string]bool{}
	for _, a := range apps {
		listed[firstWord(a.Cmd)] = true
	}
	var progs []program
	for _, pr := range programs() {
		if !listed[pr.name] && score(pr.name, q) >= 0 {
			progs = append(progs, pr)
		}
	}
	sort.SliceStable(progs, func(i, j int) bool {
		si, sj := score(progs[i].name, q), score(progs[j].name, q)
		if si != sj {
			return si < sj
		}
		if ki, kj := icons.Known(progs[i].name), icons.Known(progs[j].name); ki != kj {
			return ki
		}
		if len(progs[i].name) != len(progs[j].name) {
			return len(progs[i].name) < len(progs[j].name)
		}
		return progs[i].name < progs[j].name
	})
	progs = dropLoose(progs, func(p program) int { return score(p.name, q) })
	var progRows []entry
	if len(progs) > 0 {
		progRows = append(progRows, label("Programs"))
		for _, pr := range progs[:min(len(progs), 8)] {
			a := App{Name: pr.name, Cmd: shellQuote(pr.name)}
			progRows = append(progRows, d.appEntry(a, appIcon(a), pr.name, shortDir(pr.dir), s))
		}
	}
	// The section with the better match comes first, so Enter takes it.
	if len(progs) > 0 && (len(apps) == 0 || score(progs[0].name, q) < best(apps[0], q)) {
		es = append(es, progRows...)
		es = append(es, appRows...)
	} else {
		es = append(es, appRows...)
		es = append(es, progRows...)
	}
	if len(apps) == 0 && len(progs) == 0 {
		e := info("No app or program matches.", "")
		e.dim = true
		es = append(es, e)
	}

	// The ghost completion: the rest of the top result's name, when it starts
	// with what was typed.
	for _, e := range es {
		if e.app != nil && strings.HasPrefix(strings.ToLower(e.app.Name), strings.ToLower(q)) && len(e.app.Name) > len(q) {
			s.ghost = e.app.Name[len(q):]
			break
		}
	}
	return es
}

// dropLoose leaves out letters-in-order matches when the list (sorted best
// first) has a better one: they are noise next to real matches.
func dropLoose[T any](list []T, score func(T) int) []T {
	if len(list) == 0 || score(list[0]) >= 4 {
		return list
	}
	for i, v := range list {
		if score(v) >= 4 {
			return list[:i]
		}
	}
	return list
}

// appEntry is a row for an app or program; choosing it does what the search
// is for.
func (d *Desktop) appEntry(a App, icon, text, hint string, s *search) entry {
	act := func() { d.Open(a) }
	switch s.purpose {
	case "desktop":
		act = func() { d.addShortcut(a) }
	case "start":
		act = func() { d.pinStart(a) }
	}
	e := item(icon, text, hint, act)
	e.app = &a
	return e
}

func label(s string) entry {
	e := info(s, "")
	e.dim = true
	return e
}

// score says how well name matches q: 0 exact, 1 prefix, 2 a word in it
// starts with q, 3 contains q, 4 has q's letters in order, -1 no match.
func score(name, q string) int {
	n, q := strings.ToLower(name), strings.ToLower(q)
	switch {
	case q == "":
		return 4
	case n == q:
		return 0
	case strings.HasPrefix(n, q):
		return 1
	}
	for i := 1; i < len(n); i++ {
		if strings.ContainsRune(" -_.", rune(n[i-1])) && strings.HasPrefix(n[i:], q) {
			return 2
		}
	}
	if strings.Contains(n, q) {
		return 3
	}
	i := 0
	for _, r := range n {
		if i < len(q) && r == rune(q[i]) {
			i++
		}
	}
	if i == len(q) && len(q) >= 3 {
		return 4
	}
	return -1
}

func best(a App, q string) int {
	s := score(a.Name, q)
	if c := score(firstWord(a.Cmd), q); a.Cmd != "" && c >= 0 && (s < 0 || c < s) {
		s = c
	}
	return s
}

// shellQuote quotes a program name for sh when it has anything but plain
// characters in it (some names have spaces).
func shellQuote(s string) string {
	if !strings.ContainsAny(s, " '\"$`\\!*?[]{}()<>|&;#~") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func firstWord(s string) string {
	f, _, _ := strings.Cut(strings.TrimSpace(s), " ")
	return filepath.Base(f)
}

func shortDir(dir string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(dir, home) {
		return "~" + dir[len(home):]
	}
	return dir
}

// program is an executable on the PATH.
type program struct{ name, dir string }

var progCache struct {
	at   time.Time
	path string
	list []program
}

// programs lists the executables on the PATH (the first of each name), read
// at most every 30 seconds.
func programs() []program {
	path := os.Getenv("PATH")
	if progCache.list != nil && progCache.path == path && time.Since(progCache.at) < 30*time.Second {
		return progCache.list
	}
	seen := map[string]bool{}
	var list []program
	for _, dir := range filepath.SplitList(path) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			n := e.Name()
			if seen[n] || strings.HasPrefix(n, ".") || e.IsDir() {
				continue
			}
			st, err := os.Stat(filepath.Join(dir, n)) // follows links
			if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0o111 == 0 {
				continue
			}
			seen[n] = true
			list = append(list, program{n, dir})
		}
	}
	progCache.at, progCache.path, progCache.list = time.Now(), path, list
	return list
}

// searchKey handles a key in a popup with a search field.
func (d *Desktop) searchKey(k uv.Key) {
	p, s := d.pop, d.pop.search
	ctrl := k.Mod&uv.ModCtrl != 0
	switch {
	case k.Code == uv.KeyEscape:
		if s.query != "" {
			d.retype(p, "")
		} else {
			d.pop = nil
		}
	case k.Code == uv.KeyUp:
		p.move(-1)
	case k.Code == uv.KeyDown:
		p.move(1)
	case k.Code == uv.KeyTab:
		if s.ghost != "" {
			d.retype(p, s.query+s.ghost)
		} else {
			p.move(1)
		}
	case k.Code == uv.KeyEnter:
		if p.selectable(p.sel) {
			d.choose(p.sel)
		}
	case k.Code == uv.KeyBackspace:
		if r := []rune(s.query); len(r) > 0 {
			d.retype(p, string(r[:len(r)-1]))
		}
	case ctrl && k.Code == 'u':
		d.retype(p, "")
	case ctrl && k.Code == 'w':
		q := strings.TrimRight(s.query, " ")
		if i := strings.LastIndex(q, " "); i >= 0 {
			d.retype(p, q[:i+1])
		} else {
			d.retype(p, "")
		}
	case ctrl && (k.Code == 's' || k.Code == 'd'):
		if p.selectable(p.sel) && p.entries[p.sel].app != nil {
			a := *p.entries[p.sel].app
			d.pop = nil
			if k.Code == 's' {
				d.pinStart(a)
			} else {
				d.addShortcut(a)
			}
		}
	case k.Text != "" && !ctrl && k.Mod&uv.ModAlt == 0:
		d.retype(p, s.query+k.Text)
	}
}

// retype rebuilds a search popup for a new query.
func (d *Desktop) retype(p *popup, q string) {
	n := d.launcher(p.search.purpose, q)
	if p.search.purpose != "" { // a picker stays where it opened
		n.r.X, n.r.Y = p.r.X, min(p.r.Y, max(0, d.area().H-n.r.H))
	}
	d.pop = n
}

// searchCursor is where the terminal cursor goes in a search field.
func (d *Desktop) searchCursor() (int, int, bool) {
	p := d.pop
	for i, e := range p.entries {
		if e.kind == inputEntry {
			x := p.r.X + 2 + ansi.StringWidth(icons.Get().Search) + 1 + ansi.StringWidth(p.search.query)
			return min(x, p.r.X+p.r.W-2), p.r.Y + 1 + i, true
		}
	}
	return 0, 0, false
}

// appMenu is the right-click menu of an app: in the Start menu, a search
// result, or a desktop shortcut.
func (d *Desktop) appMenu(a App, x, y int) *popup {
	ic := icons.Get()
	es := []entry{head(a.Name, ""), item(ic.Open, "Open", "", func() { d.Open(a) }), sep()}
	if d.inStart(a) {
		es = append(es, item(ic.Unpin, "Remove from Start menu", "", func() { d.unpinStart(a) }))
	} else {
		es = append(es, item(ic.Pin, "Add to Start menu", "", func() { d.pinStart(a) }))
	}
	if d.onDesktop(a) {
		es = append(es, item(ic.Remove, "Remove from desktop", "", func() { d.removeShortcut(a) }))
	} else {
		es = append(es, item(ic.Add, "Add to desktop", "", func() { d.addShortcut(a) }))
	}
	return d.newPopup("context", x, y, es)
}
