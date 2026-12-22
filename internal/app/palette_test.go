package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/avitaltamir/vibecommander/internal/git"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		nm, _ := m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		m = nm.(Model)
	}
	return m
}

func openPaletteModel(t *testing.T) Model {
	t.Helper()
	m := readyDeck(t, 120, 40)
	nm, _ := m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	m = nm.(Model)
	require.True(t, m.showPalette)
	return m
}

func ids(cmds []deckCommand) []string {
	out := make([]string, len(cmds))
	for i, c := range cmds {
		out[i] = c.id
	}
	return out
}

// findCell returns the screen position of the first occurrence of text.
func findCell(t *testing.T, screen, text string) (int, int) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(screen), "\n") {
		if i := strings.Index(line, text); i >= 0 {
			return ansi.StringWidth(line[:i]), y
		}
	}
	t.Fatalf("%q not on screen", text)
	return 0, 0
}

func TestPaletteOpenClose(t *testing.T) {
	m := openPaletteModel(t)
	nm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, nm.(Model).showPalette)

	t.Run("vc has no palette", func(t *testing.T) {
		v := New()
		nv, _ := v.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		nv, _ = nv.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
		assert.False(t, nv.(Model).showPalette)
	})

	t.Run("Ctrl+P goes to the terminal when it has focus", func(t *testing.T) {
		m := readyDeck(t, 120, 40)
		m.focus = PanelMiniBuffer
		nm, _ := m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
		assert.False(t, nm.(Model).showPalette)
	})
}

func TestPaletteMatching(t *testing.T) {
	cases := map[string]string{
		"quit":   "quit",
		"keluar": "quit", // Indonesian keyword
		"tema":   "theme",
		"help":   "help",
		"cari":   "find",
		"nama":   "search",
		"wider":  "wider",
	}
	for query, want := range cases {
		t.Run(query, func(t *testing.T) {
			m := typeText(t, openPaletteModel(t), query)
			matches := m.paletteMatches()
			require.NotEmpty(t, matches)
			assert.Equal(t, want, matches[0].id)
		})
	}

	t.Run("no match shows an honest empty state", func(t *testing.T) {
		m := typeText(t, openPaletteModel(t), "zzzz")
		assert.Empty(t, m.paletteMatches())
		assert.Contains(t, ansi.Strip(m.renderPalette()), "No command matches")
	})

	t.Run("commands that can't run are hidden", func(t *testing.T) {
		m := openPaletteModel(t)
		m.isGitRepo = false
		got := ids(m.paletteMatches())
		assert.NotContains(t, got, "git")
		assert.NotContains(t, got, "commit")
		assert.NotContains(t, got, "palette")
	})
}

func TestPaletteRun(t *testing.T) {
	t.Run("Enter runs the best match", func(t *testing.T) {
		m := typeText(t, openPaletteModel(t), "help")
		nm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		got := nm.(Model)
		assert.False(t, got.showPalette)
		assert.True(t, got.showHelp)
	})

	t.Run("arrow keys pick another match", func(t *testing.T) {
		m := openPaletteModel(t)
		nm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		m = nm.(Model)
		second := m.paletteMatches()[1].id
		nm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		assert.Equal(t, "files", second)
		assert.Equal(t, PanelFileTree, nm.(Model).focus)
	})

	t.Run("click a result runs it", func(t *testing.T) {
		m := typeText(t, openPaletteModel(t), "quit")
		x, y := findCell(t, m.renderPalette(), "Quit DirectoryDeck")
		nm, _ := m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
		got := nm.(Model)
		assert.False(t, got.showPalette)
		assert.True(t, got.showQuit)
	})

	t.Run("click outside closes it", func(t *testing.T) {
		m := openPaletteModel(t)
		nm, _ := m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
		assert.False(t, nm.(Model).showPalette)
	})
}

func TestDeckQuitDialogClicks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())

	open := func() Model {
		m := readyDeck(t, 120, 40)
		nm, _ := m.Update(tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl})
		return nm.(Model)
	}

	t.Run("click Quit quits", func(t *testing.T) {
		m := open()
		x, y := findCell(t, m.renderDeckQuitDialog(), "Enter")
		_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		require.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	})

	t.Run("click Stay closes the dialog", func(t *testing.T) {
		m := open()
		x, y := findCell(t, m.renderDeckQuitDialog(), "Stay")
		nm, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		assert.Nil(t, cmd)
		assert.False(t, nm.(Model).showQuit)
	})

	t.Run("click outside closes the dialog", func(t *testing.T) {
		m := open()
		nm, _ := m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
		assert.False(t, nm.(Model).showQuit)
	})
}

func TestDeckBarContextActions(t *testing.T) {
	m := readyDeck(t, 160, 40)
	m.isGitRepo = true

	m.focus = PanelContent
	assert.NotContains(t, ids(m.deckBarCommands()), "stage", "no Stage button in the viewer")

	m.focus = PanelFileTree
	assert.Contains(t, ids(m.deckBarCommands()), "stage")
	assert.NotContains(t, ids(m.deckBarCommands()), "commit", "no Commit button with nothing staged")

	m.gitPanel = m.gitPanel.SetGitStatus(&git.Status{
		Branch: "main",
		Files:  map[string]git.FileStatus{"a.go": {Path: "a.go", Staging: git.StatusAdded, Worktree: git.StatusUnmodified}},
	})
	require.Equal(t, 1, m.gitPanel.StagedCount())
	assert.Contains(t, ids(m.deckBarCommands()), "commit")

	nm, _ := m.runDeckCommand("commit")
	assert.True(t, nm.(Model).showCommitDialog, "Commit button opens the commit dialog")
}
