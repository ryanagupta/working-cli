# Working CLI

The terminal client for [Working](https://useworking.app), an agent that evolves with you. Built in Go with Bubble Tea, Lip Gloss and Glamour.

## Run

```powershell
go run .
```

Build a binary: `go build -o working.exe .`

| Flag | Does |
|---|---|
| `-reset` | Sign out and delete local settings, then start fresh |
| `-no-anim` | Turn off animations for this run |
| `-version` | Print the version |

Settings are saved to `%AppData%\working\config.json` (Windows), `~/Library/Application Support/working/` (macOS) or `~/.config/working/` (Linux).

## Screens

| Screen | What it does |
|---|---|
| **Splash** | The mark assembles from stray "variation" pixels that die out, a highlight sweeps across it, the wordmark mutates into place and the generation counter climbs. Any key skips it. |
| **Sign in / sign up / reset** | Fields with labels in their borders, a password strength meter, a shake on errors, and a success fill. *Continue with Google* uses a device code you confirm in the browser. When the terminal is wide, a brand panel cycles through Vary → Compare → Select → Evolve. |
| **Onboarding** | Choose work areas and an evolution rate, with a sliding progress bar. |
| **Chat** | Streamed markdown replies. A spinner cycles through the four steps of the loop. After each reply you pick **Keep / Vary / Reject**. |
| **`/vary`** | Two variations stream side by side. You pick the survivor and the other one dies out. |
| **`/skills`** | Skills that survived, with confidence bars, version history, an on/off switch, and *forget*. |
| **`/settings`** | Account, Agent, Appearance (theme, animations), Privacy and About. Changes save as you make them. |

## Layout

| Path | What it holds |
|---|---|
| `main.go` | Flags, config loading, starts the app |
| `internal/brand/` | Palette from useworking.app, the logo traced into polygons (`logo.go`), motion helpers (`motion.go`) |
| `internal/backend/` | `Agent` and `Account` interfaces plus **Demo** implementations. **Connect your API here.** |
| `internal/config/` | Saved session, preferences, skills and history |
| `internal/ui/` | One file per screen, plus `app.go` (router and 30fps animation loop) and `components.go` |

## Connecting the real backend

The UI only talks to two interfaces in `internal/backend/backend.go`:

- `Agent.Stream(ctx, Request) <-chan Event`: stream reply text and close the channel when done. `Request.Variant` is 0 for the normal reply and 1 or 2 for the alternatives `/vary` compares.
- `Account`: `SignIn`, `SignUp`, `ResetPassword`, and `StartDeviceLogin` / `PollDeviceLogin` for browser sign-in.

Implement those against your API and pass your types to `ui.NewApp` in `main.go`.

**Demo behaviour to replace:**

- `DemoAccount` accepts any login with a password of 8+ characters, and gives existing accounts sample skills at generation 042.
- `DemoAgent` returns canned replies by topic.
- `chatModel.evolve` in `internal/ui/chat.go` adjusts skill confidence locally. In production, selection should happen on the server.
- The session token is stored in the config file with owner-only permissions. Move it to the OS keychain before shipping.

## Tests

```powershell
go test ./...
```

`internal/ui/app_test.go` runs the whole app in a virtual terminal: sign in, chat, keep, `/vary`, settings and skills, plus sign-up and onboarding. To write a plain-text render of every screen, set `WORKING_SNAPSHOTS` to a file path and run `go test ./internal/ui -run TestSnapshots`.
