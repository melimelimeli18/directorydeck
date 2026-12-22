package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/avitaltamir/vibecommander/internal/git"
	"github.com/avitaltamir/vibecommander/internal/github"
)

// remotesDeck is a deck in a clone of a fork.
func remotesDeck(t *testing.T, w, h int) Model {
	t.Helper()
	m := readyDeck(t, w, h)
	status := git.NewStatus()
	status.Branch = "main"
	nm, _ := m.Update(GitStatusMsg{Status: status, IsRepo: true, Remotes: git.Remotes{
		Names:     []string{"origin", "upstream"},
		URLs:      map[string]string{"origin": "https://github.com/me/app.git", "upstream": "git@github.com:them/app.git"},
		Upstreams: map[string]git.Upstream{"main": {Remote: "origin", Branch: "main"}},
	}})
	return nm.(Model)
}

func samplePRs() []github.PR {
	return []github.PR{
		{Number: 7, Title: "Add login", State: "OPEN", Review: "CHANGES_REQUESTED", URL: "https://github.com/me/app/pull/7",
			Head: "login", Base: "main", Updated: time.Now().Add(-2 * time.Hour),
			Checks: []github.Check{{Name: "build", State: github.CheckPassed}, {Name: "lint", State: github.CheckFailed}}},
		{Number: 6, Title: "Draft idea", State: "OPEN", IsDraft: true, URL: "https://github.com/me/app/pull/6",
			Checks: []github.Check{{Name: "build", State: github.CheckRunning}, {Name: "x", State: github.CheckSkipped}}},
		{Number: 5, Title: "First step", State: "MERGED", URL: "https://github.com/me/app/pull/5"},
	}
}

func prDeck(t *testing.T, w, h int) Model {
	t.Helper()
	m, cmd := press(t, remotesDeck(t, w, h), tea.KeyPressMsg{Code: tea.KeyF7})
	require.True(t, m.prs.show)
	require.NotNil(t, cmd)
	nm, _ := m.Update(prsLoadedMsg{seq: m.prs.seq, list: samplePRs()})
	return nm.(Model)
}

func TestPRListShowsProgress(t *testing.T) {
	m := prDeck(t, 120, 40)
	screen := ansi.Strip(screenOf(m))
	for _, want := range []string{
		"[ PULL REQUESTS ]", "[ FILES ]", "me/app · 3 open", "Add login", "2h ago",
		"Open · ✗ 1 of 2 checks failed · Changes requested",
		"Draft · ● 1 of 1 check running", "Merged · No checks",
	} {
		assert.Contains(t, screen, want)
	}
}

func TestPRStates(t *testing.T) {
	assert.False(t, onGitHub(readyDeck(t, 120, 40)), "no button without a GitHub remote")

	m, _ := press(t, remotesDeck(t, 120, 40), tea.KeyPressMsg{Code: tea.KeyF7})
	show := func(msg prsLoadedMsg) string {
		msg.seq = m.prs.seq
		nm, _ := m.Update(msg)
		return ansi.Strip(screenOf(nm.(Model)))
	}
	assert.Contains(t, ansi.Strip(screenOf(m)), "Loading…")
	assert.Contains(t, show(prsLoadedMsg{}), "No open pull requests.")
	assert.Contains(t, show(prsLoadedMsg{err: github.ErrNoCLI}), "GitHub CLI")
	assert.Contains(t, show(prsLoadedMsg{err: github.ErrAuth}), "not signed in")
	failed := show(prsLoadedMsg{err: errors.New("exit status 1")})
	assert.Contains(t, failed, "Couldn't read the pull requests.")
	assert.NotContains(t, failed, "exit status")
	assert.NotContains(t, failed, "0 open")
}

func TestPRSwitchAndFilter(t *testing.T) {
	m := prDeck(t, 120, 40)
	old := m.prs.seq
	m, cmd := press(t, m, tea.KeyPressMsg{Code: 's', Text: "s"})
	require.NotNil(t, cmd)
	assert.Equal(t, "github.com/them/app", m.prs.repo)
	assert.NotContains(t, ansi.Strip(screenOf(m)), "Add login", "the other repository's list is gone")
	nm, _ := m.Update(prsLoadedMsg{seq: old, list: samplePRs()})
	assert.Empty(t, nm.(Model).prs.list, "stale results are dropped")

	x, y := findCell(t, screenOf(m), "Show all")
	assert.True(t, clickAt(m, x, y).prs.all)
}

func TestPRDetail(t *testing.T) {
	m := prDeck(t, 120, 40)
	x, y := findCell(t, screenOf(m), "Draft idea")
	assert.Equal(t, 6, clickAt(m, x, y).prs.open.Number)
	assert.Equal(t, 6, clickAt(m, x, y+1).prs.open.Number, "both rows can be clicked")

	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, ansi.Strip(screenOf(m)), "Loading details…")
	d := github.Detail{PR: samplePRs()[0], Body: "Why.\r\n<!-- template\nhelp -->", ChangedFiles: 2, Additions: 10, Mergeable: "CONFLICTING"}
	nm, _ := m.Update(prDetailMsg{url: "https://github.com/them/app/pull/7", detail: d})
	assert.True(t, nm.(Model).prs.detailLoading, "same number in another repository is dropped")
	nm, _ = m.Update(prDetailMsg{url: m.prs.open.URL, detail: d})
	m = nm.(Model)
	screen := ansi.Strip(screenOf(m))
	for _, want := range []string{"login → main", "2 files changed, +10 −0", "Has conflicts with main", "✗ lint", "Why.", "Copy link"} {
		assert.Contains(t, screen, want)
	}
	assert.NotContains(t, screen, "template")

	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.True(t, m.prs.show)
	assert.Nil(t, m.prs.open)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, m.prs.show)
}

func TestPRPanelFits(t *testing.T) {
	for _, w := range []int{160, 100, 60, 45} {
		m := prDeck(t, w, 14)
		for range 3 {
			lines := strings.Split(m.renderRightPanel(), "\n")
			assert.Len(t, lines, m.layout.MainHeight)
			for i, l := range lines {
				assert.Equal(t, m.layout.RightWidth, ansi.StringWidth(l), "width %d row %d", w, i)
			}
			m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
		}
	}
}
