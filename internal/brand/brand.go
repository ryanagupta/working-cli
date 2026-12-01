// Package brand holds Working's palette, logo and motion helpers.
//
// Colors come from useworking.app: cream page (#F8F6F0), ink (#161616),
// brand blue (#3B6EF5), sky (#A9C5FF) and warm greys. Styles are built
// at render time from P() so a theme switch applies immediately.
package brand

import "github.com/charmbracelet/lipgloss"

type Palette struct {
	Text, Muted, Faint, Hair string
	Blue, Sky, Pale, Card    string
	BlueHi, OnBlue, OnBlueHi string
	Shine, Sage, Rust, Bg    string
}

var Dark = Palette{
	Text: "#F3F0EA", Muted: "#8C8880", Faint: "#5A5750", Hair: "#35322D",
	Blue: "#5A85F8", Sky: "#A9C5FF", Pale: "#1E2645", Card: "#1F1D19",
	BlueHi: "#8EADFF", OnBlue: "#F8F6F0", OnBlueHi: "#13110F",
	Shine: "#FFFFFF", Sage: "#9DB08A", Rust: "#E0806C", Bg: "#13110F",
}

var Light = Palette{
	Text: "#161616", Muted: "#6B6B70", Faint: "#A9A59C", Hair: "#DCD7CC",
	Blue: "#3B6EF5", Sky: "#1F3FB0", Pale: "#DBE6FF", Card: "#EFECE4",
	BlueHi: "#1F3FB0", OnBlue: "#F8F6F0", OnBlueHi: "#F8F6F0",
	Shine: "#A9C5FF", Sage: "#5E7048", Rust: "#B3402F", Bg: "#F8F6F0",
}

var isDark = true

// Apply picks the palette: theme is "auto", "dark" or "light".
func Apply(theme string, detectedDark bool) {
	switch theme {
	case "dark":
		isDark = true
	case "light":
		isDark = false
	default:
		isDark = detectedDark
	}
	lipgloss.SetHasDarkBackground(isDark)
}

func IsDark() bool { return isDark }

func P() Palette {
	if isDark {
		return Dark
	}
	return Light
}

// C returns a style with the given foreground color.
func C(hex string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex))
}

func Text(s string) string   { return C(P().Text).Render(s) }
func Muted(s string) string  { return C(P().Muted).Render(s) }
func Faint(s string) string  { return C(P().Faint).Render(s) }
func Blue(s string) string   { return C(P().Blue).Render(s) }
func Rust(s string) string   { return C(P().Rust).Render(s) }
func Sage(s string) string   { return C(P().Sage).Render(s) }
func Bold(s string) string   { return C(P().Text).Bold(true).Render(s) }
func Italic(s string) string { return C(P().Muted).Italic(true).Render(s) }

// Mark is the one-cell logo glyph.
func Mark() string { return C(P().Blue).Bold(true).Render("#") }

// Wordmark is the compact logo used in headers: "# working".
func Wordmark() string { return Mark() + " " + Bold("working") }
