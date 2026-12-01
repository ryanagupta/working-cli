# Onboarding: Working CLI

Read this first if you're an agent (or a person) picking up this project. It covers what exists, how it fits together, the decisions behind it, and what's left. `README.md` is the shorter user-facing version.

## What this is

A terminal client for **Working** (https://useworking.app), an AI startup whose product is "an agent that evolves with you". Each session the agent tries variations of how it handles a task. The variations the user prefers survive as *skills*; the rest die out. The CLI is built around that loop: after every reply the user picks **Keep / Vary / Reject**, and `/vary` shows two variations side by side so the user chooses the survivor.

The look is modelled on Claude Code's CLI (inline chat, bordered prompt box, streaming markdown, slash commands), styled with Working's brand.

**Stack:** Go 1.24+, Bubble Tea v1 (TUI runtime), Bubbles (text input), Lip Gloss (styling), Glamour (markdown). Go + Bubble Tea was chosen over TypeScript + Ink and Rust + Ratatui for fast startup, single-binary distribution and a good component ecosystem.

## Current status

- All screens are built and working: splash, sign in / sign up / reset / Continue with Google, onboarding, chat, `/vary` comparison, `/skills`, `/settings`.
- **The backend is fake.** `DemoAgent` and `DemoAccount` in `internal/backend/backend.go` stand in for Working's API. Nothing talks to a real server yet.
- `go vet` is clean and `go test ./...` passes (end-to-end tests drive the real program in a virtual terminal).
- Checked by eye in a real Windows Terminal: splash and sign-in. Checked as plain-text renders at 120×40 and 80×24: every screen.

## Setting up on a new machine

1. Install Go 1.24 or newer. On Windows: `winget install GoLang.Go`, then open a **new** terminal so `go` is on PATH. (In Git Bash the PATH may not refresh; use `export PATH="/c/Program Files/Go/bin:$PATH"`.)
2. Clone the repo and `cd` into it.
3. `go mod download`
4. `go test ./...` should pass in about 15 seconds.
5. `go run .`, or build with `go build -o working.exe .` (the `.exe` is git-ignored).

Run it in a real terminal (Windows Terminal, iTerm, etc.), not a non-interactive shell. It needs a TTY.

**Demo logins:** any email plus a password of 8+ characters signs in as an existing account with sample skills at generation 042. A password under 8 characters shows the "Incorrect email or password" error. "Sign up" creates a new account and goes through onboarding. `-reset` deletes the local config to start over; `-no-anim` turns off animations.

Local state lives in `<os.UserConfigDir()>/working/config.json` (on Windows, `%AppData%\working\config.json`).

## Code map

```
main.go                     flags (-reset, -no-anim, -version), loads config, detects dark/light, starts App
internal/brand/
  brand.go                  palette (Dark/Light), Apply(theme), text helpers, Mark(), Wordmark()
  logo.go                   the logo as polygons; half-block and quadrant-block renderers; LogoFX animation
  motion.go                 EaseOut, color Lerp, Hash (deterministic noise), Scramble, Shimmer, Fade, Shake, Pulse, spinners
internal/config/config.go   Config (session, prefs, skills, history), Load/Save (atomic, 0600), SampleSkills, StatusFor
internal/backend/backend.go Agent + Account interfaces, Request/Event/Session/DeviceCode, Topic(), Demo implementations
internal/ui/
  app.go                    router: screen interface, env (shared state), goTo(), 30fps frame loop
  components.go             titledBox, field, buttons, link, divider, keyHint, toggleView, segmented, meter, toast
  splash.go                 animated intro, then routes to auth / onboarding / chat
  auth.go                   sign in, sign up, reset, device-code (Google) flow, brand panel on wide terminals
  onboard.go                3 steps: work areas, evolution rate, "You're set"
  chat.go                   inline chat, streaming, Keep/Vary/Reject bar, /vary compare, evolve() demo logic
  commands.go               slash commands and /help text
  settings.go               sectioned settings; rows are toggle / choice / action / info
  skills.go                 skills table, detail box, on/off, forget
  app_test.go               end-to-end tests (teatest)
  snapshot_test.go          writes plain-text renders of every screen (opt-in, see Testing)
```

## How it works

### Screens and routing (`internal/ui/app.go`)
- Every screen implements `Enter() tea.Cmd`, `Update(tea.Msg) tea.Cmd`, `View() string`, `Animating() bool`.
- Screens share one `*env`: config, backend clients, terminal size, detected background.
- **Navigation is synchronous.** A screen calls `m.e.navTo(id)`, which sets `env.pending`. `App.Update` switches screens right after the current `Update` returns. It used to be an async message, which let keystrokes typed right after a switch land on the old screen; the e2e test caught that. Keep it synchronous.
- **Splash, auth, onboarding, settings and skills use the alternate screen** (full screen). **Chat is inline**, so replies print into normal terminal scrollback with `tea.Println`, like Claude Code. `goTo` enters or exits the alt screen as needed. `tea.Println` output is dropped while in the alt screen, so don't print from chat right before navigating away (that's why `/logout` just navigates).
- The chat model is kept between visits so history and state survive a trip to settings. It's dropped on sign-out (`goTo(scrAuth)`).

### Animation
- One 30fps loop (`frameMsg`) owned by `App`. It runs only while the current screen's `Animating()` returns true, so idle screens cost nothing.
- Animations are computed from `time.Since(start)` in `View()`, not stored as state. `brand.Hash` gives deterministic noise per pixel or frame.
- Every animation respects `cfg.Animations` (`env.motion()`). The reduced-motion path is covered by `TestSignUpAndOnboarding`.
- What's animated: splash (logo assembles from dying noise pixels, shine sweep, wordmark scramble, counter), auth (form slide-in, error shake, success fill, device-code tiles, brand panel shine and step cycle), onboarding (progress fill, slide, shake), chat spinner (pulsing `#`, the words Varying / Comparing / Selecting / Evolving scrambling in with a shimmer), `/vary` (the losing card fades and collapses), settings (toggle knob slide, toast fade), skills (confidence bars fill, staggered by row).

### Brand (`internal/brand`)
- Colors are taken from useworking.app's CSS: page `#F8F6F0`, ink `#161616`, blue `#3B6EF5`, deep blue `#1F3FB0`, sky `#A9C5FF`, pale `#DBE6FF`, warm greys `#8C8880` / `#6B6B70`. `Dark` and `Light` palettes map these onto terminal backgrounds. Sage and rust are success and error accents taken from the site's photography.
- Use `brand.P()` at render time, never cached colors, so a theme change in settings applies immediately. `brand.Apply(theme, detectedDark)` sets the palette.
- **The logo** (`#`-like mark: two slanted bars and six wedges) was traced from `useworking.app/media/working-mark-black.webp` into polygons on a 64×64 grid (`markPolys`). It's rasterised with supersampling:
  - `LogoAnimated(size, fx)` / `Logo(size)` use half blocks (▀▄█). Use these for big sizes (24+).
  - `LogoSmall(cols)` uses quadrant blocks (▖▗▘▝…), which keep the slanted bars crisp at small sizes (16 columns is used in the chat banner and onboarding).
- Site fonts (Libre Baskerville, Satoshi, DM Sans) can't be used in a terminal. Bold and italic stand in.

### Backend contract (`internal/backend`)
- `Agent.Stream(ctx, Request) <-chan Event`: send text chunks, close the channel when done, put errors in `Event.Err`, and stop when `ctx` is cancelled (Esc interrupts).
- `Request.Variant`: 0 is the normal reply; 1 and 2 are the two alternatives `/vary` shows ("Answer first" and "Context first").
- `Account`: `SignIn`, `SignUp`, `ResetPassword`, `StartDeviceLogin` + `PollDeviceLogin` (browser sign-in such as Google). `Session.New` tells the UI to run onboarding.
- Chat ignores stale stream messages by comparing the channel each message came from (`chunkMsg.ch`) against the current one.

### Evolution logic (demo)
`chatModel.evolve` in `chat.go` is local stand-in logic: Keep and Reject nudge "Lead with the answer"; a `/vary` pick strengthens the winner's skill (creating it if needed) and weakens the loser's. Each event advances `cfg.Generation`. `config.StatusFor` maps confidence to retained / trial / candidate. **In production this belongs on the server**; the client should just send feedback events.

## Testing

- `go test ./...` runs everything.
- `internal/ui/app_test.go` uses `teatest` to run the real program at 120×40 and send keystrokes. It walks sign-in (bad then good password) → chat → Keep → `/vary` → settings toggle → skills toggle, then sign-up → onboarding with animations off. It asserts on the saved config at the end. Tests use `config.Default()`, which has no file path, so nothing touches disk.
- **Layout review without a terminal:**
  `WORKING_SNAPSHOTS=/path/out.txt go test ./internal/ui -run TestSnapshots`
  writes ANSI-stripped renders of every screen at 120×40 and 80×24. Use it after any layout change.

## Gotchas

- The Go module is named `mycli` (from the first scaffold). Renaming it means updating every import.
- Bubble Tea, Lip Gloss and Bubbles v1 are marked deprecated in favour of v2 (`charm.land/bubbletea/v2`). v1 works fine. Upgrading is optional and touches every file (key messages, colors, renderer).
- Avoid nested styled strings inside a lipgloss style that has a background: the inner reset cuts off the background. Pass plain text (e.g. `brand.SpinnerFrame`, not `brand.Spinner`) into `statusButton`.
- `View()` must never be taller than the terminal in inline mode. Chat trims the live stream (`liveTail`) and the `/vary` cards to fit.
- On Windows, calling `python` in Git Bash can hit the Microsoft Store stub and hang. Use `perl` or `sed` for scripted edits.
- `lipgloss.HasDarkBackground()` must run before `tea.NewProgram` starts (it queries the terminal), which is why `main.go` calls it first.

## What's next

1. **Connect Working's real API.** Implement `backend.Agent` and `backend.Account` against the real endpoints and swap them into `main.go`. The owner still needs to provide the login, signup, reset, device-login and streaming endpoints, plus the auth scheme.
2. **Move the session token to the OS keychain** (e.g. `github.com/zalando/go-keyring`). It currently sits in `config.json` with 0600 permissions.
3. **Real device-login URL.** The demo points at `https://useworking.app/login`, which doesn't actually confirm codes.
4. **Move skill evolution server-side.** Send keep/reject/selection events and read back skills and generation.
5. Optional: upgrade to Bubble Tea v2; add release builds for macOS, Windows and Linux (e.g. GoReleaser), since the site already offers macOS and Windows downloads.
