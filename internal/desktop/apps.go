package desktop

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gak4u/tui-desk/internal/config"
)

// App is an entry in the Start menu.
type App struct {
	Name string
	Cmd  string // run with sh -c; empty runs the user's shell
	Icon string // optional; otherwise picked from the name
	W, H int    // preferred window size, if the app needs more room than the default
}

// AppsFile is where the Start menu is configured: one app per line,
// "Name|command" or "Name|command|icon".
// Blank lines and lines starting with # are skipped. A command left empty
// opens the user's shell.
const AppsFile = "/etc/desk/apps"

var defaultApps = []App{
	{Name: "Files", Cmd: "yazi"},
	{Name: "Web Browser", Cmd: "/usr/local/bin/desk-web"},
	{Name: "Terminal"},
	{Name: "Text Editor", Cmd: "micro"},
	{Name: "System Monitor", Cmd: "btop"},
	{Name: "Commander", Cmd: "mc"},
}

// loadApps reads the Start menu: the user's ~/.config/desk/apps if it exists,
// else AppsFile, else the built-in list. Apps not installed are left out.
func loadApps() []App {
	apps, _ := startList()
	return installed(apps)
}

// userFile is a file in the user's ~/.config/desk.
func userFile(name string) string {
	return filepath.Join(filepath.Dir(config.UserFile()), name)
}

// startList is the Start menu as stored, installed or not, and the file it
// came from ("" for the built-in list).
func startList() ([]App, string) {
	for _, p := range []string{userFile("apps"), AppsFile} {
		if _, err := os.Stat(p); err == nil {
			return readApps(p), p
		}
	}
	return append([]App(nil), defaultApps...), ""
}

// sameApp reports whether a and b launch the same thing.
func sameApp(a, b App) bool {
	if a.Cmd == "" && b.Cmd == "" {
		return a.Name == b.Name
	}
	return strings.TrimSpace(a.Cmd) == strings.TrimSpace(b.Cmd)
}

func contains(list []App, a App) bool {
	for _, b := range list {
		if sameApp(a, b) {
			return true
		}
	}
	return false
}

func (d *Desktop) inStart(a App) bool {
	list, _ := startList()
	return contains(list, a)
}

// pinStart adds a to the user's Start menu (starting from the system list
// the first time).
func (d *Desktop) pinStart(a App) {
	list, _ := startList()
	if contains(list, a) {
		d.say(a.Name + " is already in the Start menu.")
		return
	}
	if d.saveList(userFile("apps"), "Start menu", append(list, a)) {
		d.say(a.Name + " added to the Start menu.")
	}
}

func (d *Desktop) unpinStart(a App) {
	list, _ := startList()
	var kept []App
	for _, b := range list {
		if !sameApp(a, b) {
			kept = append(kept, b)
		}
	}
	if d.saveList(userFile("apps"), "Start menu", kept) {
		d.say(a.Name + " removed from the Start menu.")
	}
}

// saveList writes apps to path in the apps file format.
func (d *Desktop) saveList(path, what string, apps []App) bool {
	var b strings.Builder
	b.WriteString("# " + what + ": one app per line, \"Name|command|icon\" (icon optional; an empty command opens the shell).\n")
	b.WriteString("# desk writes this file when you add or remove apps; editing it by hand works too.\n")
	for _, a := range apps {
		if strings.ContainsAny(a.Name+a.Cmd+a.Icon, "|\n") {
			d.say("A command with | in it cannot be saved; wrap it in a script.")
			return false
		}
		b.WriteString(a.Name + "|" + a.Cmd)
		if a.Icon != "" {
			b.WriteString("|" + a.Icon)
		}
		b.WriteString("\n")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		d.say("Could not save: " + err.Error())
		return false
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		d.say("Could not save: " + err.Error())
		return false
	}
	if err := os.Rename(tmp, path); err != nil {
		d.say("Could not save: " + err.Error())
		return false
	}
	d.apps = loadApps()
	d.loadShortcuts()
	return true
}

// installed keeps the apps whose program is on this system, so one list can
// serve machines with different apps installed.
func installed(apps []App) []App {
	var out []App
	for _, a := range apps {
		f := strings.Fields(a.Cmd)
		if len(f) == 0 { // the user's shell
			out = append(out, a)
			continue
		}
		if _, err := exec.LookPath(f[0]); err == nil {
			out = append(out, a)
		}
	}
	return out
}

func readApps(path string) []App {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var apps []App
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fs := strings.SplitN(line, "|", 3)
		a := App{Name: strings.TrimSpace(fs[0])}
		if len(fs) > 1 {
			a.Cmd = strings.TrimSpace(fs[1])
		}
		if len(fs) > 2 {
			a.Icon = strings.TrimSpace(fs[2])
		}
		if a.Name != "" {
			apps = append(apps, a)
		}
	}
	return apps
}

func (a App) command() *exec.Cmd {
	if a.Cmd == "" {
		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "/bin/sh"
		}
		return exec.Command(shell, "-l")
	}
	return exec.Command("/bin/sh", "-c", "exec "+a.Cmd)
}

// appEnv is the environment apps start with: the server's, with a terminal
// type every app understands.
func appEnv() []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "TERM=") || strings.HasPrefix(kv, "COLORTERM=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
}
