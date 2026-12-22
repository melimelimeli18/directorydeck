package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/avitaltamir/vibecommander/internal/components/content"
)

// screenOf is the whole screen without dialogs, put together like View does.
func screenOf(m Model) string {
	return lipgloss.JoinVertical(lipgloss.Left,
		lipgloss.JoinHorizontal(lipgloss.Top, m.renderLeftPanel(), m.renderRightPanel()),
		m.renderStatusBar())
}

func clickAt(m Model, x, y int) Model {
	nm, _ := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	return nm.(Model)
}

func TestSidePanelKeepsTheRestVisible(t *testing.T) {
	m := historyDeck(t, 120, 40)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF4})
	screen := ansi.Strip(screenOf(m))
	for _, want := range []string{"[ FILES ]", "[ GIT ]", "[ COMMIT HISTORY ]", "add login page", "F1"} {
		assert.Contains(t, screen, want)
	}
	assert.Equal(t, PanelGitPanel, m.focus, "F4 works while history is open")

	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF5})
	screen = ansi.Strip(screenOf(m))
	assert.Contains(t, screen, "[ SEARCH TEXT ]")
	assert.NotContains(t, screen, "[ COMMIT HISTORY ]", "one panel at a time")
	assert.Contains(t, screen, "[ FILES ]")
}

func TestSidePanelFocus(t *testing.T) {
	m := historyDeck(t, 120, 40)
	require.Equal(t, PanelContent, m.focus)
	sel := m.history.sel

	// F2 goes to the files; the arrows now move there, not in the history.
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF2})
	require.True(t, m.history.show)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, sel, m.history.sel)

	// F6 comes back to it, F6 again closes it.
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF6})
	assert.True(t, m.sidePanelFocused())
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF6})
	assert.False(t, m.history.show)
	assert.Equal(t, PanelFileTree, m.focus, "back to where it was opened from")

	// F3 shows the viewer.
	m = historyDeck(t, 120, 40)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF3})
	assert.False(t, m.sidePanelOpen())
	assert.Equal(t, PanelContent, m.focus)
	assert.Equal(t, PanelNone, m.fullscreen)
}

func TestSidePanelHelpClosesFirst(t *testing.T) {
	m := historyDeck(t, 120, 40)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF1})
	require.True(t, m.showHelp)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, m.showHelp)
	assert.True(t, m.history.show)
}

func TestSidePanelMouse(t *testing.T) {
	m := historyDeck(t, 120, 40)
	onFiles := clickAt(m, 5, 20)
	assert.Equal(t, PanelFileTree, onFiles.focus)
	assert.True(t, onFiles.history.show, "clicking the files keeps the history")

	x, y := findCell(t, screenOf(onFiles), "✕ Close")
	assert.False(t, clickAt(onFiles, x, y).history.show)

	// The hidden viewer gets no mouse events.
	nm, _ := m.Update(tea.MouseMotionMsg{X: 80, Y: 10, Button: tea.MouseLeft})
	assert.True(t, nm.(Model).history.show)
}

func TestOpeningAFileBringsTheViewerBack(t *testing.T) {
	m := historyDeck(t, 120, 40)
	nm, _ := m.Update(content.OpenFileMsg{Path: "deck.go"})
	assert.False(t, nm.(Model).sidePanelOpen())
}

func TestSidePanelLeavesFullscreen(t *testing.T) {
	m := readyDeck(t, 120, 40)
	for range 2 {
		m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF3})
	}
	require.Equal(t, PanelContent, m.fullscreen)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF5})
	assert.Equal(t, PanelNone, m.fullscreen)
	assert.True(t, m.showFind)
}

func TestSidePanelFits(t *testing.T) {
	for _, w := range []int{160, 100, 60, 45} {
		for _, key := range []rune{tea.KeyF5, tea.KeyF6} {
			m := readyDeck(t, w, 24)
			m.isGitRepo = true
			m, _ = press(t, m, tea.KeyPressMsg{Code: key})
			nm, _ := m.Update(historyLoadedMsg{seq: m.history.seq, log: sampleLog()})
			for i, l := range strings.Split(nm.(Model).renderRightPanel(), "\n") {
				assert.Equal(t, m.layout.RightWidth, ansi.StringWidth(l), "width %d row %d", w, i)
			}
		}
	}
}
