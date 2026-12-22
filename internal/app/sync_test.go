package app

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/avitaltamir/vibecommander/internal/git"
)

func syncDeck(t *testing.T, key rune, plan git.SyncPlan, err error) Model {
	t.Helper()
	m, cmd := press(t, remotesDeck(t, 120, 40), tea.KeyPressMsg{Code: key})
	require.True(t, m.sync.show)
	require.NotNil(t, cmd)
	plan.Branch, plan.Remote = "main", "origin"
	if plan.Target == "" {
		plan.Target = "main"
	}
	nm, _ := m.Update(syncPlanMsg{seq: m.sync.seq, plan: plan, err: err})
	return nm.(Model)
}

func TestSyncPreviewThenRun(t *testing.T) {
	commits := []git.Commit{{Short: "abc1234", Subject: "fix login", Time: time.Now()}}
	for _, c := range []struct {
		key     rune
		plan    git.SyncPlan
		preview string
		button  string
		done    string
	}{
		{tea.KeyF8, git.SyncPlan{Behind: 1, Commits: commits}, "1 commit from origin/main will be added to main.", "Pull 1 commit", "Done. main now has 1 commit"},
		{tea.KeyF9, git.SyncPlan{Ahead: 1, Commits: commits}, "1 commit will be sent to origin/main.", "Push 1 commit", "Done. 1 commit sent to origin/main."},
	} {
		m := syncDeck(t, c.key, c.plan, nil)
		screen := ansi.Strip(screenOf(m))
		for _, want := range []string{c.preview, "abc1234 fix login", "Nothing has changed yet", "[ FILES ]", c.button} {
			assert.Contains(t, screen, want)
		}
		assert.NotContains(t, screen, "Done")

		x, y := findCell(t, screenOf(m), c.button)
		run := clickAt(m, x, y)
		assert.Equal(t, syncRunning, run.sync.phase)
		assert.NotContains(t, ansi.Strip(screenOf(run)), "Done", "no success before the real result")
		again, cmd := press(t, run, tea.KeyPressMsg{Code: tea.KeyEnter})
		assert.Nil(t, cmd, "Enter twice runs it once")

		// The panel can be closed meanwhile; the key shows it again.
		hidden, _ := press(t, again, tea.KeyPressMsg{Code: tea.KeyEscape})
		assert.False(t, hidden.sync.show)
		back, _ := press(t, hidden, tea.KeyPressMsg{Code: c.key})
		assert.Equal(t, syncRunning, back.sync.phase)
		assert.Equal(t, run.sync.seq, back.sync.seq)

		nm, _ := back.Update(syncDoneMsg{seq: back.sync.seq})
		assert.Contains(t, ansi.Strip(screenOf(nm.(Model))), c.done)
		nm, _ = back.Update(syncDoneMsg{seq: back.sync.seq, err: errors.New("exit status 1")})
		screen = ansi.Strip(screenOf(nm.(Model)))
		assert.Contains(t, screen, "failed")
		assert.NotContains(t, screen, "Done")
		assert.NotContains(t, screen, "exit status")
	}
}

func TestSyncStopsWhenItIsNotSafe(t *testing.T) {
	for want, m := range map[string]Model{
		"have both moved on":    syncDeck(t, tea.KeyF8, git.SyncPlan{Ahead: 1, Behind: 2}, nil),
		"haven't committed yet": syncDeck(t, tea.KeyF8, git.SyncPlan{Behind: 1, Overlap: []string{"a.txt"}}, nil),
		"Nothing to pull.":      syncDeck(t, tea.KeyF8, git.SyncPlan{}, nil),
		"both moved on":         syncDeck(t, tea.KeyF9, git.SyncPlan{Ahead: 1, Behind: 2}, nil),
		"F8 pulls them":         syncDeck(t, tea.KeyF9, git.SyncPlan{Behind: 2}, nil),
		"Nothing to push.":      syncDeck(t, tea.KeyF9, git.SyncPlan{}, nil),
		"Couldn't reach":        syncDeck(t, tea.KeyF9, git.SyncPlan{}, git.ErrOffline),
	} {
		assert.Contains(t, ansi.Strip(screenOf(m)), want)
		after, cmd := press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
		assert.Nil(t, cmd, want)
		assert.Equal(t, m.sync.phase, after.sync.phase, want)
	}
	m := syncDeck(t, tea.KeyF9, git.SyncPlan{New: true, Target: "idea"}, nil)
	assert.Contains(t, ansi.Strip(screenOf(m)), "origin/idea will be created as a new branch")
	assert.True(t, m.syncReady())
}

func TestSyncButtonsOnlyWhenUseful(t *testing.T) {
	m := remotesDeck(t, 200, 40)
	bar := func(m Model) string { return ansi.Strip(m.renderStatusBar()) }
	assert.Contains(t, bar(m), "F8  Pull")
	assert.NotContains(t, bar(m), "F9", "nothing to push")
	m.gitStatus.Ahead = 2
	assert.Contains(t, bar(m), "F9  Push")
	m.gitStatus.Branch = "new-idea"
	assert.NotContains(t, bar(m), "F8", "a branch that isn't on the remote has nothing to pull")
	assert.Contains(t, bar(m), "F9  Push")
	m.remotes = git.Remotes{}
	assert.NotContains(t, bar(m), "F9")
}
