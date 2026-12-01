package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"mycli/internal/brand"
)

type command struct {
	name string
	desc string
}

// Add new slash commands here, then handle them in runCommand.
var commands = []command{
	{"/vary", "Compare two variations of the last reply"},
	{"/skills", "See what has survived, turn skills on or off"},
	{"/settings", "Account, agent, appearance and privacy"},
	{"/help", "Show commands and keyboard shortcuts"},
	{"/clear", "Clear the screen"},
	{"/logout", "Sign out of Working"},
	{"/exit", "Exit Working"},
}

func filterCommands(prefix string) []command {
	var out []command
	for _, c := range commands {
		if strings.HasPrefix(c.name, prefix) {
			out = append(out, c)
		}
	}
	return out
}

func (m *chatModel) runCommand(input string, echo tea.Cmd) tea.Cmd {
	fields := strings.Fields(input)
	name, args := fields[0], strings.TrimSpace(strings.TrimPrefix(input, fields[0]))
	switch name {
	case "/help":
		return tea.Sequence(echo, tea.Println(helpText()))
	case "/vary":
		prompt := m.lastPrompt
		if args != "" {
			prompt = args
		}
		return tea.Sequence(echo, m.startCompare(prompt))
	case "/skills":
		return m.e.navTo(scrSkills)
	case "/settings", "/config":
		return m.e.navTo(scrSettings)
	case "/clear":
		return tea.ClearScreen
	case "/logout":
		m.e.cfg.Session = nil
		m.e.save()
		return m.e.navTo(scrAuth)
	case "/exit", "/quit":
		return tea.Quit
	default:
		msg := brand.Rust(fmt.Sprintf("  ⎿ Unknown command %s. Type /help to see commands.", name))
		return tea.Sequence(echo, tea.Println(msg+"\n"))
	}
}

func helpText() string {
	var b strings.Builder
	b.WriteString(brand.Bold("Commands") + "\n")
	for _, c := range commands {
		fmt.Fprintf(&b, "  %s  %s\n", brand.Blue(fmt.Sprintf("%-10s", c.name)), brand.Muted(c.desc))
	}
	b.WriteString("\n" + brand.Bold("After a reply") + "\n")
	fmt.Fprintf(&b, "  %s  %s\n", brand.Blue(fmt.Sprintf("%-10s", "←→ enter")), brand.Muted("Keep, Vary or Reject it. Kept patterns survive; rejected ones die out."))
	b.WriteString("\n" + brand.Bold("Shortcuts") + "\n")
	for _, s := range [][2]string{
		{"enter", "Send message"},
		{"tab", "Complete a slash command"},
		{"↑ / ↓", "Browse history or command suggestions"},
		{"esc", "Interrupt a reply, or clear the input"},
		{"ctrl+c", "Clear input; press twice to exit"},
	} {
		fmt.Fprintf(&b, "  %s  %s\n", brand.Blue(fmt.Sprintf("%-10s", s[0])), brand.Muted(s[1]))
	}
	return b.String()
}
