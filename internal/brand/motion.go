package brand

import (
	"fmt"
	"math"
	"strings"
	"time"
)

func Clamp01(t float64) float64 { return math.Max(0, math.Min(1, t)) }

// EaseOut approximates the site's cubic-bezier(.16,1,.3,1): fast start, long settle.
func EaseOut(t float64) float64 { return 1 - math.Pow(1-Clamp01(t), 4) }

func hexRGB(s string) (float64, float64, float64) {
	var r, g, b int
	fmt.Sscanf(strings.TrimPrefix(s, "#"), "%02x%02x%02x", &r, &g, &b)
	return float64(r), float64(g), float64(b)
}

// Lerp blends two #RRGGBB colors.
func Lerp(a, b string, t float64) string {
	t = Clamp01(t)
	r1, g1, b1 := hexRGB(a)
	r2, g2, b2 := hexRGB(b)
	return fmt.Sprintf("#%02X%02X%02X",
		int(r1+(r2-r1)*t+0.5), int(g1+(g2-g1)*t+0.5), int(b1+(b2-b1)*t+0.5))
}

// Hash is a deterministic pseudo-random number in [0,1).
func Hash(a, b, c int) float64 {
	h := uint32(a)*374761393 + uint32(b)*668265263 + uint32(c)*2246822519
	h = (h ^ (h >> 13)) * 1274126177
	h ^= h >> 16
	return float64(h%100000) / 100000
}

// Frame converts elapsed time to a 30fps frame number.
func Frame(d time.Duration) int { return int(d / (time.Second / 30)) }

const scramblePool = "abcdefghijklmnopqrstuvwxyz#+=-:"

// Scramble "mutates" text: characters settle left to right as t goes 0→1.
func Scramble(target string, t float64, frame int) string {
	rs := []rune(target)
	settled := int(Clamp01(t) * float64(len(rs)))
	for i := settled; i < len(rs); i++ {
		if rs[i] == ' ' {
			continue
		}
		rs[i] = rune(scramblePool[int(Hash(i, frame, 3)*float64(len(scramblePool)))])
	}
	return string(rs)
}

// Shimmer colors text with a highlight band centred at pos (0..1 across the text).
func Shimmer(s string, pos float64, base, hi string, width float64) string {
	rs := []rune(s)
	n := float64(max(1, len(rs)-1))
	var b strings.Builder
	for i, r := range rs {
		k := Clamp01(1 - math.Abs(float64(i)/n-pos)/width)
		b.WriteString(C(Lerp(base, hi, k*k)).Render(string(r)))
	}
	return b.String()
}

// Fade renders s in a color between from and to.
func Fade(s string, t float64, from, to string) string {
	return C(Lerp(from, to, t)).Render(s)
}

// Shake returns a decaying horizontal offset (in cells) for an error shake.
func Shake(since time.Duration) int {
	t := since.Seconds()
	if t < 0 || t > 0.45 {
		return 0
	}
	return int(math.Round(math.Sin(t*45) * 3 * (1 - t/0.45)))
}

// Pulse returns the mark glyph breathing between blue and sky.
func Pulse(since time.Duration) string {
	k := (math.Sin(since.Seconds()*5) + 1) / 2
	return C(Lerp(P().Blue, P().Sky, k)).Bold(true).Render("#")
}

var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// SpinnerFrame is the plain braille spinner frame, for embedding in styled text.
func SpinnerFrame(since time.Duration) string {
	return spinFrames[int(since/(80*time.Millisecond))%len(spinFrames)]
}

// Spinner is SpinnerFrame in brand blue.
func Spinner(since time.Duration) string { return Blue(SpinnerFrame(since)) }
