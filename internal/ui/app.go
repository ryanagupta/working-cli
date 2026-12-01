// Package ui is Working's terminal interface: splash, auth, onboarding,
// chat, settings and skills screens, routed by App.
//
// Full-screen screens use the terminal's alternate screen. Chat runs
// inline so replies stay in normal scrollback.
package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mycli/internal/backend"
	"mycli/internal/brand"
	"mycli/internal/config"
)

const Version = "0.1.0-preview"

type screenID int

const (
	scrSplash screenID = iota
	scrAuth
	scrOnboard
	scrChat
	scrSettings
	scrSkills
)

type screen interface {
	Enter() tea.Cmd
	Update(tea.Msg) tea.Cmd
	View() string
	Animating() bool
}

// env is shared by every screen.
type env struct {
	cfg          *config.Config
	agent        backend.Agent
	acct         backend.Account
	w, h         int
	detectedDark bool
	pending      *screenID
}

// navTo asks App to switch screens as soon as the current Update returns.
// It is synchronous so keys typed right after never reach the old screen.
func (e *env) navTo(id screenID) tea.Cmd {
	e.pending = &id
	return nil
}

func (e *env) motion() bool { return e.cfg.Animations }

func (e *env) save() { _ = e.cfg.Save() }

type frameMsg time.Time

func frameTick() tea.Cmd {
	return tea.Tick(time.Second/30, func(t time.Time) tea.Msg { return frameMsg(t) })
}

type App struct {
	e       *env
	cur     screenID
	scr     screen
	chat    *chatModel
	inAlt   bool
	ticking bool
}

func NewApp(cfg *config.Config, agent backend.Agent, acct backend.Account, detectedDark bool) *App {
	brand.Apply(cfg.Theme, detectedDark)
	return &App{e: &env{cfg: cfg, agent: agent, acct: acct, w: 80, h: 24, detectedDark: detectedDark}}
}

func (a *App) Init() tea.Cmd {
	if a.e.motion() {
		return a.goTo(scrSplash)
	}
	return a.goTo(a.home())
}

// home is where the user lands after the splash.
func (a *App) home() screenID {
	switch {
	case a.e.cfg.Session == nil:
		return scrAuth
	case !a.e.cfg.Onboarded:
		return scrOnboard
	default:
		return scrChat
	}
}

func (a *App) goTo(id screenID) tea.Cmd {
	a.cur = id
	switch id {
	case scrSplash:
		a.scr = newSplash(a.e, a.home())
	case scrAuth:
		a.chat = nil // a new account starts a fresh conversation
		a.scr = newAuth(a.e)
	case scrOnboard:
		a.scr = newOnboard(a.e)
	case scrChat:
		if a.chat == nil {
			a.chat = newChat(a.e)
		}
		a.scr = a.chat
	case scrSettings:
		a.scr = newSettings(a.e)
	case scrSkills:
		a.scr = newSkills(a.e)
	}

	var seq []tea.Cmd
	wantAlt := id != scrChat
	if wantAlt && !a.inAlt {
		seq = append(seq, tea.EnterAltScreen)
	} else if !wantAlt && a.inAlt {
		seq = append(seq, tea.ExitAltScreen)
	}
	a.inAlt = wantAlt
	if c := a.scr.Enter(); c != nil {
		seq = append(seq, c)
	}
	return tea.Batch(tea.Sequence(seq...), a.tick())
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.e.w, a.e.h = msg.Width, msg.Height
	case frameMsg:
		a.ticking = false
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" && a.cur != scrChat {
			return a, tea.Quit
		}
	}
	cmd := a.scr.Update(msg)
	if id := a.e.pending; id != nil {
		a.e.pending = nil
		return a, tea.Batch(cmd, a.goTo(*id))
	}
	return a, tea.Batch(cmd, a.tick())
}

// tick keeps one 30fps frame loop running while the screen is animating.
func (a *App) tick() tea.Cmd {
	if a.ticking || !a.scr.Animating() {
		return nil
	}
	a.ticking = true
	return frameTick()
}

func (a *App) View() string { return a.scr.View() }
