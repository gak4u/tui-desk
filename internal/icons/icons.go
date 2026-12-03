// Package icons is the symbols the desktop and Settings draw instead of words.
//
// The default set comes from Nerd Fonts (Material Design icons). Ghostty, kitty
// and WezTerm have them built in, and any Nerd Font patched font has them. For
// a terminal without them, the plain set uses only common Unicode. Choose it
// in Settings ▸ Appearance, or with "icons = plain" in desk.conf (see package
// config).
//
// Each Nerd Font icon is followed by a space wherever it is drawn: terminals
// draw these icons up to two cells wide when the next cell is free.
package icons

import (
	"strings"

	"github.com/gak4u/tui-desk/internal/config"
)

// Set is one complete set of symbols.
type Set struct {
	Name string

	Start       string // the Start button's label, padded
	StartGlyph  string // the same symbol alone, for text that mentions it
	Min         string
	Max         string
	Restore     string
	Close       string
	Front       string // bring to front
	ShowDesktop string
	Cascade     string

	CPU    string
	Memory string
	Swap   string
	Load   string
	Uptime string

	Ethernet    string
	EthernetOff string
	Wifi        [5]string // by signal: unknown, then one to four bars
	WifiLimited string
	WifiOff     string
	NetOff      string // no network adapter at all
	VPN         string
	Gateway     string
	DNS         string
	Network     string // the Network page of Settings
	Palette     string // Appearance

	Clock    string
	Calendar string
	Zone     string
	Sync     string

	User     string
	Settings string
	Logout   string
	Power    string
	Refresh  string

	OK        string
	Error     string
	Busy      string
	RadioOn   string
	RadioOff  string
	Apply     string
	Undo      string
	Edit      string
	Search    string
	ToggleOn  string
	ToggleOff string

	Run    string // run a typed command
	Open   string
	Pin    string // add to the Start menu
	Unpin  string
	Add    string // add to the desktop
	Remove string

	// Apps by kind; see App.
	Files, Web, Terminal, Editor, Monitor, Commander, Workspace, Git, Generic string
}

// Nerd is the Nerd Fonts set (the default).
var Nerd = Set{
	Name:        "nerd",
	Start:       " \U000F003B  Start ", // md-apps
	StartGlyph:  "\U000F003B Start",
	Min:         "\U000F05B0", // md-window_minimize
	Max:         "\U000F05AF", // md-window_maximize
	Restore:     "\U000F05B2", // md-window_restore
	Close:       "\U000F05AD", // md-window_close
	Front:       "\U000F003E", // md-arrange_bring_to_front
	ShowDesktop: "\U000F01C4", // md-desktop_mac
	Cascade:     "\U000F0328", // md-layers

	CPU:    "\U000F0EE0", // md-cpu_64_bit
	Memory: "\U000F035B", // md-memory
	Swap:   "\U000F0FB4", // md-file_swap
	Load:   "\U000F04C5", // md-speedometer
	Uptime: "\U000F051B", // md-timer_outline

	Ethernet:    "\U000F0200", // md-ethernet
	EthernetOff: "\U000F0202", // md-ethernet_cable_off
	Wifi: [5]string{
		"\U000F05A9", // md-wifi
		"\U000F091F", // md-wifi_strength_1
		"\U000F0922", // md-wifi_strength_2
		"\U000F0925", // md-wifi_strength_3
		"\U000F0928", // md-wifi_strength_4
	},
	WifiLimited: "\U000F092B", // md-wifi_strength_alert_outline
	WifiOff:     "\U000F092E", // md-wifi_strength_off_outline
	NetOff:      "\U000F0C9B", // md-network_off
	VPN:         "\U000F0582", // md-vpn
	Gateway:     "\U000F11E2", // md-router
	DNS:         "\U000F01D6", // md-dns
	Network:     "\U000F06F3", // md-network
	Palette:     "\U000F03D8", // md-palette

	Clock:    "\U000F0150", // md-clock_outline
	Calendar: "\U000F00ED", // md-calendar
	Zone:     "\U000F01E7", // md-earth
	Sync:     "\U000F04E6", // md-sync

	User:     "\U000F0004", // md-account
	Settings: "\U000F0493", // md-cog
	Logout:   "\U000F0343", // md-logout
	Power:    "\U000F0425", // md-power
	Refresh:  "\U000F0450", // md-refresh

	OK:        "\U000F05E0", // md-check_circle
	Error:     "\U000F0159", // md-close_circle
	Busy:      "\U000F051F", // md-timer_sand
	RadioOn:   "\U000F043E", // md-radiobox_marked
	RadioOff:  "\U000F043D", // md-radiobox_blank
	Apply:     "\U000F012C", // md-check
	Undo:      "\U000F054C", // md-undo
	Edit:      "\U000F03EB", // md-pencil
	Search:    "\U000F0349", // md-magnify
	ToggleOn:  "\U000F0521", // md-toggle_switch
	ToggleOff: "\U000F0A19", // md-toggle_switch_off_outline

	Run:    "\U000F040A", // md-play
	Open:   "\U000F03CC", // md-open_in_new
	Pin:    "\U000F0403", // md-pin
	Unpin:  "\U000F0404", // md-pin_off
	Add:    "\U000F0415", // md-plus
	Remove: "\U000F01B4", // md-delete

	Files:     "\U000F024B", // md-folder
	Web:       "\U000F059F", // md-web
	Terminal:  "",          // oct-terminal
	Editor:    "\U000F0DC8", // md-file_document_edit
	Monitor:   "\U000F0A07", // md-monitor_dashboard
	Commander: "\U000F0253", // md-folder_multiple
	Workspace: "\U000F0BCC", // md-view_split_vertical
	Git:       "\U000F02A2", // md-git
	Generic:   "\U000F0614", // md-application_outline
}

// Plain uses only symbols common fonts have.
var Plain = Set{
	Name:        "plain",
	Start:       " ◆ Start ",
	StartGlyph:  "◆ Start",
	Min:         "─",
	Max:         "□",
	Restore:     "❐",
	Close:       "✕",
	Front:       "▲",
	ShowDesktop: "▭",
	Cascade:     "❒",

	CPU:    "▣",
	Memory: "▦",
	Swap:   "⇄",
	Load:   "≈",
	Uptime: "◷",

	Ethernet:    "⇅",
	EthernetOff: "⇅",
	Wifi:        [5]string{"◠", "◠", "◠", "◠", "◠"},
	WifiLimited: "◠",
	WifiOff:     "◠",
	NetOff:      "○",
	VPN:         "⛨",
	Gateway:     "→",
	DNS:         "≡",
	Network:     "⇅",
	Palette:     "◐",

	Clock:    "◷",
	Calendar: "▦",
	Zone:     "◍",
	Sync:     "↻",

	User:     "☺",
	Settings: "⚙",
	Logout:   "↪",
	Power:    "■",
	Refresh:  "↻",

	OK:        "✓",
	Error:     "✕",
	Busy:      "⟳",
	RadioOn:   "(•)",
	RadioOff:  "( )",
	Apply:     "✓",
	Undo:      "↶",
	Edit:      "✎",
	Search:    "⌕",
	ToggleOn:  "●",
	ToggleOff: "○",

	Run:    "▶",
	Open:   "↗",
	Pin:    "★",
	Unpin:  "☆",
	Add:    "+",
	Remove: "✕",

	Files:     "▤",
	Web:       "◍",
	Terminal:  "❯",
	Editor:    "✎",
	Monitor:   "▥",
	Commander: "◫",
	Workspace: "⧉",
	Git:       "±",
	Generic:   "•",
}

// Get is the set chosen in desk.conf: Nerd Fonts unless it says plain.
func Get() *Set {
	if config.Get().Icons == "plain" {
		return &Plain
	}
	return &Nerd
}

// WifiSignal is the Wi-Fi symbol for a signal of pct percent (-1 unknown).
func (s *Set) WifiSignal(pct int) string {
	if pct < 0 {
		return s.Wifi[0]
	}
	return s.Wifi[1+min(3, pct/25)]
}

// App picks an app's symbol from its name: a Start menu name such as "Text
// Editor", or a program such as "nvim".
func (s *Set) App(name string) string {
	n := strings.ToLower(name)
	if k, ok := programs[n]; ok {
		n = k
	}
	switch {
	case strings.Contains(n, "file"):
		return s.Files
	case strings.Contains(n, "web") || strings.Contains(n, "browser"):
		return s.Web
	case strings.Contains(n, "terminal") || strings.Contains(n, "shell"):
		return s.Terminal
	case strings.Contains(n, "edit"):
		return s.Editor
	case strings.Contains(n, "monitor"):
		return s.Monitor
	case strings.Contains(n, "command"):
		return s.Commander
	case strings.Contains(n, "herdr") || strings.Contains(n, "workspace"):
		return s.Workspace
	case strings.Contains(n, "git"):
		return s.Git
	case strings.Contains(n, "setting"):
		return s.Settings
	}
	return s.Generic
}

// Known reports whether name is a well-known program (search ranks these
// first among equal matches).
func Known(name string) bool { _, ok := programs[strings.ToLower(name)]; return ok }

// programs maps well-known programs to the kind of app they are.
var programs = map[string]string{
	"yazi": "files", "ranger": "files", "lf": "files", "nnn": "files", "vifm": "files", "broot": "files",
	"mc": "commander", "far2l": "commander",
	"browsh": "web", "w3m": "web", "lynx": "web", "links": "web", "elinks": "web", "carbonyl": "web", "chawan": "web", "cha": "web",
	"sh": "shell", "bash": "shell", "zsh": "shell", "fish": "shell", "nu": "shell", "ash": "shell",
	"vi": "edit", "vim": "edit", "nvim": "edit", "nano": "edit", "micro": "edit", "emacs": "edit", "hx": "edit", "helix": "edit", "kak": "edit",
	"top": "monitor", "htop": "monitor", "btop": "monitor", "btm": "monitor", "glances": "monitor", "gotop": "monitor",
	"lazygit": "git", "tig": "git", "gitui": "git",
	"tmux": "workspace", "zellij": "workspace", "screen": "workspace",
}
