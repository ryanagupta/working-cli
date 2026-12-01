package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mycli/internal/brand"
)

// skillsModel lists behaviour that has survived selection, with an off
// switch, version history and a way to forget each skill.
type skillsModel struct {
	e          *env
	cursor     int
	confirming bool
	enteredAt  time.Time
	toast      string
	toastAt    time.Time
}

func newSkills(e *env) *skillsModel { return &skillsModel{e: e} }

func (m *skillsModel) Enter() tea.Cmd { m.enteredAt = time.Now(); return nil }

func (m *skillsModel) Animating() bool {
	return toastActive(m.toastAt, 2500*time.Millisecond) ||
		(m.e.motion() && time.Since(m.enteredAt) < 1500*time.Millisecond)
}

func (m *skillsModel) Update(msg tea.Msg) tea.Cmd {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}
	c := m.e.cfg
	n := len(c.Skills)
	k := km.String()
	if m.confirming && k != "x" && k != "delete" {
		m.confirming = false
		if k == "esc" {
			return nil
		}
	}
	switch k {
	case "esc", "q":
		return m.e.navTo(scrChat)
	case "up", "k":
		if n > 0 {
			m.cursor = (m.cursor - 1 + n) % n
		}
	case "down", "j":
		if n > 0 {
			m.cursor = (m.cursor + 1) % n
		}
	case " ", "enter":
		if n > 0 {
			s := &c.Skills[m.cursor]
			s.Enabled = !s.Enabled
			m.e.save()
			if s.Enabled {
				m.toast = "✓ " + s.Name + " is on"
			} else {
				m.toast = "✓ " + s.Name + " is off"
			}
			m.toastAt = time.Now()
		}
	case "x", "delete":
		if n == 0 {
			return nil
		}
		if !m.confirming {
			m.confirming = true
			return nil
		}
		m.confirming = false
		name := c.Skills[m.cursor].Name
		c.Skills = append(c.Skills[:m.cursor], c.Skills[m.cursor+1:]...)
		m.cursor = max(0, min(m.cursor, len(c.Skills)-1))
		m.e.save()
		m.toast, m.toastAt = "✓ Forgot “"+name+"”", time.Now()
	}
	return nil
}

func statusColor(status string, enabled bool) (string, string) {
	p := brand.P()
	if !enabled {
		return p.Faint, "Off"
	}
	switch status {
	case "retained":
		return p.Blue, "Retained"
	case "trial":
		return p.Sky, "Trial"
	default:
		return p.Muted, "Candidate"
	}
}

func (m *skillsModel) View() string {
	p := brand.P()
	c := m.e.cfg
	w, h := m.e.w, m.e.h
	cw := min(w-4, 100)

	header := spread(brand.Wordmark()+brand.Faint("  /  ")+brand.Bold("Skills"),
		brand.Faint("GENERATION ")+brand.Bold(gen(c.Generation)), cw)
	intro := wrap("What has survived. Each skill is a variation that held up against your choices. Turn one off and Working stops using it.", cw, p.Muted)

	var lines []string
	if len(c.Skills) == 0 {
		lines = append(lines, "", "", center(brand.LogoSmall(16), cw), "",
			center(brand.Bold("Nothing has survived yet."), cw),
			center(brand.Muted("Keep, reject or /vary replies, and the patterns that hold up will appear here."), cw))
	} else {
		showArea := cw >= 86
		nameW := cw - 2 - 2 - 6 - 18 - 11
		if showArea {
			nameW -= 22
		}
		head := "    " + pad("SKILL", nameW)
		if showArea {
			head += pad("AREA", 22)
		}
		head += pad("VER", 6) + pad("CONFIDENCE", 18) + "STATUS"
		lines = append(lines, brand.Faint(head))

		since := time.Since(m.enteredAt).Seconds()
		for i, s := range c.Skills {
			col, label := statusColor(s.Status, s.Enabled)
			fill := 1.0
			if m.e.motion() {
				fill = brand.EaseOut((since - float64(i)*0.08) / 0.7)
			}
			bar := "  "
			name := brand.Text(pad(truncate(s.Name, nameW-1), nameW))
			if i == m.cursor {
				bar = brand.Blue("▌ ")
				name = brand.Bold(pad(truncate(s.Name, nameW-1), nameW))
			}
			if !s.Enabled {
				name = brand.Faint(pad(truncate(s.Name, nameW-1), nameW))
			}
			row := bar + brand.C(col).Render("● ") + name
			if showArea {
				row += brand.Muted(pad(truncate(s.Area, 21), 22))
			}
			row += brand.Muted(pad(fmt.Sprintf("v%d", s.Version), 6)) +
				meter(s.Confidence, 12, fill) + brand.Faint(fmt.Sprintf(" %3.0f%%  ", s.Confidence*100*fill)) +
				brand.C(col).Render(label)
			lines = append(lines, row)
		}

		s := c.Skills[m.cursor]
		hist := make([]string, len(s.History))
		for i, hv := range s.History {
			v := fmt.Sprintf("v%d %s", i+1, hv)
			if i == len(s.History)-1 {
				hist[i] = brand.Blue(v)
			} else {
				hist[i] = brand.Faint(v)
			}
		}
		detail := []string{
			brand.Text(s.Desc),
			"",
			brand.Faint("Scope    ") + brand.Muted(s.Area),
			brand.Faint("Updated  ") + brand.Muted(ago(s.UpdatedAt)),
			brand.Faint("History  ") + strings.Join(hist, brand.Faint(" → ")),
		}
		if m.confirming {
			detail = append(detail, "", brand.Rust("Press x again to forget this skill")+brand.Faint(" · esc to cancel"))
		}
		lines = append(lines, "", titledBox(s.Name, "", detail, cw, p.Hair, p.Text))
	}

	footer := spread(keyHint("↑↓", "move", "space", "on/off", "x", "forget", "esc", "back"),
		toastView(m.toast, m.toastAt, 2500*time.Millisecond), cw)
	page := strings.Join(append([]string{header, rule(cw), "", intro, ""}, lines...), "\n")
	gap := max(0, h-lipgloss.Height(page)-3)
	return lipgloss.NewStyle().PaddingLeft(max(0, (w-cw)/2)).PaddingTop(1).
		Render(page + strings.Repeat("\n", gap) + "\n" + rule(cw) + "\n" + footer)
}

func pad(s string, n int) string {
	if w := lipgloss.Width(s); w < n {
		return s + strings.Repeat(" ", n-w)
	}
	return s
}

func ago(t time.Time) string {
	if t.IsZero() {
		return "just now"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d minutes ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d hours ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%d days ago", int(d.Hours()/24))
	}
}
