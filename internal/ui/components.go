package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"mycli/internal/brand"
)

// titledBox is a rounded box with a title (and optional right hint) set into its top border.
func titledBox(title, hint string, lines []string, width int, borderColor, titleColor string) string {
	bs := brand.C(borderColor)
	inner := width - 2
	t := ""
	if title != "" {
		t = " " + title + " "
	}
	h := ""
	if hint != "" {
		h = " " + hint + " "
	}
	fill := max(0, width-4-lipgloss.Width(t)-lipgloss.Width(h))
	var b strings.Builder
	b.WriteString(bs.Render("╭─") + brand.C(titleColor).Render(t) + bs.Render(strings.Repeat("─", fill)) +
		brand.Faint(h) + bs.Render("─╮") + "\n")
	cw := inner - 2
	for _, l := range lines {
		l = ansi.Truncate(l, cw, "…")
		b.WriteString(bs.Render("│") + " " + l + strings.Repeat(" ", max(0, cw-lipgloss.Width(l))) + " " + bs.Render("│") + "\n")
	}
	b.WriteString(bs.Render("╰" + strings.Repeat("─", inner) + "╯"))
	return b.String()
}

// field is a one-line input box with its label in the border.
func field(label, hint, content string, width int, focused, invalid bool) string {
	p := brand.P()
	bc, tc := p.Hair, p.Muted
	if focused {
		bc, tc = p.Blue, p.Blue
	}
	if invalid {
		bc, tc = p.Rust, p.Rust
	}
	return titledBox(label, hint, []string{content}, width, bc, tc)
}

func primaryButton(label string, width int, focused bool) string {
	p := brand.P()
	st := lipgloss.NewStyle().Width(width).Align(lipgloss.Center).Bold(true).
		Background(lipgloss.Color(p.Blue)).Foreground(lipgloss.Color(p.OnBlue))
	if focused {
		st = st.Background(lipgloss.Color(p.BlueHi)).Foreground(lipgloss.Color(p.OnBlueHi))
		label = label + "  →"
	}
	return st.Render(label)
}

func secondaryButton(label string, width int, focused bool) string {
	p := brand.P()
	st := lipgloss.NewStyle().Width(width).Align(lipgloss.Center).
		Background(lipgloss.Color(p.Card)).Foreground(lipgloss.Color(p.Text))
	if focused {
		st = st.Background(lipgloss.Color(p.Pale)).Foreground(lipgloss.Color(p.Blue)).Bold(true)
	}
	return st.Render(label)
}

// statusButton is a non-interactive button showing progress. label must be plain text.
func statusButton(label string, width int, bg, fg string) string {
	return lipgloss.NewStyle().Width(width).Align(lipgloss.Center).Bold(true).
		Background(lipgloss.Color(bg)).Foreground(lipgloss.Color(fg)).Render(label)
}

func link(label string, focused bool) string {
	p := brand.P()
	if focused {
		return brand.C(p.Blue).Bold(true).Underline(true).Render(label)
	}
	return brand.C(p.Muted).Underline(true).Render(label)
}

func divider(label string, width int) string {
	side := max(1, (width-lipgloss.Width(label)-2)/2)
	rule := brand.C(brand.P().Hair).Render(strings.Repeat("─", side))
	return rule + " " + brand.Faint(label) + " " + rule
}

func rule(width int) string {
	return brand.C(brand.P().Hair).Render(strings.Repeat("─", max(0, width)))
}

// keyHint renders "key desc · key desc".
func keyHint(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, brand.Muted(pairs[i])+" "+brand.Faint(pairs[i+1]))
	}
	return strings.Join(parts, brand.Faint(" · "))
}

// spread puts left and right on one line of the given width.
func spread(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

func center(s string, width int) string {
	return lipgloss.PlaceHorizontal(width, lipgloss.Center, s)
}

func wrap(s string, width int, color string) string {
	return brand.C(color).Width(width).Render(s)
}

// toggleView draws a switch whose knob slides when changed.
func toggleView(on bool, changedAt time.Time, motion bool) string {
	p := brand.P()
	t := 1.0
	if motion && !changedAt.IsZero() {
		t = brand.Clamp01(float64(time.Since(changedAt)) / float64(180*time.Millisecond))
	}
	pos := brand.EaseOut(t)
	if !on {
		pos = 1 - pos
	}
	knob := int(math.Round(pos * 3))
	var b strings.Builder
	for i := 0; i < 4; i++ {
		switch {
		case i == knob && on:
			b.WriteString(brand.C(p.Blue).Bold(true).Render("●"))
		case i == knob:
			b.WriteString(brand.C(p.Muted).Render("●"))
		case i < knob:
			b.WriteString(brand.C(p.Blue).Render("━"))
		default:
			b.WriteString(brand.C(p.Hair).Render("━"))
		}
	}
	label := brand.Muted(" Off")
	if on {
		label = brand.Text(" On ")
	}
	return b.String() + label
}

// segmented draws options with the selected one highlighted.
func segmented(opts []string, sel int, focused bool) string {
	p := brand.P()
	var b strings.Builder
	for i, o := range opts {
		st := lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Color(p.Muted))
		if i == sel {
			st = st.Bold(true).Background(lipgloss.Color(p.Card)).Foreground(lipgloss.Color(p.Text))
			if focused {
				st = st.Background(lipgloss.Color(p.Pale)).Foreground(lipgloss.Color(p.Blue))
			}
		}
		b.WriteString(st.Render(o))
	}
	return b.String()
}

// meter draws a confidence bar; fill (0..1) animates it growing in.
func meter(v float64, cells int, fill float64) string {
	p := brand.P()
	n := v * brand.Clamp01(fill) * float64(cells)
	var b strings.Builder
	for i := 0; i < cells; i++ {
		if float64(i) < n {
			b.WriteString(brand.C(brand.Lerp(p.Blue, p.Sky, float64(i)/float64(cells))).Render("━"))
		} else {
			b.WriteString(brand.C(p.Hair).Render("━"))
		}
	}
	return b.String()
}

// toastView fades a short message out over its last second.
func toastView(msg string, at time.Time, life time.Duration) string {
	if msg == "" || at.IsZero() {
		return ""
	}
	left := life - time.Since(at)
	if left <= 0 {
		return ""
	}
	p := brand.P()
	k := brand.Clamp01(float64(left) / float64(time.Second))
	return brand.Fade(msg, k, p.Bg, p.Sage)
}

func toastActive(at time.Time, life time.Duration) bool {
	return !at.IsZero() && time.Since(at) < life
}

func gen(n int) string { return fmt.Sprintf("%03d", n) }
