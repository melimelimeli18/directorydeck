package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/avitaltamir/vibecommander/internal/git"
)

func sampleLog() git.Log {
	c := func(hash, subject string, refs ...string) *git.Commit {
		return &git.Commit{Hash: hash, Short: hash, Author: "Ada", Time: time.Now().Add(-2 * time.Hour), Subject: subject, Refs: refs}
	}
	return git.Log{Count: 3, Lines: []git.GraphLine{
		{Graph: "*", Commit: c("aaa", "merge feature", "HEAD -> main", "origin/main")},
		{Graph: "|\\"},
		{Graph: "| *", Commit: c("bbb", "add login page")},
		{Graph: "|/"},
		{Graph: "*", Commit: c("ccc", "first commit", "tag: v1")},
	}}
}

func press(t *testing.T, m Model, k tea.KeyPressMsg) (Model, tea.Cmd) {
	t.Helper()
	nm, cmd := m.Update(k)
	return nm.(Model), cmd
}

func historyDeck(t *testing.T, w, h int) Model {
	t.Helper()
	m := readyDeck(t, w, h)
	m.isGitRepo = true
	m, cmd := press(t, m, tea.KeyPressMsg{Code: tea.KeyF6})
	require.True(t, m.history.show)
	require.NotNil(t, cmd, "opening loads the history")
	nm, _ := m.Update(historyLoadedMsg{seq: m.history.seq, log: sampleLog()})
	return nm.(Model)
}

func TestHistoryShowsMessages(t *testing.T) {
	screen := ansi.Strip(historyDeck(t, 120, 40).renderHistory())
	for _, want := range []string{
		"● (*main, origin/main) merge feature", "│ ● add login page", "● (v1) first commit",
		"Ada", "2h ago", "3 commits",
	} {
		assert.Contains(t, screen, want)
	}
}

func TestHistoryStates(t *testing.T) {
	m := readyDeck(t, 120, 40)
	m.isGitRepo = true
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF6})
	assert.Contains(t, ansi.Strip(m.renderHistory()), "Loading…")

	nm, _ := m.Update(historyLoadedMsg{seq: m.history.seq})
	assert.Contains(t, ansi.Strip(nm.(Model).renderHistory()), "No commits yet.")

	nm, _ = m.Update(historyLoadedMsg{seq: m.history.seq, err: errors.New("exit status 128")})
	screen := ansi.Strip(nm.(Model).renderHistory())
	assert.Contains(t, screen, "Couldn't read the commit history.")
	assert.NotContains(t, screen, "128", "raw errors stay off screen")
	assert.NotContains(t, screen, "No commits yet")

	nm, _ = m.Update(historyLoadedMsg{seq: m.history.seq - 1, log: sampleLog()})
	assert.True(t, nm.(Model).history.loading, "stale results are dropped")
}

func TestHistoryKeys(t *testing.T) {
	m := historyDeck(t, 120, 40)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, 2, m.history.sel, "connector lines are skipped")

	m, cmd := press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	require.NotNil(t, m.history.commit)
	assert.Contains(t, ansi.Strip(m.renderHistory()), "Loading commit…")

	nm, _ := m.Update(historyDetailMsg{hash: "aaa", detail: git.CommitDetail{Message: "wrong"}})
	assert.True(t, nm.(Model).history.detailLoading, "another commit's result is dropped")

	nm, _ = m.Update(historyDetailMsg{hash: "bbb", detail: git.CommitDetail{
		Hash: "bbb", Author: "Ada", Message: "add login page\n\nWhy it was needed.",
		Changes: []string{" login.go | 1 +", "", "diff --git a/login.go b/login.go", "@@ -0,0 +1 @@", "+package login"},
	}})
	m = nm.(Model)
	screen := ansi.Strip(m.renderHistory())
	for _, want := range []string{"‹ Back", "Why it was needed.", "login.go | 1 +", "+package login"} {
		assert.Contains(t, screen, want)
	}

	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.True(t, m.history.show, "Esc goes back to the list first")
	assert.Nil(t, m.history.commit)
	assert.Equal(t, 2, m.history.sel)

	closed, _ := press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, closed.history.show)

	quit, _ := press(t, m, tea.KeyPressMsg{Code: tea.KeyF10})
	assert.False(t, quit.history.show)
	assert.True(t, quit.showQuit, "F10 still asks to quit")
}

func TestHistoryMouse(t *testing.T) {
	m := historyDeck(t, 120, 40)
	click := func(m Model, x, y int) Model {
		nm, _ := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		return nm.(Model)
	}
	x, y := findCell(t, m.renderHistory(), "add login page")
	open := click(m, x, y)
	require.NotNil(t, open.history.commit)
	assert.Equal(t, "bbb", open.history.commit.Hash)

	x, y = findCell(t, open.renderHistory(), "Back")
	back := click(open, x, y)
	assert.True(t, back.history.show)
	assert.Nil(t, back.history.commit)

	assert.False(t, click(m, 0, 0).history.show, "a click outside closes")
}

func TestHistoryScrolls(t *testing.T) {
	m := historyDeck(t, 100, 20)
	var log git.Log
	for i := range 100 {
		log.Lines = append(log.Lines, git.GraphLine{Graph: "*", Commit: &git.Commit{Hash: fmt.Sprint(i), Subject: fmt.Sprintf("commit-%d.", i)}})
	}
	log.Count = 100
	nm, _ := m.Update(historyLoadedMsg{seq: m.history.seq, log: log})
	m, _ = press(t, nm.(Model), tea.KeyPressMsg{Code: tea.KeyEnd})
	assert.Contains(t, ansi.Strip(m.renderHistory()), "commit-99.")

	nm, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	assert.NotContains(t, ansi.Strip(nm.(Model).renderHistory()), "commit-99.")
}

func TestHistoryFitsNarrowTerminals(t *testing.T) {
	for _, w := range []int{160, 100, 60, 40, 32} {
		m := historyDeck(t, w, 24)
		m.history.log.Lines[0].Commit.Subject = strings.Repeat("panjang 漢字 ", 40)
		lines := strings.Split(m.renderHistory(), "\n")
		assert.Len(t, lines, 24, "width %d", w)
		for _, l := range lines {
			assert.LessOrEqual(t, ansi.StringWidth(l), w, "width %d", w)
		}
	}
}

func TestHistoryIsDiscoverable(t *testing.T) {
	m := readyDeck(t, 160, 40)
	m.isGitRepo = true
	assert.Contains(t, ids(m.deckBarCommands()), "history")
	assert.Contains(t, ansi.Strip(m.renderDeckHelp()), "F6")

	p := openPaletteModel(t)
	p.isGitRepo = true
	p = typeText(t, p, "riwayat")
	require.NotEmpty(t, p.paletteMatches())
	assert.Equal(t, "history", p.paletteMatches()[0].id)

	m.isGitRepo = false
	assert.NotContains(t, ids(m.deckBarCommands()), "history")
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyF6})
	assert.False(t, m.history.show)

	vc := New()
	vc.isGitRepo = true
	vc, _ = press(t, vc, tea.KeyPressMsg{Code: tea.KeyF6})
	assert.False(t, vc.history.show, "vc has no history panel")
}
