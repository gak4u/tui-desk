package desktop

import (
	"image/color"
	"math"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/gak4u/tui-desk/internal/theme"
)

// The wallpaper is painted in the theme's colours at two pixels per cell: each
// cell is an upper half block (▀) whose foreground is the top pixel and whose
// background is the bottom one, so gradients are twice as smooth vertically.
// It is painted once per theme, style and size, and kept.
type wallpaper struct {
	key   string
	w, h  int
	cells []uv.Cell
	under []color.Color // each cell's mean colour, for text drawn on the wallpaper
}

func (d *Desktop) wallpaper() *wallpaper {
	a := d.area()
	key := cur.ID + "/" + d.wallStyle
	if wp := d.wall; wp != nil && wp.key == key && wp.w == a.W && wp.h == a.H {
		return wp
	}
	paint := paintFor(d.wallStyle, cur)
	pw, ph := a.W, a.H*2
	px := make([]color.Color, pw*ph)
	for y := 0; y < ph; y++ {
		for x := 0; x < pw; x++ {
			px[y*pw+x] = paint((float64(x)+0.5)/float64(pw), (float64(y)+0.5)/float64(ph), ph)
		}
	}
	wp := &wallpaper{key: key, w: a.W, h: a.H, cells: make([]uv.Cell, a.W*a.H), under: make([]color.Color, a.W*a.H)}
	for y := 0; y < a.H; y++ {
		for x := 0; x < a.W; x++ {
			top, bot := px[2*y*pw+x], px[(2*y+1)*pw+x]
			i := y*a.W + x
			wp.under[i] = mix(top, bot, 0.5)
			if same(top, bot) {
				wp.cells[i] = uv.Cell{Content: " ", Width: 1, Style: style(nil, top, 0)}
			} else {
				wp.cells[i] = uv.Cell{Content: "▀", Width: 1, Style: style(top, bot, 0)}
			}
		}
	}
	d.wall = wp
	return wp
}

// drawWallpaper fills the desktop area.
func (d *Desktop) drawWallpaper(buf *uv.RenderBuffer) {
	wp := d.wallpaper()
	for y := 0; y < wp.h; y++ {
		for x := 0; x < wp.w; x++ {
			buf.SetCell(x, y, &wp.cells[y*wp.w+x])
		}
	}
}

// wallBg is the wallpaper's colour under cell (x, y), for text drawn on it.
func (d *Desktop) wallBg(x, y int) color.Color {
	wp := d.wallpaper()
	if x < 0 || y < 0 || x >= wp.w || y >= wp.h {
		return barBg
	}
	return wp.under[y*wp.w+x]
}

func same(a, b color.Color) bool {
	ar, ag, ab := theme.RGB(a)
	br, bg, bb := theme.RGB(b)
	return ar == br && ag == bg && ab == bb
}

// A painter gives the colour at (x, y), both 0..1 across the desktop; ph is the
// height in pixels, for edges one pixel soft.
type painter func(x, y float64, ph int) color.Color

func paintFor(style string, t *theme.Theme) painter {
	switch style {
	case "waves":
		return waves(t)
	case "gradient":
		return gradient(t)
	case "solid":
		return func(x, y float64, _ int) color.Color { return mix(t.Mantle, t.Accent, 0.07) }
	default:
		return aurora(t)
	}
}

// glow blends c toward col in a soft ellipse centred on (cx, cy).
func glow(c, col color.Color, x, y, cx, cy, rx, ry, k float64) color.Color {
	dx, dy := (x-cx)/rx, (y-cy)/ry
	return mix(c, col, k*math.Exp(-(dx*dx+dy*dy)))
}

func wave(x, f, p float64) float64 { return math.Sin(2 * math.Pi * (x*f + p)) }

// aurora: soft glows of the theme's colours on its night, and a ribbon of light
// across the middle.
func aurora(t *theme.Theme) painter {
	w := t.Wall
	k := 1.0
	if t.Light {
		k = 0.8
	}
	return func(x, y float64, _ int) color.Color {
		c := mix(t.Crust, t.Base, y)
		c = glow(c, w[1], x, y, 0.85, 0.15, 0.40, 0.55, 0.70*k)
		c = glow(c, w[0], x, y, 0.12, 0.90, 0.45, 0.60, 0.75*k)
		c = glow(c, w[2], x, y, 1.00, 1.00, 0.30, 0.45, 0.60*k)
		c = glow(c, w[3], x, y, 0.40, -0.05, 0.30, 0.25, 0.45*k)
		mid := 0.52 + 0.13*wave(x, 1.1, 0.1) + 0.05*wave(x, 2.7, 0.4)
		dy := (y - mid) / 0.075
		f := 0.5 * k * math.Exp(-dy*dy) * (0.65 + 0.35*wave(x, 0.8, 0.2))
		return mix(c, mix(w[3], w[0], x), f)
	}
}

// waves: layered hills in the theme's colours under an evening sky with a
// low sun.
func waves(t *theme.Theme) painter {
	w := t.Wall
	deep := t.Crust
	return func(x, y float64, ph int) color.Color {
		c := mix(t.Crust, mix(t.Base, w[1], 0.5), math.Min(1, y/0.55))
		c = glow(c, w[3], x, y, 0.72, 0.34, 0.22, 0.26, 0.7)
		c = glow(c, mix(w[3], color.White, 0.4), x, y, 0.72, 0.34, 0.05, 0.08, 0.8)
		for i := 0; i < 4; i++ {
			k := float64(i)
			edge := 0.42 + 0.13*k + 0.05*wave(x, 0.6+0.3*k, 0.17*k) + 0.025*wave(x, 1.9+0.4*k, 0.5+0.3*k)
			a := math.Max(0, math.Min(1, (y-edge)*float64(ph)+0.5)) // one pixel of softness
			if a == 0 {
				continue
			}
			layer := mix(w[i], deep, 0.05+0.13*k)
			layer = mix(mix(layer, color.White, 0.08), deep, math.Min(0.5, (y-edge)*1.2)) // lit at the crest, darker toward the foot
			c = mix(c, layer, a)
		}
		return c
	}
}

// gradient: a diagonal blend through three of the theme's colours.
func gradient(t *theme.Theme) painter {
	w := t.Wall
	dim := t.Crust
	if t.Light {
		dim = t.Base
	}
	return func(x, y float64, _ int) color.Color {
		u := math.Max(0, math.Min(1, 0.65*x+0.35*y))
		var c color.Color
		if u < 0.5 {
			c = mix(w[0], w[1], u*2)
		} else {
			c = mix(w[1], w[2], (u-0.5)*2)
		}
		return mix(c, dim, 0.35)
	}
}
