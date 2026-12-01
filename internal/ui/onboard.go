package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mycli/internal/brand"
)

// The work areas from useworking.app's "What it does" section.
var workAreas = []struct{ name, desc string }{
	{"Writing in your voice", "Drafts and essays"},
	{"Research and reading", "Papers and notes"},
	{"Email and messages", "Email and chat"},
	{"Planning your week", "Calendars and priorities"},
	{"Code and data", "Scripts, queries and analysis"},
}

var rates = []struct{ name, desc string }{
	{"Conservative", "Small, careful variations. Changes rarely."},
	{"Balanced", "A steady mix of trying and keeping."},
	{"Exploratory", "Bolder variations. Learns faster, surprises more."},
}

type onboardModel struct {
	e         *env
	step      int
	cursor    int
	picked    map[int]bool
	rate      int
	enteredAt time.Time
	errAt     time.Time
	err       string
	toggledAt map[int]time.Time
}

func newOnboard(e *env) *onboardModel {
	m := &onboardModel{e: e, picked: map[int]bool{}, toggledAt: map[int]time.Time{}, rate: 1}
	for i, a := range workAreas {
		for _, w := range e.cfg.WorkAreas {
			if w == a.name {
				m.picked[i] = true
			}
		}
	}
	for i, r := range rates {
		if r.name == e.cfg.EvolutionRate {
			m.rate = i
		}
	}
	return m
}

func (m *onboardModel) Enter() tea.Cmd { m.enteredAt = time.Now(); return nil }

func (m *onboardModel) Animating() bool {
	if !m.e.motion() {
		return false
	}
	return time.Since(m.enteredAt) < 600*time.Millisecond || time.Since(m.errAt) < 500*time.Millisecond
}

func (m *onboardModel) go_(step int) {
	m.step, m.err = step, ""
	m.enteredAt = time.Now()
	m.cursor = 0
	if step == 1 {
		m.cursor = m.rate
	}
}

func (m *onboardModel) Update(msg tea.Msg) tea.Cmd {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}
	n := len(workAreas)
	if m.step == 1 {
		n = len(rates)
	}
	switch km.String() {
	case "up", "k":
		if m.step < 2 {
			m.cursor = (m.cursor - 1 + n) % n
		}
	case "down", "j":
		if m.step < 2 {
			m.cursor = (m.cursor + 1) % n
		}
	case " ", "x":
		if m.step == 0 {
			m.picked[m.cursor] = !m.picked[m.cursor]
			m.toggledAt[m.cursor] = time.Now()
			m.err = ""
		}
		if m.step == 1 {
			m.rate = m.cursor
		}
	case "esc", "shift+tab", "left":
		if m.step > 0 {
			m.go_(m.step - 1)
		}
	case "enter", "right", "tab":
		switch m.step {
		case 0:
			if len(m.selected()) == 0 {
				m.err, m.errAt = "Pick at least one. You can change this later in /settings.", time.Now()
				return nil
			}
			m.go_(1)
		case 1:
			m.rate = m.cursor
			m.go_(2)
		case 2:
			if km.String() == "enter" {
				return m.finish()
			}
		}
	}
	return nil
}

func (m *onboardModel) selected() []string {
	var out []string
	for i, a := range workAreas {
		if m.picked[i] {
			out = append(out, a.name)
		}
	}
	return out
}

func (m *onboardModel) finish() tea.Cmd {
	c := m.e.cfg
	c.WorkAreas = m.selected()
	c.EvolutionRate = rates[m.rate].name
	c.Onboarded = true
	m.e.save()
	return m.e.navTo(scrChat)
}

func (m *onboardModel) View() string {
	p := brand.P()
	w, h := m.e.w, m.e.h
	cw := min(64, w-24) // leaves room for the slide and shake padding
	since := time.Since(m.enteredAt)

	header := spread(brand.Wordmark(), brand.Faint("Step ")+brand.Text(string(rune('1'+m.step)))+brand.Faint(" of 3"), cw)

	// Progress bar: the current segment fills in.
	seg := (cw - 2) / 3
	var bar strings.Builder
	for i := 0; i < 3; i++ {
		fill := 0
		switch {
		case i < m.step:
			fill = seg
		case i == m.step:
			fill = seg
			if m.e.motion() {
				fill = int(brand.EaseOut(since.Seconds()/0.6) * float64(seg))
			}
		}
		bar.WriteString(brand.C(p.Blue).Render(strings.Repeat("━", fill)) +
			brand.C(p.Hair).Render(strings.Repeat("━", seg-fill)))
		if i < 2 {
			bar.WriteString(" ")
		}
	}

	var body []string
	switch m.step {
	case 0:
		body = append(body,
			brand.Bold("What do you work on?"),
			wrap("Working tries variations of how it handles these and keeps the ones you prefer. Pick all that apply.", cw, p.Muted),
			"")
		for i, a := range workAreas {
			box := brand.Faint("□")
			if m.picked[i] {
				c := p.Blue
				if t, ok := m.toggledAt[i]; ok && m.e.motion() && time.Since(t) < 220*time.Millisecond {
					c = p.Shine
				}
				box = brand.C(c).Bold(true).Render("■")
			}
			body = append(body, m.option(i, box, a.name, a.desc))
		}
	case 1:
		body = append(body,
			brand.Bold("How boldly should it explore?"),
			wrap("This sets how different each variation is from what already works. You can change it any time.", cw, p.Muted),
			"")
		for i, r := range rates {
			dot := brand.Faint("○")
			if i == m.rate {
				dot = brand.Blue("◉")
			}
			body = append(body, m.option(i, dot, r.name, r.desc))
		}
	case 2:
		lines := []string{
			brand.Bold("You're set."),
			brand.Muted("Working starts at generation ") + brand.Text(gen(m.e.cfg.Generation)) + brand.Muted(". Every choice is a selection."),
			"",
			brand.Blue("◆ ") + brand.Text("Keep what works.") + brand.Muted(" After each reply, choose Keep, Vary or Reject."),
			brand.Blue("◆ ") + brand.Text("/vary") + brand.Muted(" shows two variations side by side. You pick the one that survives."),
			brand.Blue("◆ ") + brand.Text("/skills") + brand.Muted(" lists what has survived, each with an off switch."),
		}
		text := lipgloss.NewStyle().Width(cw - 20).Render(strings.Join(lines, "\n"))
		body = append(body, lipgloss.JoinHorizontal(lipgloss.Top, m.readyLogo(), "   ", text), "",
			primaryButton("Start working", 22, true))
	}

	if m.err != "" {
		body = append(body, "", brand.Rust("✕ "+m.err))
	}

	off, slide := 0, 0
	if m.e.motion() {
		off = brand.Shake(time.Since(m.errAt))
		slide = int((1 - brand.EaseOut(since.Seconds()/0.35)) * 8)
	}
	content := lipgloss.NewStyle().PaddingLeft(10 + off + slide).PaddingRight(10 - off - slide).
		Render(strings.Join(body, "\n"))
	top := lipgloss.JoinVertical(lipgloss.Left, header, bar.String(), "")
	page := lipgloss.JoinVertical(lipgloss.Left, lipgloss.NewStyle().PaddingLeft(10).PaddingRight(10).Render(top), content)

	hint := keyHint("↑↓", "move", "space", "select", "enter", "continue", "esc", "back")
	if m.step == 1 {
		hint = keyHint("↑↓", "move", "enter", "choose", "esc", "back")
	}
	if m.step == 2 {
		hint = keyHint("enter", "start", "esc", "back")
	}
	return lipgloss.Place(w, h-1, lipgloss.Center, lipgloss.Center, page) + "\n" + center(hint, w)
}

func (m *onboardModel) option(i int, mark, name, desc string) string {
	if i == m.cursor {
		return brand.Blue("› ") + mark + " " + brand.Bold(name) + "  " + brand.Muted(desc)
	}
	return "  " + mark + " " + brand.Text(name) + "  " + brand.Faint(desc)
}

func (m *onboardModel) readyLogo() string { return brand.LogoSmall(16) }
