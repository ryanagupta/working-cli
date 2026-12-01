// Package backend is where the CLI talks to Working's services.
// Agent streams replies; Account handles sign-in. The Demo types are
// stand-ins so the UI runs without a server: replace them with real clients.
package backend

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Event is one piece of a streamed reply.
type Event struct {
	Text string
	Err  error
}

// Request is one prompt to the agent.
type Request struct {
	Prompt  string
	Variant int    // 0 = current best behaviour; 1, 2… = alternative variations to compare
	Model   string // Auto | Fast | Deep
	Rate    string // Conservative | Balanced | Exploratory
}

// Agent streams a reply. Close the channel when done and stop promptly
// when ctx is cancelled (the user pressed Esc).
type Agent interface {
	Stream(ctx context.Context, req Request) <-chan Event
}

type Session struct {
	Name  string
	Email string
	Token string
	New   bool // true for a freshly created account
}

// DeviceCode is a browser sign-in (e.g. Continue with Google): the user
// opens URL and confirms Code while the CLI polls.
type DeviceCode struct {
	Code string
	URL  string
}

type Account interface {
	SignIn(ctx context.Context, login, password string) (Session, error)
	SignUp(ctx context.Context, name, email, password string) (Session, error)
	ResetPassword(ctx context.Context, email string) error
	StartDeviceLogin(ctx context.Context) (DeviceCode, error)
	PollDeviceLogin(ctx context.Context, dc DeviceCode) (Session, error)
}

// Topic maps a prompt to one of Working's work areas.
func Topic(prompt string) string {
	p := strings.ToLower(prompt)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(p, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("email", "reply", "message", "slack", "respond"):
		return "Email and messages"
	case has("plan", "week", "schedule", "calendar", "priorit"):
		return "Planning your week"
	case has("code", "sql", "query", "script", "data", "bug", "function"):
		return "Code and data"
	case has("write", "draft", "essay", "post", "blog", "rewrite"):
		return "Writing in your voice"
	default:
		return "Research and reading"
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-time.After(d):
		return true
	case <-ctx.Done():
		return false
	}
}

// ---------------------------------------------------------------- demo account

// DemoAccount accepts any login with a password of 8+ characters.
type DemoAccount struct{}

var ErrBadLogin = errors.New("Incorrect email or password.")

func nameFrom(login string) string {
	n := login
	if i := strings.IndexByte(n, '@'); i > 0 {
		n = n[:i]
	}
	parts := strings.FieldsFunc(n, func(r rune) bool { return r == '.' || r == '_' || r == '-' || r == ' ' })
	if len(parts) == 0 {
		return "there"
	}
	return strings.ToUpper(parts[0][:1]) + parts[0][1:]
}

func (DemoAccount) SignIn(ctx context.Context, login, password string) (Session, error) {
	if !sleep(ctx, 1100*time.Millisecond) {
		return Session{}, ctx.Err()
	}
	if len(password) < 8 {
		return Session{}, ErrBadLogin
	}
	return Session{Name: nameFrom(login), Email: login, Token: "demo-token"}, nil
}

func (DemoAccount) SignUp(ctx context.Context, name, email, password string) (Session, error) {
	if !sleep(ctx, 1300*time.Millisecond) {
		return Session{}, ctx.Err()
	}
	return Session{Name: nameFrom(name), Email: email, Token: "demo-token", New: true}, nil
}

func (DemoAccount) ResetPassword(ctx context.Context, email string) error {
	if !sleep(ctx, 900*time.Millisecond) {
		return ctx.Err()
	}
	return nil
}

func (DemoAccount) StartDeviceLogin(ctx context.Context) (DeviceCode, error) {
	if !sleep(ctx, 500*time.Millisecond) {
		return DeviceCode{}, ctx.Err()
	}
	return DeviceCode{Code: "WKNG-4821", URL: "https://useworking.app/login"}, nil
}

func (DemoAccount) PollDeviceLogin(ctx context.Context, dc DeviceCode) (Session, error) {
	if !sleep(ctx, 5*time.Second) {
		return Session{}, ctx.Err()
	}
	return Session{Name: "Friend", Email: "google-account", Token: "demo-token"}, nil
}

// ---------------------------------------------------------------- demo agent

// DemoAgent streams canned markdown. Variant 1 leads with the answer,
// variant 2 gives context first, so /vary has two real alternatives.
type DemoAgent struct{}

func (DemoAgent) Stream(ctx context.Context, req Request) <-chan Event {
	ch := make(chan Event)
	go func() {
		defer close(ch)
		if !sleep(ctx, time.Duration(800+req.Variant*300)*time.Millisecond) {
			return
		}
		delay := 18 * time.Millisecond
		switch req.Model {
		case "Fast":
			delay = 8 * time.Millisecond
		case "Deep":
			delay = 28 * time.Millisecond
		}
		for _, tok := range strings.SplitAfter(demoReply(req), " ") {
			if !sleep(ctx, delay) {
				return
			}
			select {
			case ch <- Event{Text: tok}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch
}

func demoReply(req Request) string {
	contextFirst := req.Variant == 2
	switch Topic(req.Prompt) {
	case "Email and messages":
		if contextFirst {
			return "From the thread, they want two things: a time this week and an agenda.\n\nA reply that covers both:\n\n> Hi, thanks for reaching out. I've looked at the week and Thursday afternoon is the clearest. To make the most of it, I'll share a short agenda beforehand. Does 2pm work?\n>\n> Best,\n> You\n"
		}
		return "**Draft reply**\n\n> Hi, thanks for the note. Thursday works for me. I'll send a short agenda the day before so we can keep it to 30 minutes.\n>\n> Best,\n> You\n\nIt's shorter than your usual replies and leads with the decision, which is the version you kept last time.\n"
	case "Planning your week":
		if contextFirst {
			return "Your priorities first: the launch review on Wednesday, two research reads, and inbox zero by Friday.\n\nWith that in mind:\n\n1. **Mornings** are for deep work. That's 2.5 hours on the launch until Wednesday.\n2. **Afternoons** are for meetings and admin, batched after 15:30.\n3. **Friday** is lighter: review the week and plan the next one.\n"
		}
		return "**Your week, in blocks**\n\n| Day | Deep work | Admin |\n|---|---|---|\n| Mon | 09:00–11:30 | 16:00–17:00 |\n| Tue | 09:00–12:00 | 15:30–16:30 |\n| Wed | Launch review | 16:00–17:00 |\n| Thu | 09:00–11:30 | 14:00–15:00 |\n| Fri | 10:00–12:00 | Review the week |\n\nDeep work stays in the mornings, the pattern that has held up for four weeks.\n"
	case "Code and data":
		if contextFirst {
			return "The slow part is the full scan on `events`: there's no index on `user_id`, so every lookup reads the whole table.\n\nAdd the index, then query by range:\n\n```sql\nCREATE INDEX idx_events_user ON events (user_id, created_at);\n\nSELECT user_id, count(*) AS n\nFROM events\nWHERE created_at >= now() - interval '7 days'\nGROUP BY user_id\nORDER BY n DESC;\n```\n"
		}
		return "**Fix:** add a composite index and filter by date.\n\n```sql\nCREATE INDEX idx_events_user ON events (user_id, created_at);\n```\n\n| Before | After |\n|---|---|\n| Full table scan | Index range scan |\n| ~4.2 s | ~40 ms |\n\nThe table comes before the commentary. You kept that format last week.\n"
	case "Writing in your voice":
		if contextFirst {
			return "Your recent drafts open with a scene, then make the point. Here's an opening in that shape:\n\n> The first version of the product took a weekend. The second took a year, because we had to learn what people actually did with the first.\n\nIt keeps your short sentences and your habit of ending on a turn.\n"
		}
		return "**Opening line**\n\n> We built the first version in a weekend and spent a year learning what it was for.\n\nOne sentence, then the turn. You've cut longer openings from your last four drafts.\n"
	default:
		if contextFirst {
			return "## Background\n\n" + req.Prompt + " has a short history: early work set the terms, and recent studies argue about how far they generalise.\n\n## What it means for you\n\n- The strongest evidence comes from controlled studies.\n- The open question is whether results hold outside the lab.\n- Two papers are worth reading next.\n"
		}
		return "**Short answer:** it comes down to three things.\n\n1. **What's established:** the strongest evidence, and where it comes from.\n2. **What's contested:** where sources disagree, and why.\n3. **What to read next:** two papers worth your time.\n\nThis is a list rather than paragraphs because you've cut long paragraphs from your last five summaries.\n"
	}
}
