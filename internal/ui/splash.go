package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mycli/internal/brand"
)

// splashModel: the mark "evolves" into place (stray variation pixels die
// out while the real ones are selected), a highlight sweeps across, the
// wordmark mutates into its final spelling and the generation counter
// climbs, echoing the hero on useworking.app.
type splashModel struct {
	e     *env
	next  screenID
	start time.Time
	done  bool
}

const splashLength = 2800 * time.Millisecond

func newSplash(e *env, next screenID) *splashModel { return &splashModel{e: e, next: next} }

func (m *splashModel) Enter() tea.Cmd { m.start = time.Now(); return nil }

func (m *splashModel) Animating() bool { return !m.done }

func (m *splashModel) Update(msg tea.Msg) tea.Cmd {
	switch msg.(type) {
	case frameMsg:
		if !m.done && time.Since(m.start) > splashLength {
			m.done = true
			return m.e.navTo(m.next)
		}
	case tea.KeyMsg:
		if !m.done {
			m.done = true
			return m.e.navTo(m.next)
		}
	}
	return nil
}

func (m *splashModel) View() string {
	p := brand.P()
	el := time.Since(m.start)
	t := el.Seconds()
	f := brand.Frame(el)
	w, h := m.e.w, m.e.h

	size := 32
	for size > 12 && (size/2+7 > h || size+4 > w) {
		size -= 4
	}

	fx := brand.LogoFX{Reveal: 1, Shine: -1, Frame: f / 3}
	if t < 1.2 {
		fx.Reveal = brand.EaseOut(t / 1.2)
		fx.Noise = 1 - brand.EaseOut(t/1.2)
	}
	if t > 1.2 && t < 2.1 {
		fx.Shine = (t-1.2)/0.9*1.4 - 0.2
	}
	logo := brand.LogoAnimated(size, fx)

	word := "W o r k i n g"
	if t < 0.9 {
		word = strings.Repeat(" ", len(word))
	} else {
		word = brand.Scramble(word, (t-0.9)/0.6, f)
	}
	wordView := brand.C(p.Text).Bold(true).Render(word)
	tag := brand.Fade("An agent that evolves with you.", (t-1.4)/0.6, p.Bg, p.Muted)

	content := lipgloss.JoinVertical(lipgloss.Center, logo, "", "", wordView, "", tag)
	body := lipgloss.Place(w, h-1, lipgloss.Center, lipgloss.Center, content)

	n := int(brand.EaseOut(t/2.2) * float64(m.e.cfg.Generation))
	counter := brand.Faint("GENERATION ") + brand.Bold(gen(n))
	hint := ""
	if t > 1.6 {
		hint = brand.Fade("press any key", (t-1.6)/0.5, p.Bg, p.Faint)
	}
	return body + "\n" + spread("  "+hint, counter+"  ", w)
}
