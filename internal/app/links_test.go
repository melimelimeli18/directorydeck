package app

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/avitaltamir/vibecommander/internal/git"
)

func TestUseLinkReportsWhatHappened(t *testing.T) {
	oldOpen, oldCopy := openInBrowser, copyToClipboard
	t.Cleanup(func() { openInBrowser, copyToClipboard = oldOpen, oldCopy })
	var opened, copied string
	openInBrowser = func(s string) error { opened = s; return nil }
	copyToClipboard = func(s string) error { copied = s; return nil }

	link := func() (string, error) { return "https://github.com/a/b", nil }
	say := func(open bool, get func() (string, error)) string {
		return useLink(open, "none", get)().(sideNoticeMsg).text
	}
	assert.Equal(t, "Opening in your browser…", say(true, link))
	assert.Equal(t, "https://github.com/a/b", opened)
	assert.Equal(t, "Link copied.", say(false, link))
	assert.Equal(t, "https://github.com/a/b", copied)
	assert.Equal(t, "none", say(true, func() (string, error) { return "", nil }))
	assert.Contains(t, say(true, func() (string, error) { return "", errors.New("exit 128") }), "Couldn't look up")

	copyToClipboard = func(string) error { return errors.New("no clipboard") }
	assert.Equal(t, "Couldn't copy the link.", say(false, link))
	assert.Error(t, startBrowser("file:///c:/windows/notepad.exe"), "only web links are opened")
}

func TestHistoryShowsWhatIsPushed(t *testing.T) {
	m := historyDeck(t, 120, 40)
	log := sampleLog()
	log.HasRemote, log.Unpushed = true, 1
	log.Lines[0].Commit.Unpushed = true
	nm, _ := m.Update(historyLoadedMsg{seq: m.history.seq, log: log})
	m = nm.(Model)
	screen := ansi.Strip(screenOf(m))
	assert.Contains(t, screen, "3 commits · ↑ 1 not pushed")
	assert.Contains(t, screen, "● ↑ (*main, origin/main) merge feature")

	// An unpushed commit says why it has no link.
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	nm, _ = m.Update(historyDetailMsg{hash: "aaa", detail: git.CommitDetail{Hash: "aaa", Message: "x"}})
	assert.Contains(t, ansi.Strip(screenOf(nm.(Model))), "No link yet: this commit isn't pushed.")

	// A pushed commit shows the link and buttons that can be clicked.
	nm, _ = m.Update(historyDetailMsg{hash: "aaa", detail: git.CommitDetail{Hash: "aaa", Message: "x"}, link: "https://github.com/a/b/commit/aaa"})
	m = nm.(Model)
	screen = ansi.Strip(screenOf(m))
	assert.Contains(t, screen, "https://github.com/a/b/commit/aaa")
	x, y := findCell(t, screenOf(m), "Copy link")
	_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	require.NotNil(t, cmd, "the button does something")

	nm, _ = m.Update(sideNoticeMsg{"Link copied."})
	m = nm.(Model)
	assert.Contains(t, ansi.Strip(screenOf(m)), "Link copied.")
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	assert.NotContains(t, ansi.Strip(screenOf(m)), "Link copied.")
}
