package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mycli/internal/brand"
)

type rowKind int

const (
	rkToggle rowKind = iota
	rkChoice
	rkAction
	rkInfo
)

type setRow struct {
	label, desc string
	kind        rowKind
	b           *bool
	s           *string
	opts, vals  []string // vals are stored values; nil = same as opts
	info        func() string
	act         func() tea.Cmd
	danger      bool
	confirm     string
	onChange    func()
}

type setSection struct {
	name string
	rows []setRow
}

type settingsModel struct {
	e          *env
	secs       []setSection
	sec, row   int
	pane       int // 0 sections, 1 rows
	confirming bool
	changedAt  map[string]time.Time
	toast      string
	toastAt    time.Time
	enteredAt  time.Time
}

func newSettings(e *env) *settingsModel {
	m := &settingsModel{e: e, changedAt: map[string]time.Time{}}
	m.secs = m.build()
	return m
}

func (m *settingsModel) build() []setSection {
	c := m.e.cfg
	sess := func(f func() string) func() string {
		return func() string {
			if c.Session == nil {
				return "Not signed in"
			}
			return f()
		}
	}
	return []setSection{
		{"Account", []setRow{
			{label: "Name", kind: rkInfo, info: sess(func() string { return c.Session.Name })},
			{label: "Email", kind: rkInfo, info: sess(func() string { return c.Session.Email })},
			{label: "Plan", kind: rkInfo, info: func() string { return "Preview" }},
			{label: "Sign out", desc: "Signs out of Working on this computer.", kind: rkAction, danger: true,
				confirm: "Press enter again to sign out", act: func() tea.Cmd {
					c.Session = nil
					m.e.save()
					return m.e.navTo(scrAuth)
				}},
		}},
		{"Agent", []setRow{
			{label: "Model", desc: "How much reasoning to spend on each reply.", kind: rkChoice,
				opts: []string{"Auto", "Fast", "Deep"}, s: &c.Model},
			{label: "Evolution rate", desc: "How boldly Working varies the way it works.", kind: rkChoice,
				opts: []string{"Conservative", "Balanced", "Exploratory"}, s: &c.EvolutionRate},
			{label: "Offer variations", desc: "After each reply, ask whether to keep, vary or reject it.", kind: rkToggle, b: &c.ShowVariations},
			{label: "Retain automatically", desc: "Promote a trial to a retained skill once it holds up.", kind: rkToggle, b: &c.AutoRetain},
			{label: "Work areas", desc: "What Working focuses its variations on. Enter to choose again.", kind: rkAction,
				info: func() string {
					if len(c.WorkAreas) == 0 {
						return "None yet"
					}
					return strings.Join(c.WorkAreas, ", ")
				}, act: func() tea.Cmd { return m.e.navTo(scrOnboard) }},
		}},
		{"Appearance", []setRow{
			{label: "Theme", desc: "Auto follows your terminal's background.", kind: rkChoice,
				opts: []string{"Auto", "Dark", "Light"}, vals: []string{"auto", "dark", "light"}, s: &c.Theme,
				onChange: func() { brand.Apply(c.Theme, m.e.detectedDark) }},
			{label: "Animations", desc: "Splash, spinners and transitions. Turn off for reduced motion.", kind: rkToggle, b: &c.Animations},
			{label: "Generation counter", desc: "Show the generation and skill count under the prompt.", kind: rkToggle, b: &c.ShowGeneration},
		}},
		{"Privacy", []setRow{
			{label: "Learn from my feedback", desc: "Keeps, rejections and choices between variations shape your skills.", kind: rkToggle, b: &c.ShareFeedback},
			{label: "Keep prompt history", desc: "Saves your prompts on this computer so ↑ can recall them.", kind: rkToggle, b: &c.KeepHistory},
			{label: "Clear prompt history", desc: "Deletes saved prompts from this computer.", kind: rkAction, danger: true,
				confirm: "Press enter again to clear your prompt history", act: func() tea.Cmd {
					c.History = nil
					m.e.save()
					m.flash("✓ History cleared")
					return nil
				}},
			{label: "Forget all skills", desc: "Start again from generation 000.", kind: rkAction, danger: true,
				confirm: "Press enter again to forget every skill", act: func() tea.Cmd {
					c.Skills, c.Generation = nil, 0
					m.e.save()
					m.flash("✓ All skills forgotten")
					return nil
				}},
		}},
		{"About", []setRow{
			{label: "Version", kind: rkInfo, info: func() string { return Version }},
			{label: "Config file", kind: rkInfo, info: func() string { return c.File() }},
			{label: "Website", kind: rkInfo, info: func() string { return "useworking.app" }},
			{label: "Support", kind: rkInfo, info: func() string { return "support@useworking.app" }},
		}},
	}
}

func (m *settingsModel) Enter() tea.Cmd { m.enteredAt = time.Now(); return nil }

func (m *settingsModel) Animating() bool {
	if toastActive(m.toastAt, 2500*time.Millisecond) {
		return true
	}
	if !m.e.motion() {
		return false
	}
	for _, t := range m.changedAt {
		if time.Since(t) < 250*time.Millisecond {
			return true
		}
	}
	return time.Since(m.enteredAt) < 400*time.Millisecond
}

func (m *settingsModel) flash(s string) { m.toast, m.toastAt = s, time.Now() }

func (m *settingsModel) rows() []setRow { return m.secs[m.sec].rows }

func (r setRow) index() int {
	vals := r.vals
	if vals == nil {
		vals = r.opts
	}
	for i, v := range vals {
		if strings.EqualFold(v, *r.s) {
			return i
		}
	}
	return 0
}

func (r setRow) setIndex(i int) {
	vals := r.vals
	if vals == nil {
		vals = r.opts
	}
	*r.s = vals[(i+len(vals))%len(vals)]
}

func (m *settingsModel) Update(msg tea.Msg) tea.Cmd {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}
	k := km.String()
	if m.confirming && k != "enter" {
		m.confirming = false
		if k == "esc" {
			return nil
		}
	}
	rows := m.rows()
	switch k {
	case "esc", "q":
		return m.e.navTo(scrChat)
	case "up", "k":
		if m.pane == 0 {
			m.sec = (m.sec - 1 + len(m.secs)) % len(m.secs)
			m.row = 0
		} else {
			m.row = (m.row - 1 + len(rows)) % len(rows)
		}
	case "down", "j":
		if m.pane == 0 {
			m.sec = (m.sec + 1) % len(m.secs)
			m.row = 0
		} else {
			m.row = (m.row + 1) % len(rows)
		}
	case "tab":
		m.pane ^= 1
	case "right", "l":
		if m.pane == 0 {
			m.pane = 1
		} else if r := rows[m.row]; r.kind == rkChoice {
			return m.change(r, func() { r.setIndex(r.index() + 1) })
		}
	case "left", "h":
		if r := rows[m.row]; m.pane == 1 && r.kind == rkChoice {
			return m.change(r, func() { r.setIndex(r.index() - 1) })
		}
		m.pane = 0
	case "enter", " ":
		if m.pane == 0 {
			m.pane = 1
			return nil
		}
		return m.activate(rows[m.row])
	}
	return nil
}

func (m *settingsModel) change(r setRow, f func()) tea.Cmd {
	f()
	if r.onChange != nil {
		r.onChange()
	}
	m.changedAt[r.label] = time.Now()
	m.e.save()
	m.flash("✓ Saved")
	return nil
}

func (m *settingsModel) activate(r setRow) tea.Cmd {
	switch r.kind {
	case rkToggle:
		return m.change(r, func() { *r.b = !*r.b })
	case rkChoice:
		return m.change(r, func() { r.setIndex(r.index() + 1) })
	case rkAction:
		if r.confirm != "" && !m.confirming {
			m.confirming = true
			return nil
		}
		m.confirming = false
		return r.act()
	}
	return nil
}

func (m *settingsModel) View() string {
	p := brand.P()
	w, h := m.e.w, m.e.h
	cw := min(w-4, 100)
	sideW := 18
	pw := cw - sideW - 3

	header := spread(brand.Wordmark()+brand.Faint("  /  ")+brand.Bold("Settings"), keyHint("esc", "back"), cw)

	var side []string
	for i, s := range m.secs {
		switch {
		case i == m.sec && m.pane == 0:
			side = append(side, brand.Blue("› ")+brand.C(p.Blue).Bold(true).Render(s.name))
		case i == m.sec:
			side = append(side, "  "+brand.Bold(s.name))
		default:
			side = append(side, "  "+brand.Muted(s.name))
		}
	}

	var panel []string
	panel = append(panel, brand.Faint(strings.ToUpper(m.secs[m.sec].name)), "")
	for i, r := range m.rows() {
		focused := m.pane == 1 && i == m.row
		bar := "  "
		label := brand.Text(r.label)
		if focused {
			bar = brand.Blue("▌ ")
			label = brand.Bold(r.label)
		}
		if r.danger {
			label = brand.Rust(r.label)
			if focused {
				label = brand.C(p.Rust).Bold(true).Render(r.label)
			}
		}
		value := m.value(r, focused, pw-lipgloss.Width(r.label)-6)
		panel = append(panel, spread(bar+label, value, pw))
		desc := r.desc
		switch {
		case focused && m.confirming:
			panel = append(panel, "  "+brand.Rust(r.confirm)+brand.Faint(" · esc to cancel"))
		case desc != "":
			panel = append(panel, "  "+brand.Faint(truncate(desc, pw-2)))
		}
		panel = append(panel, "")
	}

	height := max(len(side), len(panel))
	sep := brand.C(p.Hair).Render(strings.TrimRight(strings.Repeat("│\n", height), "\n"))
	sideView := lipgloss.NewStyle().Width(sideW).Height(height).Render(strings.Join(side, "\n"))
	panelView := lipgloss.NewStyle().Width(pw).Render(strings.Join(panel, "\n"))

	slide := 0
	if m.e.motion() {
		slide = int((1 - brand.EaseOut(time.Since(m.enteredAt).Seconds()/0.35)) * 4)
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, sideView, " ", sep, " ", strings.Repeat(" ", slide)+panelView)

	footer := spread(keyHint("↑↓", "move", "←→", "change", "enter", "toggle", "tab", "switch pane"),
		toastView(m.toast, m.toastAt, 2500*time.Millisecond), cw)

	page := strings.Join([]string{header, rule(cw), "", body}, "\n")
	pageH := lipgloss.Height(page)
	gap := max(0, h-pageH-3)
	return lipgloss.NewStyle().PaddingLeft(max(0, (w-cw)/2)).PaddingTop(1).
		Render(page + strings.Repeat("\n", gap) + "\n" + rule(cw) + "\n" + footer)
}

func (m *settingsModel) value(r setRow, focused bool, room int) string {
	switch r.kind {
	case rkToggle:
		return toggleView(*r.b, m.changedAt[r.label], m.e.motion())
	case rkChoice:
		return segmented(r.opts, r.index(), focused)
	case rkAction:
		v := ""
		if r.info != nil {
			v = truncate(r.info(), room-4)
		}
		if focused {
			return brand.Muted(v) + brand.Blue("  ⏎")
		}
		return brand.Muted(v)
	default:
		return brand.Muted(truncate(r.info(), room))
	}
}

func truncate(s string, n int) string {
	rs := []rune(s)
	if n <= 1 || len(rs) <= n {
		return s
	}
	return string(rs[:n-1]) + "…"
}
