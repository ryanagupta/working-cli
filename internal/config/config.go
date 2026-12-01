// Package config persists the signed-in session, preferences and skills
// to <user config dir>/working/config.json.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Session struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Token string `json:"token"`
}

// Skill is a behaviour variation that has survived selection.
type Skill struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Area       string    `json:"area"`
	Desc       string    `json:"desc"`
	Version    int       `json:"version"`
	Confidence float64   `json:"confidence"`
	Status     string    `json:"status"` // retained | trial | candidate
	Enabled    bool      `json:"enabled"`
	History    []string  `json:"history"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type Config struct {
	Session        *Session `json:"session,omitempty"`
	Onboarded      bool     `json:"onboarded"`
	WorkAreas      []string `json:"work_areas"`
	Model          string   `json:"model"`
	EvolutionRate  string   `json:"evolution_rate"`
	AutoRetain     bool     `json:"auto_retain"`
	ShowVariations bool     `json:"show_variations"`
	Theme          string   `json:"theme"`
	Animations     bool     `json:"animations"`
	ShowGeneration bool     `json:"show_generation"`
	ShareFeedback  bool     `json:"share_feedback"`
	KeepHistory    bool     `json:"keep_history"`
	Generation     int      `json:"generation"`
	Skills         []Skill  `json:"skills"`
	History        []string `json:"history,omitempty"`

	path string
}

func Default() *Config {
	return &Config{
		Model:          "Auto",
		EvolutionRate:  "Balanced",
		AutoRetain:     true,
		ShowVariations: true,
		Theme:          "auto",
		Animations:     true,
		ShowGeneration: true,
		ShareFeedback:  true,
		KeepHistory:    true,
	}
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "working", "config.json"), nil
}

// Load reads the config file, falling back to defaults for anything missing.
func Load() (*Config, error) {
	c := Default()
	p, err := Path()
	if err != nil {
		return c, err
	}
	c.path = p
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, c); err != nil {
		return c, err
	}
	return c, nil
}

// Save writes the config atomically with owner-only permissions.
func (c *Config) Save() error {
	if c.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

func (c *Config) File() string { return c.path }

// Reset deletes the config file.
func Reset() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Retained counts enabled, retained skills.
func (c *Config) Retained() int {
	n := 0
	for _, s := range c.Skills {
		if s.Enabled && s.Status == "retained" {
			n++
		}
	}
	return n
}

// Slug turns a skill name into an ID.
func Slug(s string) string {
	return strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return '-'
	}, s), "-")
}

// StatusFor maps confidence to a lifecycle stage.
func StatusFor(conf float64, autoRetain bool) string {
	switch {
	case conf >= 0.7 && autoRetain:
		return "retained"
	case conf >= 0.4:
		return "trial"
	default:
		return "candidate"
	}
}

// SampleSkills is demo data for an existing account.
func SampleSkills(now time.Time) []Skill {
	return []Skill{
		{ID: "lead-with-the-answer", Name: "Lead with the answer", Area: "Writing in your voice",
			Desc: "Put the recommendation in the first line, then the reasoning.", Version: 3, Confidence: 0.82,
			Status: "retained", Enabled: true, UpdatedAt: now.Add(-50 * time.Hour),
			History: []string{"Summary at the end", "Recommendation in bold up top", "One-line answer, then reasons"}},
		{ID: "deep-work-in-the-mornings", Name: "Deep work in the mornings", Area: "Planning your week",
			Desc: "Schedule focus blocks before noon and push admin to late afternoon.", Version: 4, Confidence: 0.9,
			Status: "retained", Enabled: true, UpdatedAt: now.Add(-6 * 24 * time.Hour),
			History: []string{"Even split", "Focus first thing", "Focus before noon", "Admin after 15:30"}},
		{ID: "shorter-status-updates", Name: "Shorter status updates", Area: "Email and messages",
			Desc: "Keep status replies under five sentences with no greeting padding.", Version: 2, Confidence: 0.64,
			Status: "trial", Enabled: true, UpdatedAt: now.Add(-20 * time.Hour),
			History: []string{"Full paragraphs", "Five sentences or fewer"}},
		{ID: "cite-sources-inline", Name: "Cite sources inline", Area: "Research and reading",
			Desc: "Name the source in the sentence it supports instead of listing sources at the end.", Version: 1,
			Confidence: 0.41, Status: "trial", Enabled: true, UpdatedAt: now.Add(-3 * time.Hour),
			History: []string{"Inline citations"}},
		{ID: "tables-for-data-summaries", Name: "Tables for data summaries", Area: "Code and data",
			Desc: "Summarise query results as a table before any commentary.", Version: 1, Confidence: 0.33,
			Status: "candidate", Enabled: true, UpdatedAt: now.Add(-1 * time.Hour),
			History: []string{"Table first"}},
	}
}
