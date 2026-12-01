package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mycli/internal/backend"
	"mycli/internal/config"
	"mycli/internal/ui"
)

func main() {
	reset := flag.Bool("reset", false, "sign out and delete local settings, then start fresh")
	noAnim := flag.Bool("no-anim", false, "turn off animations for this run")
	version := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *version {
		fmt.Println("working", ui.Version)
		return
	}
	if *reset {
		if err := config.Reset(); err != nil {
			fmt.Fprintln(os.Stderr, "reset:", err)
			os.Exit(1)
		}
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning: couldn't read settings, using defaults:", err)
	}
	if *noAnim {
		cfg.Animations = false
	}

	// Detect the terminal background before Bubble Tea takes over stdin.
	dark := lipgloss.HasDarkBackground()

	// Swap the Demo types for real clients of Working's API.
	app := ui.NewApp(cfg, backend.DemoAgent{}, backend.DemoAccount{}, dark)

	if _, err := tea.NewProgram(app).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
