package app

import (
	"errors"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/avitaltamir/vibecommander/internal/git"
)

func readyDeck(t *testing.T, width, height int) Model {
	t.Helper()
	m := NewWithOptions(Options{Deck: true})
	nm, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return nm.(Model)
}

func TestNewKeepsVibeCommanderBehaviour(t *testing.T) {
	m := New()
	assert.False(t, m.deck)
	assert.True(t, m.keys.LaunchAI.Enabled(), "vc keeps the AI pane")
	assert.False(t, key.Matches(tea.KeyPressMsg{Code: tea.KeyF1}, m.keys.Help), "vc has no F-keys")
}

func TestDeckKeyMap(t *testing.T) {
	m := NewWithOptions(Options{Deck: true})

	assert.False(t, m.keys.LaunchAI.Enabled(), "dk has no AI pane")
	assert.False(t, m.keys.SelectAI.Enabled(), "dk has no AI pane")
	assert.False(t, m.restoreAI, "dk never restores an AI window")

	cases := []struct {
		code    rune
		binding key.Binding
	}{
		{tea.KeyF1, m.keys.Help},
		{tea.KeyF2, m.keys.FocusTree},
		{tea.KeyF3, m.keys.FocusContent},
		{tea.KeyF4, m.keys.ToggleGitPanel},
	}
	for _, c := range cases {
		assert.True(t, key.Matches(tea.KeyPressMsg{Code: c.code}, c.binding))
	}
	// Original keys still work.
	assert.True(t, key.Matches(tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl}, m.keys.Quit))
	assert.False(t, key.Matches(tea.KeyPressMsg{Code: tea.KeyF10}, m.keys.Quit), "Ctrl+Q replaced F10")
}

func TestDeckFKeys(t *testing.T) {
	t.Run("F1 toggles help", func(t *testing.T) {
		m := readyDeck(t, 120, 40)
		nm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
		assert.True(t, nm.(Model).showHelp)
		nm, _ = nm.Update(tea.KeyPressMsg{Code: tea.KeyF1})
		assert.False(t, nm.(Model).showHelp)
	})

	t.Run("F3 focuses the viewer", func(t *testing.T) {
		m := readyDeck(t, 120, 40)
		nm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyF3})
		assert.Equal(t, PanelContent, nm.(Model).focus)
	})

	t.Run("Ctrl+Q asks to quit, Ctrl+Q again quits", func(t *testing.T) {
		// Quitting saves state; keep it out of the real home folder.
		t.Setenv("HOME", t.TempDir())
		t.Setenv("USERPROFILE", t.TempDir())
		m := readyDeck(t, 120, 40)
		nm, _ := m.Update(tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl})
		require.True(t, nm.(Model).showQuit)
		_, cmd := nm.Update(tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl})
		require.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	})

	t.Run("Alt+A does not open an AI dialog", func(t *testing.T) {
		m := readyDeck(t, 120, 40)
		nm, _ := m.Update(tea.KeyPressMsg{Code: 'a', Mod: tea.ModAlt})
		assert.False(t, nm.(Model).showAIDialog)
	})
}

func TestDeckActionBar(t *testing.T) {
	t.Run("shows only actions that exist", func(t *testing.T) {
		m := readyDeck(t, 120, 40)
		m.isGitRepo = false
		bar := ansi.Strip(m.renderStatusBar())
		for _, want := range []string{"F1  Help", "F2  Files", "F3  View", "Ctrl+Q  Quit"} {
			assert.Contains(t, bar, want)
		}
		assert.NotContains(t, bar, "F4", "no Git action outside a git repo")

		m.isGitRepo = true
		assert.Contains(t, ansi.Strip(m.renderStatusBar()), "F4  Git")
	})

	t.Run("a tight bar keeps the History and Quit labels longest", func(t *testing.T) {
		m := readyDeck(t, 160, 40)
		m.isGitRepo = true
		assert.Contains(t, ansi.Strip(m.renderStatusBar()), "F6  Commit History")

		m = readyDeck(t, 80, 30)
		m.isGitRepo = true
		bar := ansi.Strip(m.renderStatusBar())
		assert.Contains(t, bar, "F6  Commit History")
		assert.Contains(t, bar, "^Q  Quit")
		assert.NotContains(t, bar, "View")
	})

	t.Run("fits the width", func(t *testing.T) {
		for _, w := range []int{120, 80, 50, 30} {
			m := readyDeck(t, w, 30)
			assert.LessOrEqual(t, ansi.StringWidth(m.renderStatusBar()), w, "width %d", w)
		}
	})

	t.Run("narrow terminals get key-only chips", func(t *testing.T) {
		m := readyDeck(t, 50, 30)
		bar := ansi.Strip(m.renderStatusBar())
		assert.Contains(t, bar, "F1")
		assert.NotContains(t, bar, "Help")
	})

	t.Run("very narrow terminals keep Help, Commands and Quit", func(t *testing.T) {
		m := readyDeck(t, 20, 30)
		got := ids(m.deckBarCommandsShown())
		assert.Equal(t, []string{"help", "palette", "quit"}, got)
	})

	t.Run("hitboxes match the rendered chips", func(t *testing.T) {
		for _, w := range []int{160, 120, 80, 40} {
			m := readyDeck(t, w, 40)
			bar := ansi.Strip(m.renderStatusBar())
			_, boxes := m.deckBarLayout(m.layout.TotalWidth - 2)
			require.NotEmpty(t, boxes)
			for _, b := range boxes {
				c, ok := m.deckCommand(b.id)
				require.True(t, ok)
				want := c.keyLabel
				if want == "" {
					want = c.short
				}
				chip := strings.Replace(bar[b.start:b.end], "^", "Ctrl+", 1) // tight bars shorten Ctrl+
				assert.True(t, strings.HasPrefix(chip, " "+want), "width %d: chip %q starts with %q", w, chip, want)
			}
		}
	})
}

func TestDeckActionBarClicks(t *testing.T) {
	click := func(m Model, x int) Model {
		nm, _ := m.Update(tea.MouseClickMsg{X: x, Y: m.height - 1, Button: tea.MouseLeft})
		return nm.(Model)
	}
	center := func(m Model, id string) int {
		_, boxes := m.deckBarLayout(m.layout.TotalWidth - 2)
		for _, b := range boxes {
			if b.id == id {
				return (b.start + b.end) / 2
			}
		}
		t.Fatalf("action %s not in bar", id)
		return 0
	}

	t.Run("click Help opens help", func(t *testing.T) {
		m := readyDeck(t, 120, 40)
		assert.True(t, click(m, center(m, "help")).showHelp)
	})

	t.Run("click View focuses the viewer", func(t *testing.T) {
		m := readyDeck(t, 120, 40)
		assert.Equal(t, PanelContent, click(m, center(m, "view")).focus)
	})

	t.Run("click Quit asks to quit", func(t *testing.T) {
		m := readyDeck(t, 120, 40)
		assert.True(t, click(m, center(m, "quit")).showQuit)
	})

	t.Run("click between chips does nothing", func(t *testing.T) {
		m := readyDeck(t, 120, 40)
		_, boxes := m.deckBarLayout(m.layout.TotalWidth - 2)
		after := click(m, boxes[0].end) // the gap after the first chip
		assert.False(t, after.showHelp)
		assert.Equal(t, m.focus, after.focus)
	})
}

// deckBarCommandsShown lists the commands that actually fit in the bar.
func (m Model) deckBarCommandsShown() []deckCommand {
	_, boxes := m.deckBarLayout(m.layout.TotalWidth - 2)
	var out []deckCommand
	for _, b := range boxes {
		c, _ := m.deckCommand(b.id)
		out = append(out, c)
	}
	return out
}

func TestDeckGitPanelEmptyState(t *testing.T) {
	open := func(m Model) string {
		m.isGitRepo = true
		nm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyF4})
		return ansi.Strip(nm.(Model).renderLeftPanel())
	}
	update := func(m Model, msg tea.Msg) Model {
		nm, _ := m.Update(msg)
		return nm.(Model)
	}

	t.Run("not read yet", func(t *testing.T) {
		assert.Contains(t, open(readyDeck(t, 160, 40)), "Reading changes…")
	})

	t.Run("clean repo says so", func(t *testing.T) {
		m := update(readyDeck(t, 160, 40), GitStatusMsg{Status: git.NewStatus(), IsRepo: true})
		assert.Contains(t, open(m), "No changes. Everything is")
	})

	t.Run("a failed read never claims the repo is clean", func(t *testing.T) {
		m := update(readyDeck(t, 160, 40), GitStatusMsg{Status: git.NewStatus(), IsRepo: true, Err: errors.New("timeout")})
		screen := open(m)
		assert.NotContains(t, screen, "No changes")
		assert.Contains(t, screen, "Couldn't read the changes")
	})

	t.Run("vc panel stays blank", func(t *testing.T) {
		m := New()
		nm, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
		m = update(nm.(Model), GitStatusMsg{Status: git.NewStatus(), IsRepo: true})
		m.gitPanelVisible = true
		assert.NotContains(t, ansi.Strip(m.renderLeftPanel()), "No changes")
	})
}

func TestDeckWordWrap(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	altZ := tea.KeyPressMsg{Code: 'z', Mod: tea.ModAlt}

	m := readyDeck(t, 120, 40)
	require.False(t, m.content.Wrap())
	nm, _ := m.Update(altZ)
	m = nm.(Model)
	assert.True(t, m.content.Wrap())

	m.saveState()
	assert.True(t, readyDeck(t, 120, 40).content.Wrap(), "remembered next time")

	nm, _ = m.Update(altZ)
	assert.False(t, nm.(Model).content.Wrap())

	assert.Contains(t, ansi.Strip(m.renderDeckHelp()), "Alt+Z")
	nm, _ = New().Update(altZ)
	assert.False(t, nm.(Model).content.Wrap(), "vc has no word wrap")
}
