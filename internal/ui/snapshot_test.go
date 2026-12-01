package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"mycli/internal/backend"
	"mycli/internal/config"
)

// TestSnapshots writes plain-text renders of every screen to the file in
// $WORKING_SNAPSHOTS (skipped when unset). Useful for reviewing layout.
func TestSnapshots(t *testing.T) {
	out := os.Getenv("WORKING_SNAPSHOTS")
	if out == "" {
		t.Skip("set WORKING_SNAPSHOTS to a file path")
	}
	var b strings.Builder
	for _, size := range [][2]int{{120, 40}, {80, 24}} {
		cfg := config.Default()
		cfg.Session = &config.Session{Name: "Ada", Email: "ada@example.com"}
		cfg.Onboarded = true
		cfg.Generation = 42
		cfg.Skills = config.SampleSkills(time.Now())
		e := &env{cfg: cfg, agent: backend.DemoAgent{}, acct: backend.DemoAccount{}, w: size[0], h: size[1], detectedDark: true}

		shot := func(name string, s screen) {
			fmt.Fprintf(&b, "\n===== %s @ %dx%d =====\n%s\n", name, size[0], size[1], ansi.Strip(s.View()))
		}
		sp := newSplash(e, scrChat)
		sp.start = time.Now().Add(-2 * time.Second)
		shot("splash", sp)

		a := newAuth(e)
		a.Enter()
		a.enteredAt = time.Time{}
		shot("auth sign in", a)
		a.setMode(modeSignUp)
		a.enteredAt = time.Time{}
		a.pass.SetValue("hunter22!")
		shot("auth sign up", a)
		a.setMode(modeDevice)
		a.enteredAt = time.Time{}
		a.dc = &backend.DeviceCode{Code: "WKNG-4821", URL: "https://useworking.app/login"}
		shot("auth device", a)

		o := newOnboard(e)
		o.Enter()
		o.enteredAt = time.Time{}
		shot("onboard 1", o)
		o.step = 2
		shot("onboard 3", o)

		s := newSettings(e)
		s.Enter()
		s.enteredAt = time.Time{}
		s.sec, s.pane = 1, 1
		shot("settings agent", s)

		k := newSkills(e)
		k.Enter()
		k.enteredAt = time.Time{}
		shot("skills", k)

		c := newChat(e)
		fmt.Fprintf(&b, "\n===== chat banner @ %dx%d =====\n%s\n", size[0], size[1], ansi.Strip(c.banner()))
		c.feedback = true
		shot("chat feedback", c)
		c.feedback = false
		c.comparing = true
		c.started = time.Now()
		for i := range c.vars {
			req := backend.Request{Prompt: "plan my week", Variant: i + 1}
			ch := make(chan backend.Event)
			c.vars[i] = variation{ch: ch, done: true}
			c.Update(chunkMsg{v: i, ch: ch, text: demoText(req)})
		}
		shot("chat compare", c)
		c.Update(tea.KeyMsg{Type: tea.KeyRight})
		shot("chat compare B selected", c)
	}
	if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func demoText(req backend.Request) string {
	var s strings.Builder
	for ev := range (backend.DemoAgent{}).Stream(context.Background(), req) {
		s.WriteString(ev.Text)
	}
	return s.String()
}
