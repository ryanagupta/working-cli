package ui

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mycli/internal/backend"
	"mycli/internal/brand"
	"mycli/internal/config"
)

type authMode int

const (
	modeSignIn authMode = iota
	modeSignUp
	modeReset
	modeDevice
)

type authItem int

const (
	itGoogle authItem = iota
	itName
	itEmail
	itPass
	itSubmit
	itReset
	itSwitch
	itBack
	itOpen
)

type authResultMsg struct {
	s    backend.Session
	err  error
	mode authMode
}

type deviceStartMsg struct {
	dc  backend.DeviceCode
	err error
}

type authModel struct {
	e     *env
	mode  authMode
	focus int

	name, email, pass textinput.Model
	showPass          bool

	busy     bool
	busyAt   time.Time
	cancel   context.CancelFunc
	err      string
	errField authItem
	errAt    time.Time
	info     string
	dc       *backend.DeviceCode

	doneAt    time.Time
	doneName  string
	navigated bool
	enteredAt time.Time
	start     time.Time
}

func newAuth(e *env) *authModel {
	p := brand.P()
	mk := func(ph string) textinput.Model {
		t := textinput.New()
		t.Prompt = ""
		t.Placeholder = ph
		t.CharLimit = 120
		t.TextStyle = brand.C(p.Text)
		t.PlaceholderStyle = brand.C(p.Faint)
		t.Cursor.Style = brand.C(p.Blue)
		return t
	}
	m := &authModel{e: e, name: mk("Ada Lovelace"), email: mk("you@example.com"), pass: mk("At least 8 characters")}
	m.pass.EchoMode = textinput.EchoPassword
	m.pass.EchoCharacter = '•'
	return m
}

func (m *authModel) Enter() tea.Cmd {
	m.start = time.Now()
	m.setMode(modeSignIn)
	return textinput.Blink
}

func (m *authModel) items() []authItem {
	switch m.mode {
	case modeSignUp:
		return []authItem{itGoogle, itName, itEmail, itPass, itSubmit, itSwitch}
	case modeReset:
		return []authItem{itEmail, itSubmit, itBack}
	case modeDevice:
		return []authItem{itOpen, itBack}
	default:
		return []authItem{itGoogle, itEmail, itPass, itSubmit, itReset, itSwitch}
	}
}

func (m *authModel) cur() authItem { return m.items()[m.focus] }

func (m *authModel) setMode(md authMode) {
	if m.cancel != nil {
		m.cancel()
	}
	m.mode, m.err, m.info, m.busy = md, "", "", false
	m.enteredAt = time.Now()
	m.focus = 0
	first := itEmail
	if md == modeSignUp {
		first = itName
	}
	m.focusOn(first)
}

func (m *authModel) focusOn(it authItem) {
	for i, x := range m.items() {
		if x == it {
			m.focus = i
		}
	}
	m.syncFocus()
}

func (m *authModel) syncFocus() {
	m.name.Blur()
	m.email.Blur()
	m.pass.Blur()
	switch m.cur() {
	case itName:
		m.name.Focus()
	case itEmail:
		m.email.Focus()
	case itPass:
		m.pass.Focus()
	}
}

func (m *authModel) move(d int) {
	n := len(m.items())
	m.focus = (m.focus + d + n) % n
	m.syncFocus()
}

func (m *authModel) Animating() bool {
	if !m.doneAt.IsZero() {
		return true
	}
	if !m.e.motion() {
		return false
	}
	return m.busy || m.mode == modeDevice || m.e.w >= 100 ||
		time.Since(m.errAt) < 500*time.Millisecond || time.Since(m.enteredAt) < 400*time.Millisecond
}

func (m *authModel) fail(msg string, it authItem) {
	m.busy = false
	m.err, m.errField, m.errAt = msg, it, time.Now()
	m.info = ""
	if it != itSubmit {
		m.focusOn(it)
	}
}

func (m *authModel) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case frameMsg:
		if !m.doneAt.IsZero() && !m.navigated && time.Since(m.doneAt) > 1100*time.Millisecond {
			m.navigated = true
			return m.finish()
		}
		return nil

	case authResultMsg:
		if msg.mode != m.mode {
			return nil // stale result from a mode the user left
		}
		m.busy = false
		if msg.err != nil {
			if msg.err == context.Canceled {
				return nil
			}
			m.fail(msg.err.Error(), itPass)
			return nil
		}
		if msg.mode == modeReset {
			m.info = "If an account exists for that email, a reset link is on its way."
			return nil
		}
		m.signedIn(msg.s)
		if !m.e.motion() {
			m.navigated = true
			return m.finish()
		}
		return nil

	case deviceStartMsg:
		if msg.err != nil {
			m.setMode(modeSignIn)
			m.fail("Couldn't start browser sign-in. Try again.", itSubmit)
			return nil
		}
		m.dc = &msg.dc
		return m.pollDevice()

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	var cmd tea.Cmd
	switch m.cur() {
	case itName:
		m.name, cmd = m.name.Update(msg)
	case itEmail:
		m.email, cmd = m.email.Update(msg)
	case itPass:
		m.pass, cmd = m.pass.Update(msg)
	}
	return cmd
}

func (m *authModel) handleKey(msg tea.KeyMsg) tea.Cmd {
	if !m.doneAt.IsZero() {
		return nil
	}
	k := msg.String()
	if m.busy && k != "esc" {
		return nil
	}
	switch k {
	case "tab", "down":
		m.move(1)
		return nil
	case "shift+tab", "up":
		m.move(-1)
		return nil
	case "ctrl+r":
		m.showPass = !m.showPass
		m.pass.EchoMode = textinput.EchoPassword
		if m.showPass {
			m.pass.EchoMode = textinput.EchoNormal
		}
		return nil
	case "esc":
		if m.busy && m.mode != modeDevice {
			m.cancel()
			m.busy = false
			return nil
		}
		if m.mode != modeSignIn {
			m.setMode(modeSignIn)
		}
		return nil
	case "enter":
		return m.activate()
	}

	var cmd tea.Cmd
	switch m.cur() {
	case itName:
		m.name, cmd = m.name.Update(msg)
	case itEmail:
		m.email, cmd = m.email.Update(msg)
	case itPass:
		m.pass, cmd = m.pass.Update(msg)
	default:
		return nil
	}
	m.err = ""
	return cmd
}

func (m *authModel) activate() tea.Cmd {
	switch it := m.cur(); it {
	case itName, itEmail, itPass:
		// Enter on the last field submits; otherwise go to the next one.
		next := m.items()[min(m.focus+1, len(m.items())-1)]
		if next == itSubmit {
			return m.submit()
		}
		m.move(1)
	case itSubmit:
		return m.submit()
	case itGoogle:
		return m.startDevice()
	case itReset:
		m.setMode(modeReset)
	case itSwitch:
		if m.mode == modeSignIn {
			m.setMode(modeSignUp)
		} else {
			m.setMode(modeSignIn)
		}
	case itBack:
		m.setMode(modeSignIn)
	case itOpen:
		if m.dc != nil {
			openBrowser(m.dc.URL)
			m.info = "Opened your browser."
		}
	}
	return nil
}

func validEmail(s string) bool {
	at := strings.IndexByte(s, '@')
	return at > 0 && strings.Contains(s[at:], ".") && !strings.ContainsAny(s, " \t")
}

func (m *authModel) submit() tea.Cmd {
	name := strings.TrimSpace(m.name.Value())
	email := strings.TrimSpace(m.email.Value())
	pass := m.pass.Value()

	switch m.mode {
	case modeSignIn:
		if email == "" {
			m.fail("Enter your email or username.", itEmail)
			return nil
		}
		if pass == "" {
			m.fail("Enter your password.", itPass)
			return nil
		}
	case modeSignUp:
		if name == "" {
			m.fail("Tell us what to call you.", itName)
			return nil
		}
		if !validEmail(email) {
			m.fail("Enter a valid email address.", itEmail)
			return nil
		}
		if len(pass) < 8 {
			m.fail("Use at least 8 characters.", itPass)
			return nil
		}
	case modeReset:
		if !validEmail(email) {
			m.fail("Enter the email you signed up with.", itEmail)
			return nil
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.busy, m.busyAt, m.err, m.info = true, time.Now(), "", ""
	acct, mode := m.e.acct, m.mode
	return func() tea.Msg {
		var s backend.Session
		var err error
		switch mode {
		case modeSignIn:
			s, err = acct.SignIn(ctx, email, pass)
		case modeSignUp:
			s, err = acct.SignUp(ctx, name, email, pass)
		case modeReset:
			err = acct.ResetPassword(ctx, email)
		}
		return authResultMsg{s, err, mode}
	}
}

func (m *authModel) startDevice() tea.Cmd {
	m.setMode(modeDevice)
	m.dc = nil
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	acct := m.e.acct
	return func() tea.Msg {
		dc, err := acct.StartDeviceLogin(ctx)
		return deviceStartMsg{dc, err}
	}
}

func (m *authModel) pollDevice() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	acct, dc := m.e.acct, *m.dc
	return func() tea.Msg {
		s, err := acct.PollDeviceLogin(ctx, dc)
		return authResultMsg{s, err, modeDevice}
	}
}

func (m *authModel) signedIn(s backend.Session) {
	cfg := m.e.cfg
	cfg.Session = &config.Session{Name: s.Name, Email: s.Email, Token: s.Token}
	if s.New {
		cfg.Onboarded = false
		cfg.Skills = nil
		cfg.Generation = 0
	} else if len(cfg.Skills) == 0 {
		// Demo: an existing account arrives with some evolved history.
		cfg.Skills = config.SampleSkills(time.Now())
		cfg.Generation = max(cfg.Generation, 42)
		cfg.Onboarded = true
	}
	m.e.save()
	m.doneAt, m.doneName = time.Now(), s.Name
}

func (m *authModel) finish() tea.Cmd {
	if m.e.cfg.Onboarded {
		return m.e.navTo(scrChat)
	}
	return m.e.navTo(scrOnboard)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// ---------------------------------------------------------------- view

func (m *authModel) View() string {
	w, h := m.e.w, m.e.h
	fw := min(46, w-4)
	form := m.formView(fw)

	off, slide := 0, 0
	if m.e.motion() {
		off = brand.Shake(time.Since(m.errAt))
		slide = int((1 - brand.EaseOut(time.Since(m.enteredAt).Seconds()/0.35)) * 6)
	}
	form = lipgloss.NewStyle().PaddingLeft(9 + off + slide).PaddingRight(9 - off - slide).Render(form)

	body := form
	if w >= 100 && h >= 26 {
		body = lipgloss.JoinHorizontal(lipgloss.Center, form, "  ", m.panelView(min(46, w-fw-30)))
	}
	hint := keyHint("tab", "next", "enter", "select", "ctrl+r", "show password", "ctrl+c", "quit")
	if m.mode == modeDevice || m.mode == modeReset {
		hint = keyHint("tab", "next", "enter", "select", "esc", "back", "ctrl+c", "quit")
	}
	return lipgloss.Place(w, h-1, lipgloss.Center, lipgloss.Center, body) + "\n" + center(hint, w)
}

func (m *authModel) formView(fw int) string {
	p := brand.P()
	focus := m.cur()
	is := func(it authItem) bool { return focus == it }
	bad := func(it authItem) bool { return m.err != "" && m.errField == it }

	var l []string
	add := func(s ...string) { l = append(l, s...) }

	heading, sub := "Your next idea starts here", "Sign in or create an account to get started."
	switch m.mode {
	case modeSignUp:
		heading, sub = "Create your account", "Start from a blank slate. Working learns from every choice you make."
	case modeReset:
		heading, sub = "Reset your password", "We'll email you a link to choose a new one."
	case modeDevice:
		heading, sub = "Continue with Google", "Open the sign-in page in your browser and confirm this code:"
	}
	add(brand.Wordmark(), "", brand.Bold(heading), wrap(sub, fw, p.Muted), "")

	passHint := "ctrl+r show"
	if m.showPass {
		passHint = "ctrl+r hide"
	}

	switch m.mode {
	case modeSignIn, modeSignUp:
		add(secondaryButton("G   Continue with Google", fw, is(itGoogle)), "", divider("or", fw), "")
		if m.mode == modeSignUp {
			add(field("Name", "", m.name.View(), fw, is(itName), bad(itName)))
			add(field("Email", "", m.email.View(), fw, is(itEmail), bad(itEmail)))
		} else {
			add(field("Email or username", "", m.email.View(), fw, is(itEmail), bad(itEmail)))
		}
		add(field("Password", passHint, m.pass.View(), fw, is(itPass), bad(itPass)))
		if m.mode == modeSignUp {
			add(strengthMeter(m.pass.Value(), fw))
		} else {
			add(lipgloss.PlaceHorizontal(fw, lipgloss.Right, link("Reset password", is(itReset))))
		}
		add("")
	case modeReset:
		add(field("Email", "", m.email.View(), fw, is(itEmail), bad(itEmail)), "")
	case modeDevice:
		add(m.codeView(fw), "", center(brand.Faint(m.deviceURL()), fw), "")
	}

	// Primary action and its states.
	label := map[authMode]string{modeSignIn: "Sign in", modeSignUp: "Create account", modeReset: "Send reset link", modeDevice: "Open browser"}[m.mode]
	switch {
	case !m.doneAt.IsZero():
		add(m.successButton(fw))
	case m.busy:
		busy := map[authMode]string{modeSignIn: "Signing in", modeSignUp: "Creating your account", modeReset: "Sending"}[m.mode]
		add(statusButton(brand.SpinnerFrame(time.Since(m.busyAt))+" "+busy+"…", fw, p.Pale, p.Blue))
	case m.mode == modeDevice:
		add(primaryButton(label, fw, is(itOpen)))
	default:
		add(primaryButton(label, fw, is(itSubmit)))
	}

	switch {
	case m.err != "":
		add(brand.Rust("✕ " + m.err))
	case m.info != "":
		add(wrap("✓ "+m.info, fw, p.Sage))
	case m.mode == modeDevice && m.doneAt.IsZero():
		wait := "Starting…"
		if m.dc != nil {
			wait = "Waiting for you to confirm in the browser…"
		}
		add(brand.Spinner(time.Since(m.enteredAt)) + " " + brand.Muted(wait))
	default:
		add("")
	}
	add("")

	switch m.mode {
	case modeSignIn:
		add(center(brand.Muted("Don't have an account? ")+link("Sign up", is(itSwitch)), fw))
	case modeSignUp:
		add(center(brand.Muted("Already have an account? ")+link("Sign in", is(itSwitch)), fw))
	case modeReset:
		add(center(link("Back to sign in", is(itBack)), fw))
	case modeDevice:
		add(center(link("Use email instead", is(itBack)), fw))
	}
	return strings.Join(l, "\n")
}

// successButton sweeps a sage fill across the button, then shows the welcome.
func (m *authModel) successButton(fw int) string {
	p := brand.P()
	t := brand.EaseOut(time.Since(m.doneAt).Seconds() / 0.5)
	if !m.e.motion() {
		t = 1
	}
	label := "✓  Welcome, " + m.doneName
	filled := int(t * float64(fw))
	full := lipgloss.NewStyle().Width(fw).Align(lipgloss.Center).Render(label)
	rs := []rune(full)
	var b strings.Builder
	for i, r := range rs {
		st := lipgloss.NewStyle().Bold(true)
		if i < filled {
			st = st.Background(lipgloss.Color(p.Sage)).Foreground(lipgloss.Color(p.Bg))
		} else {
			st = st.Background(lipgloss.Color(p.Pale)).Foreground(lipgloss.Color(p.Pale))
		}
		b.WriteString(st.Render(string(r)))
	}
	return b.String()
}

func (m *authModel) deviceURL() string {
	if m.dc == nil {
		return " "
	}
	return m.dc.URL
}

// codeView shows the device code in letter tiles; tiles flip in one by one.
func (m *authModel) codeView(fw int) string {
	p := brand.P()
	if m.dc == nil {
		return center(brand.Faint("· · · ·  ·  · · · ·"), fw)
	}
	el := time.Since(m.enteredAt)
	var tiles []string
	for i, r := range m.dc.Code {
		ch := string(r)
		if r == '-' {
			tiles = append(tiles, brand.Faint(" – "))
			continue
		}
		if m.e.motion() && el < time.Duration(600+i*70)*time.Millisecond {
			ch = brand.Scramble("x", 0, brand.Frame(el)+i)
		}
		tiles = append(tiles, lipgloss.NewStyle().Bold(true).Padding(0, 1).
			Background(lipgloss.Color(p.Pale)).Foreground(lipgloss.Color(p.Blue)).Render(ch))
	}
	return center(strings.Join(tiles, " "), fw)
}

func strengthMeter(pass string, fw int) string {
	p := brand.P()
	score := 0
	if len(pass) >= 8 {
		score++
	}
	if len(pass) >= 12 {
		score++
	}
	if strings.ContainsAny(pass, "0123456789") {
		score++
	}
	if strings.ContainsAny(pass, "!@#$%^&*()-_=+[]{};:'\",.<>/?\\|`~") {
		score++
	}
	if pass == "" {
		return brand.Faint("Use 8 or more characters.")
	}
	names := []string{"Too short", "Weak", "Fair", "Good", "Strong"}
	colors := []string{p.Rust, p.Rust, p.Muted, p.Blue, p.Sage}
	seg := (fw - 12) / 4
	var b strings.Builder
	for i := 0; i < 4; i++ {
		c := p.Hair
		if i < score {
			c = colors[score]
		}
		b.WriteString(brand.C(c).Render(strings.Repeat("━", seg)) + " ")
	}
	return b.String() + brand.C(colors[score]).Render(names[score])
}

// panelView is the right-hand brand panel: the mark slowly shimmering, and
// the four steps of the evolutionary loop taking turns.
func (m *authModel) panelView(pw int) string {
	p := brand.P()
	el := time.Since(m.start)
	t := el.Seconds()
	size := 24
	if m.e.h >= 34 {
		size = 28
	}
	fx := brand.LogoFX{Reveal: 1, Shine: -1, Frame: brand.Frame(el) / 4}
	if m.e.motion() {
		cycle := mod(t, 4.0)
		if cycle < 1.1 {
			fx.Shine = cycle/1.1*1.4 - 0.2
		}
		fx.Noise = 0.1
	}
	logo := brand.LogoAnimated(size, fx)

	steps := []struct{ n, name, desc string }{
		{"01", "Vary", "Create bounded mutations of an existing skill."},
		{"02", "Compare", "Try the alternatives against the same task."},
		{"03", "Select", "Use your choices to pick the survivor."},
		{"04", "Evolve", "Version the survivor and repeat."},
	}
	active := int(t/1.6) % 4
	if !m.e.motion() {
		active = -1
	}
	var rows []string
	desc := " "
	for i, s := range steps {
		if i == active {
			rows = append(rows, brand.Blue(s.n)+"  "+brand.C(p.Text).Bold(true).Render(s.name))
			desc = s.desc
		} else {
			rows = append(rows, brand.Faint(s.n+"  "+s.name))
		}
	}
	rows = append(rows, "", brand.Muted(truncate(desc, pw)))
	text := lipgloss.NewStyle().Width(pw).Render(strings.Join(rows, "\n"))
	caption := brand.Italic("An agent that evolves with you.")
	return lipgloss.JoinVertical(lipgloss.Center, logo, "", caption, "", text)
}

func mod(a, b float64) float64 { return a - b*float64(int(a/b)) }
