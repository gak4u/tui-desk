// Package config is the user's desktop preferences: theme, wallpaper, icons
// and whether the empty desktop shows its welcome message. They live in
// ~/.config/desk/desk.conf, one "key = value" per line, over the defaults in
// /etc/desk/desk.conf. Settings writes the user's file;
// the desktop server notices the change within a second and redraws.
package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Config is the preferences in effect.
type Config struct {
	Theme     string // a theme ID, such as "catppuccin-mocha"
	Wallpaper string // "aurora", "waves", "gradient" or "solid"
	Icons     string // "nerd" or "plain"
	Welcome   string // "show" or "hide": the message on an empty desktop
}

// Defaults when neither file says otherwise.
var Defaults = Config{Theme: "catppuccin-mocha", Wallpaper: "aurora", Icons: "nerd", Welcome: "show"}

// SystemFile holds the defaults for every user.
const SystemFile = "/etc/desk/desk.conf"

var (
	mu     sync.Mutex
	cur    Config
	stamp  string // modification times of the files cur was read from
	loaded bool
)

// UserFile is the user's own preferences file: $XDG_CONFIG_HOME/desk/desk.conf,
// or ~/.config/desk/desk.conf, on every system (macOS included, as terminal
// apps do there).
func UserFile() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "desk", "desk.conf")
}

// Get is the preferences, read once and then kept until Refresh sees a change.
func Get() Config {
	mu.Lock()
	defer mu.Unlock()
	if !loaded {
		load()
	}
	return cur
}

// Refresh re-reads the files if either changed, and reports whether it did.
func Refresh() bool {
	mu.Lock()
	defer mu.Unlock()
	if loaded && stamps() == stamp {
		return false
	}
	old := cur
	load()
	return cur != old
}

func stamps() string {
	var b strings.Builder
	for _, f := range []string{SystemFile, UserFile()} {
		if fi, err := os.Stat(f); err == nil {
			b.WriteString(fi.ModTime().Format(time.RFC3339Nano))
		}
		b.WriteByte('|')
	}
	return b.String()
}

func load() {
	stamp = stamps()
	c := Defaults
	for _, f := range []string{SystemFile, UserFile()} {
		kv := read(f)
		if v := kv["theme"]; v != "" {
			c.Theme = v
		}
		if v := kv["wallpaper"]; v != "" {
			c.Wallpaper = v
		}
		if v := kv["icons"]; v != "" {
			c.Icons = v
		}
		if v := kv["welcome"]; v != "" {
			c.Welcome = v
		}
	}
	cur, loaded = c, true
}

func read(path string) map[string]string {
	kv := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return kv
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			kv[strings.ToLower(strings.TrimSpace(k))] = strings.ToLower(strings.TrimSpace(v))
		}
	}
	return kv
}

// Set saves one preference in the user's file, keeping its other lines.
func Set(key, value string) error {
	path := UserFile()
	var lines []string
	if b, err := os.ReadFile(path); err == nil {
		lines = strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	}
	line := key + " = " + value
	found := false
	for i, l := range lines {
		if k, _, ok := strings.Cut(l, "="); ok && strings.EqualFold(strings.TrimSpace(k), key) &&
			!strings.HasPrefix(strings.TrimSpace(l), "#") {
			lines[i], found = line, true
		}
	}
	if !found {
		if len(lines) == 0 {
			lines = append(lines, "# desk preferences (Settings ▸ Appearance writes this file)")
		}
		lines = append(lines, line)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	mu.Lock()
	load()
	mu.Unlock()
	return nil
}
