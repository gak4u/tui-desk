package desktop

import (
	"image/color"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/gak4u/tui-desk/internal/icons"
	"github.com/gak4u/tui-desk/internal/theme"
)

// The palette the desktop draws with. applyTheme fills it from the theme in
// the user's preferences; everything runs on the server loop, so these are
// only read and written there.
var (
	cur *theme.Theme

	wallText color.Color

	barBg, barText, barDim, barHover color.Color
	accent, accentHi, accentDim      color.Color
	accentFg                         color.Color
	offline, online, limited         color.Color // also critical, calm and busy load

	taskBg, taskFocusBg, taskFocusHover color.Color

	titleFocus, titleIdle, titleText, titleTextDim color.Color
	edgeFocus, edgeIdle, btnHover, closeHover      color.Color

	popBg, popText, popDim, popEdge, popSel, popHead, popIcon color.Color
	shadowCol                                                 color.Color

	noticeBg, noticeFg color.Color
	tipBg, tipText     color.Color
)

func init() { applyTheme(theme.Default()) }

func applyTheme(t *theme.Theme) {
	cur = t
	dark := theme.Mix(t.Crust, color.Black, 0.5)
	if t.Light {
		dark = theme.Mix(t.Crust, color.Black, 0.25)
	}

	wallText = t.Text

	barBg = t.Crust
	barText = t.Text
	barDim = t.Overlay
	barHover = t.Surface0
	accent = t.Accent
	accentHi = mix(t.Accent, color.White, 0.2)
	accentDim = mix(t.Accent, t.Crust, 0.35)
	accentFg = color.Color(color.White)
	if theme.Luma(t.Accent) > 0.5 {
		accentFg = t.Crust
	}
	offline, online, limited = t.Red, t.Green, t.Yellow

	taskBg = t.Mantle
	taskFocusBg = t.Surface0
	taskFocusHover = t.Surface1

	titleFocus = t.Surface0
	titleIdle = t.Mantle
	titleText = t.Text
	titleTextDim = t.Overlay
	edgeFocus = t.Accent
	edgeIdle = t.Surface1
	btnHover = t.Surface1
	closeHover = t.Red

	popBg = t.Mantle
	popText = t.Text
	popDim = t.Overlay
	popEdge = t.Surface1
	popSel = t.Accent
	popHead = t.Surface0
	popIcon = t.Accent
	shadowCol = dark

	noticeBg, noticeFg = t.Yellow, t.Crust
	tipBg, tipText = t.Surface0, t.Text
}

// appIcon picks an app's symbol: the one its entry in the apps file gives, or
// one for its name from the icon set.
func appIcon(a App) string {
	if a.Icon != "" {
		return a.Icon
	}
	return icons.Get().App(a.Name)
}

func mix(a, b color.Color, t float64) color.Color { return theme.Mix(a, b, t) }

func style(fg, bg color.Color, attrs uint8) uv.Style {
	return uv.Style{Fg: fg, Bg: bg, Attrs: attrs}
}

// shade darkens the cells of r already in buf, to draw a drop shadow. Cells
// with the terminal's default colours get the shadow colour.
func shade(buf *uv.RenderBuffer, r rect, clip rect) {
	r = intersect(r, clip)
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c := buf.CellAt(x, y)
			if c == nil || c.Width == 0 {
				continue
			}
			n := *c
			if n.Style.Bg == nil {
				n.Style.Bg = shadowCol
			} else {
				n.Style.Bg = mix(n.Style.Bg, shadowCol, 0.55)
			}
			if n.Style.Fg != nil {
				n.Style.Fg = mix(n.Style.Fg, shadowCol, 0.55)
			} else {
				n.Style.Fg = barDim
			}
			buf.SetCell(x, y, &n)
		}
	}
}

type uiColor = color.Color
