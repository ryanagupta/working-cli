package brand

import (
	"math"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
)

// The Working mark, traced from useworking.app/media/working-mark-black.webp
// into polygons on a 64×64 grid: two slanted bars and six wedges.
type pt struct{ x, y float64 }

var markPolys = [][]pt{
	{{31.7, 4}, {22, 50.5}, {12.3, 59.5}, {21, 12}},  // left bar
	{{51.7, 4}, {42, 50.5}, {32.3, 59.5}, {41, 12}},  // right bar
	{{16, 17.8}, {15, 27.3}, {4.8, 27.3}},            // upper-left wedge
	{{31, 18}, {36, 18}, {34.3, 27.4}, {29.3, 27.4}}, // upper-middle block
	{{51.3, 18}, {61.5, 18}, {50.3, 27.2}},           // upper-right wedge
	{{12.8, 36}, {11.6, 45.5}, {1, 45.5}},            // lower-left wedge
	{{28, 36}, {33, 36}, {31.3, 45.5}, {26.5, 45.5}}, // lower-middle block
	{{45.6, 36}, {55.6, 36}, {46.4, 45.5}},           // lower-right wedge
}

func inPoly(p []pt, x, y float64) bool {
	in := false
	j := len(p) - 1
	for i := range p {
		if (p[i].y > y) != (p[j].y > y) &&
			x < (p[j].x-p[i].x)*(y-p[i].y)/(p[j].y-p[i].y)+p[i].x {
			in = !in
		}
		j = i
	}
	return in
}

func inMark(x, y float64) bool {
	for _, p := range markPolys {
		if inPoly(p, x, y) {
			return true
		}
	}
	return false
}

var (
	bmMu    sync.Mutex
	bmCache = map[int][][]bool{}
)

// bitmap rasterises the mark at size×size pixels with 4×4 supersampling.
func bitmap(size int) [][]bool {
	bmMu.Lock()
	defer bmMu.Unlock()
	if g, ok := bmCache[size]; ok {
		return g
	}
	const ss = 4
	g := make([][]bool, size)
	for y := range g {
		g[y] = make([]bool, size)
		for x := range g[y] {
			hits := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					px := (float64(x) + (float64(sx)+0.5)/ss) / float64(size) * 64
					py := (float64(y) + (float64(sy)+0.5)/ss) / float64(size) * 64
					if inMark(px, py) {
						hits++
					}
				}
			}
			g[y][x] = hits >= 7
		}
	}
	bmCache[size] = g
	return g
}

// bitmapRect rasterises the mark into a w×h grid (non-square pixels allowed).
func bitmapRect(w, h int) [][]bool {
	const ss = 4
	g := make([][]bool, h)
	for y := range g {
		g[y] = make([]bool, w)
		for x := range g[y] {
			hits := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					px := (float64(x) + (float64(sx)+0.5)/ss) / float64(w) * 64
					py := (float64(y) + (float64(sy)+0.5)/ss) / float64(h) * 64
					if inMark(px, py) {
						hits++
					}
				}
			}
			g[y][x] = hits >= 7
		}
	}
	return g
}

var quadrants = []string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛", "▗", "▚", "▐", "▜", "▄", "▙", "▟", "█"}

// LogoSmall draws the mark cols wide and cols/2 rows tall using quadrant
// blocks, which keep the slanted bars crisp at small sizes.
func LogoSmall(cols int) string {
	rows := cols / 2
	bm := bitmapRect(cols*2, rows*2)
	p := P()
	var b strings.Builder
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			bits := 0
			if bm[2*r][2*c] {
				bits |= 1
			}
			if bm[2*r][2*c+1] {
				bits |= 2
			}
			if bm[2*r+1][2*c] {
				bits |= 4
			}
			if bm[2*r+1][2*c+1] {
				bits |= 8
			}
			if bits == 0 {
				b.WriteByte(' ')
				continue
			}
			t := (float64(c)/float64(cols) + 1 - float64(r)/float64(rows)) / 2 * 0.9
			b.WriteString(C(Lerp(p.Blue, p.Sky, t)).Render(quadrants[bits]))
		}
		if r < rows-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// Pixel is one half-cell of a half-block image.
type Pixel struct {
	On    bool
	Color string
}

// HalfBlocks draws a w×h pixel image using ▀ ▄ █, two pixels per cell.
func HalfBlocks(w, h int, px func(x, y int) Pixel) string {
	var b strings.Builder
	for y := 0; y < h; y += 2 {
		for x := 0; x < w; x++ {
			t := px(x, y)
			var u Pixel
			if y+1 < h {
				u = px(x, y+1)
			}
			switch {
			case t.On && u.On && t.Color == u.Color:
				b.WriteString(C(t.Color).Render("█"))
			case t.On && u.On:
				b.WriteString(lipgloss.NewStyle().
					Foreground(lipgloss.Color(t.Color)).
					Background(lipgloss.Color(u.Color)).Render("▀"))
			case t.On:
				b.WriteString(C(t.Color).Render("▀"))
			case u.On:
				b.WriteString(C(u.Color).Render("▄"))
			default:
				b.WriteByte(' ')
			}
		}
		if y+2 < h {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// LogoFX controls the animated logo.
type LogoFX struct {
	Reveal float64 // 0..1: share of pixels shown, in random order. ≥1 = all.
	Noise  float64 // 0..1: stray "variation" pixels around the mark.
	Shine  float64 // 0..1 position of a diagonal highlight; <0 = off.
	Frame  int     // animation frame, reseeds the noise.
}

// Logo draws the mark size pixels square (size/2 rows) with the brand gradient.
func Logo(size int) string { return LogoAnimated(size, LogoFX{Reveal: 1, Shine: -1}) }

// LogoAnimated draws the mark with reveal, noise and shine effects.
func LogoAnimated(size int, fx LogoFX) string {
	if size%2 == 1 {
		size++
	}
	bm := bitmap(size)
	p := P()
	fs := float64(size)
	return HalfBlocks(size, size, func(x, y int) Pixel {
		if bm[y][x] {
			order := Hash(x, y, 1)
			if fx.Reveal < 1 && order > fx.Reveal {
				return Pixel{}
			}
			// Gradient from blue (bottom-left) to sky (top-right), like the app icon.
			c := Lerp(p.Blue, p.Sky, ((float64(x)/fs)+(1-float64(y)/fs))/2*0.9)
			if fx.Reveal < 1 && order > fx.Reveal-0.1 {
				c = p.Shine // freshly "born" pixels flash
			}
			if fx.Shine >= 0 {
				d := (float64(x) + float64(y)) / (2 * fs)
				k := Clamp01(1 - math.Abs(d-fx.Shine)/0.12)
				c = Lerp(c, p.Shine, k*0.85)
			}
			return Pixel{true, c}
		}
		if fx.Noise > 0 && Hash(x, y, fx.Frame+7) < fx.Noise*0.12 {
			return Pixel{true, p.Faint}
		}
		return Pixel{}
	})
}
