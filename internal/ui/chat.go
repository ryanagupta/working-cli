package ui

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"mycli/internal/backend"
	"mycli/internal/brand"
	"mycli/internal/config"
)

type chunkMsg struct {
	v    int // -1 = main reply, 0/1 = variation
	ch   <-chan backend.Event
	text string
}

type doneMsg struct {
	v   int
	ch  <-chan backend.Event
	err error
}

type variation struct {
	ch   <-chan backend.Event
	buf  string
	live string
	done bool
	err  error
}

// The two alternatives /vary breeds, and the skill each one strengthens.
var variantNames = [2]string{"Answer first", "Context first"}
var variantSkills = [2]string{"Lead with the answer", "Give context first"}

var feedbackOpts = []string{"Keep", "Vary", "Reject"}

type chatModel struct {
	e        *env
	input    textinput.Model
	md       map[int]*glamour.TermRenderer
	welcomed bool

	streaming, interrupted bool
	started                time.Time
	cancel                 context.CancelFunc
	stream                 <-chan backend.Event
	buf, live              string
	streamErr              error

	comparing  bool
	vars       [2]variation
	choice     int
	choosingAt time.Time

	lastPrompt string
	feedback   bool
	fbSel      int

	suggestions []command
	selected    int
	history     []string
	histIdx     int
	ctrlCArmed  bool
	toast       string
	toastAt     time.Time
}

func newChat(e *env) *chatModel {
	p := brand.P()
	ti := textinput.New()
	ti.Prompt = "› "
	ti.Placeholder = "Ask Working anything, or type / for commands"
	ti.PromptStyle = brand.C(p.Blue).Bold(true)
	ti.TextStyle = brand.C(p.Text)
	ti.PlaceholderStyle = brand.C(p.Faint)
	ti.Cursor.Style = brand.C(p.Blue)
	m := &chatModel{e: e, input: ti}
	if e.cfg.KeepHistory {
		m.history = append([]string(nil), e.cfg.History...)
	}
	m.histIdx = len(m.history)
	return m
}

func (m *chatModel) Enter() tea.Cmd {
	p := brand.P() // the theme may have changed in settings
	m.input.PromptStyle = brand.C(p.Blue).Bold(true)
	m.input.TextStyle = brand.C(p.Text)
	m.input.PlaceholderStyle = brand.C(p.Faint)
	m.input.Cursor.Style = brand.C(p.Blue)
	m.md = nil
	if m.e.cfg.KeepHistory {
		m.history = append([]string(nil), m.e.cfg.History...)
		m.histIdx = len(m.history)
	}
	m.input.Focus()
	cmds := []tea.Cmd{textinput.Blink}
	if !m.welcomed {
		m.welcomed = true
		cmds = append(cmds, tea.Println(m.banner()))
	}
	return tea.Batch(cmds...)
}

func (m *chatModel) Animating() bool {
	return m.streaming || m.comparing || toastActive(m.toastAt, 3*time.Second)
}

// ---------------------------------------------------------------- rendering

func (m *chatModel) renderer(width int) *glamour.TermRenderer {
	if m.md == nil {
		m.md = map[int]*glamour.TermRenderer{}
	}
	if r, ok := m.md[width]; ok {
		return r
	}
	p := brand.P()
	st := styles.LightStyleConfig
	if brand.IsDark() {
		st = styles.DarkStyleConfig
	}
	zero := uint(0)
	text, blue, sky, muted := p.Text, p.Blue, p.Sky, p.Muted
	st.Document.Margin = &zero
	st.Document.Color = &text
	st.Heading.Color = &blue
	st.H1.Color = &blue
	st.H1.BackgroundColor = nil
	st.Link.Color = &blue
	st.LinkText.Color = &sky
	st.Code.Color = &sky
	st.BlockQuote.Color = &muted
	r, err := glamour.NewTermRenderer(glamour.WithStyles(st), glamour.WithWordWrap(max(20, width)))
	if err != nil {
		return nil
	}
	m.md[width] = r
	return r
}

func (m *chatModel) markdown(text string, width int) string {
	if r := m.renderer(width); r != nil {
		if out, err := r.Render(text); err == nil {
			return strings.Trim(out, "\n")
		}
	}
	return text
}

// renderAssistant puts the blue ● in the gutter beside the reply.
func (m *chatModel) renderAssistant(text string) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, brand.Blue("● "), m.markdown(text, m.e.w-4))
}

func (m *chatModel) banner() string {
	p := brand.P()
	c := m.e.cfg
	name := "there"
	if c.Session != nil {
		name = c.Session.Name
	}
	cwd, _ := os.Getwd()
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(cwd, home) {
		cwd = "~" + filepath.ToSlash(strings.TrimPrefix(cwd, home))
	}
	right := strings.Join([]string{
		brand.Bold("Working") + brand.Faint("  "+Version),
		brand.Italic("An agent that evolves with you."),
		"",
		brand.Muted("Signed in as ") + brand.Text(name),
		brand.Muted("Generation ") + brand.Text(gen(c.Generation)) +
			brand.Muted(fmt.Sprintf(" · %d skills retained · %s", c.Retained(), c.EvolutionRate)),
		brand.Faint(cwd),
	}, "\n")
	body := lipgloss.JoinHorizontal(lipgloss.Center, brand.LogoSmall(16), "    ", right)
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(p.Hair)).
		Padding(1, 3, 1, 2).Render(body)
	tips := brand.Faint("  /vary compare variations · /skills what survived · /settings · /help")
	return box + "\n" + tips + "\n"
}

// ---------------------------------------------------------------- update

func (m *chatModel) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case frameMsg:
		if !m.choosingAt.IsZero() && time.Since(m.choosingAt) > m.dieTime() {
			return m.commitChoice()
		}
		return nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case chunkMsg:
		if msg.v < 0 {
			if msg.ch != m.stream {
				return nil
			}
			m.buf += msg.text
			m.live = m.renderAssistant(m.buf)
		} else {
			v := &m.vars[msg.v]
			if !m.comparing || msg.ch != v.ch {
				return nil
			}
			v.buf += msg.text
			v.live = m.markdown(v.buf, m.cardWidth()-4)
		}
		return waitFor(msg.v, msg.ch)

	case doneMsg:
		if msg.v < 0 {
			if msg.ch != m.stream || !m.streaming {
				return nil
			}
			m.streamErr = msg.err
			return m.finishStream()
		}
		v := &m.vars[msg.v]
		if msg.ch == v.ch {
			v.done, v.err = true, msg.err
		}
		return nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return cmd
}

func (m *chatModel) dieTime() time.Duration {
	if m.e.motion() {
		return 600 * time.Millisecond
	}
	return 0
}

func waitFor(v int, ch <-chan backend.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return doneMsg{v: v, ch: ch}
		}
		if ev.Err != nil {
			return doneMsg{v: v, ch: ch, err: ev.Err}
		}
		return chunkMsg{v: v, ch: ch, text: ev.Text}
	}
}

func (m *chatModel) handleKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	if k == "ctrl+c" {
		switch {
		case m.streaming || m.comparing:
			m.interrupt()
		case m.input.Value() != "":
			m.input.Reset()
			m.refreshSuggestions()
		case m.ctrlCArmed:
			return tea.Quit
		default:
			m.ctrlCArmed = true
		}
		return nil
	}
	m.ctrlCArmed = false

	if m.comparing {
		return m.compareKey(k)
	}

	empty := m.input.Value() == ""
	switch k {
	case "esc":
		switch {
		case m.streaming:
			m.interrupt()
		case m.feedback:
			m.feedback = false
		default:
			m.input.Reset()
			m.refreshSuggestions()
		}
		return nil
	case "left", "right":
		if m.feedback && empty && !m.streaming {
			d := 1
			if k == "left" {
				d = -1
			}
			m.fbSel = (m.fbSel + d + len(feedbackOpts)) % len(feedbackOpts)
			return nil
		}
	case "up":
		if len(m.suggestions) > 0 {
			m.selected = (m.selected - 1 + len(m.suggestions)) % len(m.suggestions)
		} else if m.histIdx > 0 {
			m.histIdx--
			m.input.SetValue(m.history[m.histIdx])
			m.input.CursorEnd()
		}
		return nil
	case "down":
		if len(m.suggestions) > 0 {
			m.selected = (m.selected + 1) % len(m.suggestions)
		} else if m.histIdx < len(m.history)-1 {
			m.histIdx++
			m.input.SetValue(m.history[m.histIdx])
			m.input.CursorEnd()
		} else if m.histIdx < len(m.history) {
			m.histIdx = len(m.history)
			m.input.Reset()
		}
		return nil
	case "tab":
		if len(m.suggestions) > 0 {
			m.input.SetValue(m.suggestions[m.selected].name + " ")
			m.input.CursorEnd()
			m.refreshSuggestions()
		}
		return nil
	case "enter":
		if m.streaming {
			return nil
		}
		if m.feedback && empty {
			return m.applyFeedback(m.fbSel)
		}
		value := strings.TrimSpace(m.input.Value())
		if len(m.suggestions) > 0 {
			value = m.suggestions[m.selected].name
		}
		return m.submit(value)
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.refreshSuggestions()
	return cmd
}

func (m *chatModel) refreshSuggestions() {
	v := m.input.Value()
	if strings.HasPrefix(v, "/") && !strings.Contains(v, " ") {
		m.suggestions = filterCommands(v)
	} else {
		m.suggestions = nil
	}
	if m.selected >= len(m.suggestions) {
		m.selected = 0
	}
}

func userLine(s string) string {
	return brand.Muted("› ") + brand.Text(s) + "\n"
}

func (m *chatModel) submit(value string) tea.Cmd {
	if value == "" {
		return nil
	}
	m.input.Reset()
	m.suggestions = nil
	m.feedback = false
	m.history = append(m.history, value)
	m.histIdx = len(m.history)
	if c := m.e.cfg; c.KeepHistory {
		c.History = append(c.History, value)
		if len(c.History) > 200 {
			c.History = c.History[len(c.History)-200:]
		}
		m.e.save()
	}

	echo := tea.Println(userLine(value))
	if strings.HasPrefix(value, "/") {
		return m.runCommand(value, echo)
	}
	return tea.Sequence(echo, m.startStream(value))
}

func (m *chatModel) request(prompt string, variant int) backend.Request {
	return backend.Request{Prompt: prompt, Variant: variant, Model: m.e.cfg.Model, Rate: m.e.cfg.EvolutionRate}
}

func (m *chatModel) startStream(prompt string) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.stream = m.e.agent.Stream(ctx, m.request(prompt, 0))
	m.streaming, m.interrupted, m.streamErr = true, false, nil
	m.started = time.Now()
	m.buf, m.live = "", ""
	m.lastPrompt = prompt
	return waitFor(-1, m.stream)
}

func (m *chatModel) interrupt() {
	m.interrupted = true
	if m.cancel != nil {
		m.cancel()
	}
	if m.comparing {
		m.comparing = false
		m.choosingAt = time.Time{}
		m.flash(brand.Muted("Both variations discarded."))
	}
}

func (m *chatModel) finishStream() tea.Cmd {
	m.streaming = false
	if m.cancel != nil {
		m.cancel()
	}
	var parts []string
	if strings.TrimSpace(m.buf) != "" {
		parts = append(parts, m.renderAssistant(m.buf))
	}
	if m.interrupted {
		parts = append(parts, brand.Rust("  ⎿ Interrupted"))
	}
	if m.streamErr != nil {
		parts = append(parts, brand.Rust("  ⎿ Error: "+m.streamErr.Error()))
	}
	if !m.interrupted && m.streamErr == nil && m.e.cfg.ShowVariations {
		m.feedback, m.fbSel = true, 0
	}
	m.buf, m.live = "", ""
	if len(parts) == 0 {
		return nil
	}
	return tea.Println(strings.Join(parts, "\n") + "\n")
}

// ---------------------------------------------------------------- evolution

func (m *chatModel) flash(s string) { m.toast, m.toastAt = s, time.Now() }

func (m *chatModel) applyFeedback(i int) tea.Cmd {
	m.feedback = false
	switch feedbackOpts[i] {
	case "Keep":
		m.flash(brand.Sage("✓ Kept") + brand.Faint(" · ") + m.evolve(variantSkills[0], +0.05))
	case "Reject":
		m.flash(brand.Rust("✕ Rejected") + brand.Faint(" · ") + m.evolve(variantSkills[0], -0.06))
	case "Vary":
		return m.startCompare(m.lastPrompt)
	}
	return nil
}

// evolve nudges a skill's confidence and advances the generation. Demo
// logic: a real backend would do selection server-side.
func (m *chatModel) evolve(skill string, delta float64) string {
	c := m.e.cfg
	if !c.ShareFeedback {
		return brand.Muted("learning from feedback is off")
	}
	c.Generation++
	idx := -1
	for i, s := range c.Skills {
		if s.Name == skill {
			idx = i
		}
	}
	if idx < 0 {
		if delta < 0 {
			m.e.save()
			return brand.Muted("generation " + gen(c.Generation))
		}
		c.Skills = append(c.Skills, config.Skill{
			ID: config.Slug(skill), Name: skill, Area: backend.Topic(m.lastPrompt),
			Desc:    "Emerged from your choices between variations.",
			Version: 1, Confidence: 0.45, Enabled: true, History: []string{skill},
		})
		idx = len(c.Skills) - 1
	}
	s := &c.Skills[idx]
	old := s.Confidence
	s.Confidence = math.Max(0, math.Min(1, old+delta))
	newStatus := config.StatusFor(s.Confidence, c.AutoRetain)
	if newStatus == "retained" && s.Status != "retained" {
		s.Version++
		s.History = append(s.History, "Retained")
	}
	s.Status = newStatus
	s.UpdatedAt = time.Now()
	m.e.save()
	return brand.Muted(fmt.Sprintf("generation %s · “%s” %.0f%% → %.0f%%", gen(c.Generation), s.Name, old*100, s.Confidence*100))
}

func (m *chatModel) startCompare(prompt string) tea.Cmd {
	if prompt == "" {
		m.flash(brand.Muted("Ask something first, then /vary compares two takes on it."))
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.lastPrompt = prompt
	m.comparing, m.interrupted, m.choice = true, false, 0
	m.choosingAt = time.Time{}
	m.started = time.Now()
	var cmds []tea.Cmd
	for i := range m.vars {
		ch := m.e.agent.Stream(ctx, m.request(prompt, i+1))
		m.vars[i] = variation{ch: ch}
		cmds = append(cmds, waitFor(i, ch))
	}
	return tea.Batch(cmds...)
}

func (m *chatModel) bothDone() bool { return m.vars[0].done && m.vars[1].done }

func (m *chatModel) compareKey(k string) tea.Cmd {
	if k == "esc" {
		m.interrupt()
		return nil
	}
	if !m.bothDone() || !m.choosingAt.IsZero() {
		return nil
	}
	switch k {
	case "left", "right", "tab", "up", "down":
		m.choice ^= 1
	case "1", "a":
		m.choice = 0
	case "2", "b":
		m.choice = 1
	case "enter":
		m.choosingAt = time.Now()
		if !m.e.motion() {
			return m.commitChoice()
		}
	}
	return nil
}

func (m *chatModel) commitChoice() tea.Cmd {
	win, lose := m.choice, 1-m.choice
	v := m.vars[win]
	m.comparing = false
	m.choosingAt = time.Time{}
	if m.cancel != nil {
		m.cancel()
	}
	header := brand.Blue("● ") + brand.Bold(fmt.Sprintf("Variation %c survived", 'A'+win)) +
		brand.Faint(" · "+variantNames[win])
	m.evolve(variantSkills[lose], -0.04)
	m.flash(brand.Sage("✓ Selected") + brand.Faint(" · ") + m.evolve(variantSkills[win], +0.06))
	return tea.Println(header + "\n" + lipgloss.NewStyle().PaddingLeft(2).Render(m.markdown(v.buf, m.e.w-4)) + "\n")
}

// ---------------------------------------------------------------- view

func (m *chatModel) View() string {
	p := brand.P()
	w := m.e.w
	var b strings.Builder

	switch {
	case m.comparing:
		b.WriteString(m.compareView() + "\n")
	case m.streaming:
		if m.live != "" {
			b.WriteString(m.liveTail() + "\n\n")
		}
		b.WriteString(m.spinnerLine() + "\n")
	}

	if m.feedback && m.input.Value() == "" && !m.streaming && !m.comparing {
		b.WriteString(m.feedbackBar() + "\n")
	}

	border := p.Hair
	if m.input.Focused() && !m.comparing {
		border = p.Faint
	}
	in := m.input.View()
	if m.comparing {
		in = brand.Faint("› Choose the variation that should survive…")
	}
	m.input.Width = max(10, w-8)
	b.WriteString(lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(border)).
		Padding(0, 1).Width(max(20, w-2)).Render(in) + "\n")

	switch {
	case len(m.suggestions) > 0:
		for i, c := range m.suggestions {
			name := fmt.Sprintf("  %-10s", c.name)
			if i == m.selected {
				b.WriteString(brand.C(p.Blue).Bold(true).Render(name) + " " + brand.Text(c.desc) + "\n")
			} else {
				b.WriteString(brand.Faint(name+" "+c.desc) + "\n")
			}
		}
	default:
		left := brand.Faint("  ? /help for commands")
		if m.ctrlCArmed {
			left = brand.Muted("  Press Ctrl+C again to exit")
		} else if t := m.toastLine(); t != "" {
			left = "  " + t
		}
		right := ""
		if c := m.e.cfg; c.ShowGeneration {
			right = brand.Faint(fmt.Sprintf("gen %s · %d skills · %s  ", gen(c.Generation), c.Retained(), c.EvolutionRate))
		}
		b.WriteString(spread(left, right, w) + "\n")
	}
	return b.String()
}

// liveTail keeps the streaming reply within the screen; the full reply is
// printed to scrollback when it finishes.
func (m *chatModel) liveTail() string {
	lines := strings.Split(m.live, "\n")
	room := max(4, m.e.h-8)
	if len(lines) > room {
		lines = lines[len(lines)-room:]
	}
	return strings.Join(lines, "\n")
}

func (m *chatModel) toastLine() string {
	if !toastActive(m.toastAt, 3*time.Second) {
		return ""
	}
	left := 3*time.Second - time.Since(m.toastAt)
	if left > 700*time.Millisecond || !m.e.motion() {
		return m.toast
	}
	// Fade: strip styling and dim toward the background.
	p := brand.P()
	return brand.Fade(ansi.Strip(m.toast), float64(left)/float64(700*time.Millisecond), p.Bg, p.Muted)
}

// spinnerLine cycles through the four steps of the loop. Each word
// "mutates" into place, a highlight sweeps across it, and the mark pulses.
func (m *chatModel) spinnerLine() string {
	p := brand.P()
	el := time.Since(m.started)
	secs := int(el.Seconds())
	meta := brand.Faint(fmt.Sprintf("  %ds · esc to interrupt", secs))
	if !m.e.motion() {
		return brand.Mark() + " " + brand.Blue("Working…") + meta
	}
	phases := []string{"Varying", "Comparing", "Selecting", "Evolving"}
	if m.comparing {
		phases = []string{"Breeding variations", "Varying", "Comparing", "Breeding variations"}
	}
	const step = 1.6
	t := el.Seconds()
	idx := int(t/step) % len(phases)
	local := t - float64(int(t/step))*step
	word := phases[idx] + "…"
	if local < 0.4 {
		word = brand.Scramble(word, local/0.4, brand.Frame(el))
	}
	pos := mod(t*0.9, 1.6) - 0.3
	return brand.Pulse(el) + " " + brand.Shimmer(word, pos, p.Blue, p.Shine, 0.3) + meta
}

func (m *chatModel) feedbackBar() string {
	p := brand.P()
	var opts []string
	for i, o := range feedbackOpts {
		st := lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Color(p.Muted))
		if i == m.fbSel {
			st = st.Bold(true).Background(lipgloss.Color(p.Pale)).Foreground(lipgloss.Color(p.Blue))
		}
		opts = append(opts, st.Render(o))
	}
	return "  " + brand.Text("Did this work?") + "  " + strings.Join(opts, " ") + "  " +
		brand.Faint("←→ choose · enter · or just keep typing")
}

func (m *chatModel) cardWidth() int {
	if m.e.w >= 90 {
		return (m.e.w - 1) / 2
	}
	return m.e.w
}

func (m *chatModel) compareView() string {
	p := brand.P()
	w, h := m.e.w, m.e.h
	cw := m.cardWidth()
	side := w >= 90
	room := max(5, h-9)
	if !side {
		room = max(4, (h-11)/2)
	}
	done := m.bothDone()
	dying := !m.choosingAt.IsZero()
	dieT := 0.0
	if dying {
		dieT = brand.EaseOut(float64(time.Since(m.choosingAt)) / float64(m.dieTime()))
	}

	// Gather each card's lines, then pad both to the same height.
	var bodies [2][]string
	maxN := 1
	for i := range m.vars {
		v := m.vars[i]
		lines := []string{brand.Faint("…")}
		if v.live != "" {
			lines = strings.Split(v.live, "\n")
		}
		if len(lines) > room {
			if v.done {
				lines = append(lines[:room-1], brand.Faint("…"))
			} else {
				lines = lines[len(lines)-room:]
			}
		}
		if dying && i != m.choice {
			// The loser dies out: it fades and collapses from the bottom.
			keep := int(float64(len(lines)) * (1 - dieT))
			faded := make([]string, 0, keep)
			for _, l := range lines[:keep] {
				faded = append(faded, brand.Fade(ansi.Strip(l), 1-dieT, p.Bg, p.Faint))
			}
			lines = faded
		}
		bodies[i] = lines
		if !dying {
			maxN = max(maxN, len(lines))
		}
	}
	if dying {
		maxN = max(len(bodies[m.choice]), 1)
	}

	var cards [2]string
	for i := range m.vars {
		v := m.vars[i]
		lines := bodies[i]
		for len(lines) < maxN {
			lines = append(lines, "")
		}
		title := fmt.Sprintf("Variation %c · %s", 'A'+i, variantNames[i])
		hint := ""
		bc, tc := p.Hair, p.Muted
		switch {
		case dying && i == m.choice:
			bc, tc, hint = p.Blue, p.Blue, "survives"
		case dying:
			bc, tc, hint = p.Hair, p.Faint, "dies out"
		case !v.done:
			hint = brand.SpinnerFrame(time.Since(m.started))
		case done && i == m.choice:
			bc, tc, hint = p.Blue, p.Blue, "selected"
		case v.err != nil:
			bc, tc, hint = p.Rust, p.Rust, "error"
		default:
			hint = "✓"
		}
		cards[i] = titledBox(title, hint, lines, cw, bc, tc)
	}

	var out string
	if side {
		out = lipgloss.JoinHorizontal(lipgloss.Top, cards[0], " ", cards[1])
	} else {
		out = cards[0] + "\n" + cards[1]
	}
	switch {
	case dying:
		out += "\n" + brand.Blue("  ● ") + brand.Muted(fmt.Sprintf("Variation %c survives. The other dies out.", 'A'+m.choice))
	case done:
		out += "\n  " + brand.Text("Which should survive?") + "  " +
			keyHint("←→", "choose", "enter", "select", "esc", "discard both")
	default:
		out += "\n" + m.spinnerLine()
	}
	return out
}
