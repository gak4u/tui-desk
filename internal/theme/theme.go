// Package theme is the colour schemes the desktop and Settings can wear: the
// palettes most terminal apps ship (Catppuccin, Tokyo Night, Gruvbox, Nord,
// Dracula, Rosé Pine, Everforest, Kanagawa, Solarized, One Dark). A theme
// colours the desktop's own parts, the wallpaper, and the sixteen ANSI colours
// and default colours of the apps in windows.
package theme

import (
	"fmt"
	"image/color"
)

// Theme is one colour scheme. Roles follow Catppuccin's names: Crust is the
// deepest background (taskbar), then Mantle, Base (window contents), the
// Surfaces (title bars, controls), Overlay (quiet text), Subtext and Text.
type Theme struct {
	ID, Name string
	Light    bool

	Crust, Mantle, Base          color.Color
	Surface0, Surface1, Surface2 color.Color
	Overlay, Subtext, Text       color.Color
	Accent                       color.Color
	Red, Green, Yellow, Blue     color.Color
	Magenta, Cyan, Orange        color.Color
	Wall                         [4]color.Color // the wallpaper's colours
	ANSI                         [16]color.Color
}

type spec struct {
	id, name string
	light    bool
	// Empty crust or mantle are made from base.
	crust, mantle, base, s0, s1, s2, overlay, subtext, text string
	accent, red, green, yellow, blue, magenta, cyan, orange string
	wall                                                    [4]string
}

var specs = []spec{
	{id: "catppuccin-mocha", name: "Catppuccin Mocha",
		crust: "#11111b", mantle: "#181825", base: "#1e1e2e", s0: "#313244", s1: "#45475a", s2: "#585b70",
		overlay: "#7f849c", subtext: "#a6adc8", text: "#cdd6f4",
		accent: "#cba6f7", red: "#f38ba8", green: "#a6e3a1", yellow: "#f9e2af", blue: "#89b4fa",
		magenta: "#f5c2e7", cyan: "#94e2d5", orange: "#fab387",
		wall: [4]string{"#cba6f7", "#89b4fa", "#f5c2e7", "#94e2d5"}},
	{id: "catppuccin-latte", name: "Catppuccin Latte", light: true,
		crust: "#dce0e8", mantle: "#e6e9ef", base: "#eff1f5", s0: "#ccd0da", s1: "#bcc0cc", s2: "#acb0be",
		overlay: "#8c8fa1", subtext: "#6c6f85", text: "#4c4f69",
		accent: "#8839ef", red: "#d20f39", green: "#40a02b", yellow: "#df8e1d", blue: "#1e66f5",
		magenta: "#ea76cb", cyan: "#179299", orange: "#fe640b",
		wall: [4]string{"#8839ef", "#1e66f5", "#ea76cb", "#04a5e5"}},
	{id: "tokyo-night", name: "Tokyo Night",
		crust: "#13131a", mantle: "#16161e", base: "#1a1b26", s0: "#292e42", s1: "#3b4261", s2: "#414868",
		overlay: "#565f89", subtext: "#a9b1d6", text: "#c0caf5",
		accent: "#7aa2f7", red: "#f7768e", green: "#9ece6a", yellow: "#e0af68", blue: "#7aa2f7",
		magenta: "#bb9af7", cyan: "#7dcfff", orange: "#ff9e64",
		wall: [4]string{"#bb9af7", "#7aa2f7", "#f7768e", "#7dcfff"}},
	{id: "gruvbox-dark", name: "Gruvbox Dark",
		mantle: "#1d2021", base: "#282828", s0: "#3c3836", s1: "#504945", s2: "#665c54",
		overlay: "#928374", subtext: "#bdae93", text: "#ebdbb2",
		accent: "#fe8019", red: "#fb4934", green: "#b8bb26", yellow: "#fabd2f", blue: "#83a598",
		magenta: "#d3869b", cyan: "#8ec07c", orange: "#fe8019",
		wall: [4]string{"#fe8019", "#d3869b", "#fabd2f", "#83a598"}},
	{id: "nord", name: "Nord",
		base: "#2e3440", s0: "#3b4252", s1: "#434c5e", s2: "#4c566a",
		overlay: "#616e88", subtext: "#d8dee9", text: "#eceff4",
		accent: "#88c0d0", red: "#bf616a", green: "#a3be8c", yellow: "#ebcb8b", blue: "#81a1c1",
		magenta: "#b48ead", cyan: "#8fbcbb", orange: "#d08770",
		wall: [4]string{"#5e81ac", "#88c0d0", "#b48ead", "#8fbcbb"}},
	{id: "dracula", name: "Dracula",
		crust: "#191a21", mantle: "#21222c", base: "#282a36", s0: "#343746", s1: "#44475a", s2: "#565a73",
		overlay: "#6272a4", subtext: "#c8c8d0", text: "#f8f8f2",
		accent: "#bd93f9", red: "#ff5555", green: "#50fa7b", yellow: "#f1fa8c", blue: "#bd93f9",
		magenta: "#ff79c6", cyan: "#8be9fd", orange: "#ffb86c",
		wall: [4]string{"#bd93f9", "#ff79c6", "#8be9fd", "#6272a4"}},
	{id: "rose-pine", name: "Rosé Pine",
		mantle: "#16141f", base: "#191724", s0: "#26233a", s1: "#403d52", s2: "#524f67",
		overlay: "#6e6a86", subtext: "#908caa", text: "#e0def4",
		accent: "#c4a7e7", red: "#eb6f92", green: "#31748f", yellow: "#f6c177", blue: "#9ccfd8",
		magenta: "#c4a7e7", cyan: "#ebbcba", orange: "#f6c177",
		wall: [4]string{"#c4a7e7", "#eb6f92", "#31748f", "#f6c177"}},
	{id: "everforest", name: "Everforest",
		mantle: "#232a2e", base: "#2d353b", s0: "#343f44", s1: "#3d484d", s2: "#475258",
		overlay: "#7a8478", subtext: "#9da9a0", text: "#d3c6aa",
		accent: "#a7c080", red: "#e67e80", green: "#a7c080", yellow: "#dbbc7f", blue: "#7fbbb3",
		magenta: "#d699b6", cyan: "#83c092", orange: "#e69875",
		wall: [4]string{"#a7c080", "#83c092", "#7fbbb3", "#dbbc7f"}},
	{id: "kanagawa", name: "Kanagawa",
		mantle: "#16161d", base: "#1f1f28", s0: "#2a2a37", s1: "#363646", s2: "#54546d",
		overlay: "#727169", subtext: "#c8c093", text: "#dcd7ba",
		accent: "#7e9cd8", red: "#e46876", green: "#98bb6c", yellow: "#e6c384", blue: "#7e9cd8",
		magenta: "#957fb8", cyan: "#7aa89f", orange: "#ffa066",
		wall: [4]string{"#2d4f67", "#7e9cd8", "#957fb8", "#d27e99"}},
	{id: "solarized-dark", name: "Solarized Dark",
		base: "#002b36", s0: "#073642", s1: "#0e4552", s2: "#586e75",
		overlay: "#657b83", subtext: "#839496", text: "#93a1a1",
		accent: "#268bd2", red: "#dc322f", green: "#859900", yellow: "#b58900", blue: "#268bd2",
		magenta: "#d33682", cyan: "#2aa198", orange: "#cb4b16",
		wall: [4]string{"#268bd2", "#2aa198", "#6c71c4", "#d33682"}},
	{id: "one-dark", name: "One Dark",
		mantle: "#21252b", base: "#282c34", s0: "#2c313a", s1: "#3e4452", s2: "#4b5263",
		overlay: "#5c6370", subtext: "#9da5b4", text: "#abb2bf",
		accent: "#61afef", red: "#e06c75", green: "#98c379", yellow: "#e5c07b", blue: "#61afef",
		magenta: "#c678dd", cyan: "#56b6c2", orange: "#d19a66",
		wall: [4]string{"#61afef", "#c678dd", "#56b6c2", "#e06c75"}},
}

// All is every theme, in the order Settings lists them.
var All = build()

// Default is the theme used when the preference names none we know.
func Default() *Theme { return All[0] }

// ByID finds a theme, or gives the default.
func ByID(id string) *Theme {
	for _, t := range All {
		if t.ID == id {
			return t
		}
	}
	return Default()
}

// Wallpapers are the background styles, in the order Settings lists them.
var Wallpapers = []struct{ ID, Name string }{
	{"aurora", "Aurora"},
	{"waves", "Waves"},
	{"gradient", "Gradient"},
	{"solid", "Solid"},
}

func build() []*Theme {
	var out []*Theme
	for _, s := range specs {
		t := &Theme{ID: s.id, Name: s.name, Light: s.light}
		t.Base = Hex(s.base)
		t.Mantle = orMix(s.mantle, t.Base, s.light, 0.18)
		t.Crust = orMix(s.crust, t.Base, s.light, 0.32)
		t.Surface0, t.Surface1, t.Surface2 = Hex(s.s0), Hex(s.s1), Hex(s.s2)
		t.Overlay, t.Subtext, t.Text = Hex(s.overlay), Hex(s.subtext), Hex(s.text)
		t.Accent = Hex(s.accent)
		t.Red, t.Green, t.Yellow, t.Blue = Hex(s.red), Hex(s.green), Hex(s.yellow), Hex(s.blue)
		t.Magenta, t.Cyan, t.Orange = Hex(s.magenta), Hex(s.cyan), Hex(s.orange)
		for i, w := range s.wall {
			t.Wall[i] = Hex(w)
		}
		t.ANSI = ansi(t)
		out = append(out, t)
	}
	return out
}

// ansi makes the sixteen terminal colours the way these themes' terminal ports
// do: the theme's own red, green, yellow, blue, magenta and cyan, slightly
// brighter for the bright half, and black and white from its greys.
func ansi(t *Theme) [16]color.Color {
	var p [16]color.Color
	hues := []color.Color{t.Red, t.Green, t.Yellow, t.Blue, t.Magenta, t.Cyan}
	for i, c := range hues {
		p[1+i] = c
		if t.Light {
			p[9+i] = Mix(c, color.Black, 0.1)
		} else {
			p[9+i] = Mix(c, color.White, 0.12)
		}
	}
	if t.Light {
		p[0], p[8], p[7], p[15] = t.Subtext, t.Overlay, t.Surface2, t.Surface1
	} else {
		p[0], p[8], p[7], p[15] = t.Surface1, t.Surface2, t.Subtext, t.Text
	}
	return p
}

func orMix(hex string, base color.Color, light bool, t float64) color.Color {
	if hex != "" {
		return Hex(hex)
	}
	if light {
		return Mix(base, color.Black, t*0.3)
	}
	return Mix(base, color.Black, t)
}

// Hex parses #rrggbb.
func Hex(s string) color.Color {
	var r, g, b uint8
	_, _ = fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b)
	return color.RGBA{r, g, b, 0xff}
}

// RGB splits a colour into 8-bit channels.
func RGB(c color.Color) (r, g, b uint8) {
	cr, cg, cb, _ := c.RGBA()
	return uint8(cr >> 8), uint8(cg >> 8), uint8(cb >> 8)
}

// Mix blends a toward b by t (0..1).
func Mix(a, b color.Color, t float64) color.Color {
	ar, ag, ab := RGB(a)
	br, bg, bb := RGB(b)
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return color.RGBA{f(ar, br), f(ag, bg), f(ab, bb), 0xff}
}

// Luma is a colour's perceived brightness, 0..1.
func Luma(c color.Color) float64 {
	r, g, b := RGB(c)
	return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255
}

// HexOf formats a colour as #rrggbb.
func HexOf(c color.Color) string {
	r, g, b := RGB(c)
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}
