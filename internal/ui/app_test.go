package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest"

	"mycli/internal/backend"
	"mycli/internal/config"
)

// These tests run the real program in a virtual 120×40 terminal and drive
// it with keystrokes. config.Default() has no file path, so nothing is
// written to disk.

func start(t *testing.T, cfg *config.Config) *teatest.TestModel {
	t.Helper()
	app := NewApp(cfg, backend.DemoAgent{}, backend.DemoAccount{}, true)
	return teatest.NewTestModel(t, app, teatest.WithInitialTermSize(120, 40))
}

func waitText(t *testing.T, tm *teatest.TestModel, want ...string) {
	t.Helper()
	var seen bytes.Buffer
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		seen.Write(b)
		out := ansi.Strip(seen.String())
		for _, w := range want {
			if !strings.Contains(out, w) {
				return false
			}
		}
		return true
	}, teatest.WithDuration(12*time.Second), teatest.WithCheckInterval(50*time.Millisecond))
}

func key(tm *teatest.TestModel, k tea.KeyType, n int) {
	for i := 0; i < n; i++ {
		tm.Send(tea.KeyMsg{Type: k})
	}
}

func typ(tm *teatest.TestModel, s string) {
	for _, r := range s {
		tm.Send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func runCmd(tm *teatest.TestModel, s string) {
	typ(tm, s)
	tm.Send(tea.KeyMsg{Type: tea.KeyEnter})
}

func TestSignInChatVarySettingsSkills(t *testing.T) {
	cfg := config.Default()
	tm := start(t, cfg)

	// Splash, skipped with a key.
	waitText(t, tm, "GENERATION")
	key(tm, tea.KeySpace, 1)
	waitText(t, tm, "Your next idea starts here", "Continue with Google", "Email or username")

	// A bad password shakes and shows an error.
	typ(tm, "ada@example.com")
	key(tm, tea.KeyTab, 1)
	typ(tm, "short")
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Incorrect email or password.")

	// A good one signs in and lands in chat (demo account is already onboarded).
	key(tm, tea.KeyBackspace, 5)
	typ(tm, "longpassword")
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Welcome, Ada")
	waitText(t, tm, "Signed in as", "Generation 042", "/help for commands")

	// A reply streams in, then the Keep / Vary / Reject bar appears.
	typ(tm, "plan my week")
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Did this work?")

	// Keep it: the generation advances.
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Kept", "generation 043")

	// /vary: two variations side by side, pick B.
	runCmd(tm, "/vary")
	waitText(t, tm, "Variation A", "Variation B", "Which should survive?")
	key(tm, tea.KeyRight, 1)
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Variation B survived")

	// Settings: toggle "Offer variations" in the Agent section.
	runCmd(tm, "/settings")
	waitText(t, tm, "Settings", "ACCOUNT", "Sign out")
	key(tm, tea.KeyDown, 1) // Agent section
	waitText(t, tm, "Evolution rate")
	key(tm, tea.KeyEnter, 1)
	key(tm, tea.KeyDown, 2)
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Saved")
	key(tm, tea.KeyEsc, 1)

	// Skills: sample skills plus the one /vary created.
	runCmd(tm, "/skills")
	waitText(t, tm, "Lead with the answer", "Give context first", "CONFIDENCE")
	key(tm, tea.KeySpace, 1)
	waitText(t, tm, "is off")
	key(tm, tea.KeyEsc, 1)

	key(tm, tea.KeyCtrlC, 2)
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	if cfg.ShowVariations {
		t.Error("settings toggle did not change ShowVariations")
	}
	if cfg.Generation < 44 {
		t.Errorf("generation = %d, want ≥ 44", cfg.Generation)
	}
	if cfg.Skills[0].Enabled {
		t.Error("skills toggle did not turn the first skill off")
	}
}

func TestSignUpAndOnboarding(t *testing.T) {
	cfg := config.Default()
	cfg.Animations = false // also covers the reduced-motion path
	tm := start(t, cfg)
	waitText(t, tm, "Your next idea starts here")

	// Focus starts on the email field; "Sign up" is four steps down.
	key(tm, tea.KeyDown, 4)
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Create your account")

	typ(tm, "Grace Hopper")
	key(tm, tea.KeyTab, 1)
	typ(tm, "not-an-email")
	key(tm, tea.KeyTab, 1)
	typ(tm, "longenough1!")
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Enter a valid email address.")

	key(tm, tea.KeyBackspace, 12)
	typ(tm, "grace@example.com")
	key(tm, tea.KeyTab, 1)
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "What do you work on?")

	// Nothing picked: refuse to continue.
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Pick at least one")
	key(tm, tea.KeySpace, 1)
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "How boldly should it explore?")
	key(tm, tea.KeyDown, 1)
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "You're set.")
	key(tm, tea.KeyEnter, 1)
	waitText(t, tm, "Signed in as", "Generation 000")

	key(tm, tea.KeyCtrlC, 2)
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	if !cfg.Onboarded || cfg.EvolutionRate != "Exploratory" || len(cfg.WorkAreas) != 1 {
		t.Errorf("onboarding saved %+v / %q / %v", cfg.Onboarded, cfg.EvolutionRate, cfg.WorkAreas)
	}
}
