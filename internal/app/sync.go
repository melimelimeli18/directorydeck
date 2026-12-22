package app

// Pull (F8) and push (F9), dk only.
//
// Both first ask the remote what is new and show the commits that would
// move. Only then can Enter, or a click, start the real thing. Pull never
// merges and push never forces: when that would be needed, the panel says so
// and changes nothing.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/avitaltamir/vibecommander/internal/git"
	"github.com/avitaltamir/vibecommander/internal/theme"
)

const (
	syncCheckTimeout = 60 * time.Second
	syncPushTimeout  = 10 * time.Minute // a pre-push hook may run tests
	syncFixedRows    = 3                // status, buttons and blank line above the content
)

type syncPhase int

const (
	syncChecking syncPhase = iota
	syncPreview
	syncRunning
	syncDone
	syncFailed
)

// syncState is everything the pull and push panel remembers.
type syncState struct {
	show  bool
	pull  bool // otherwise push
	seq   int  // increases with every check; stale results are dropped
	phase syncPhase
	plan  git.SyncPlan
	err   error
	top   int
}

type syncPlanMsg struct {
	seq  int
	plan git.SyncPlan
	err  error
}

type syncDoneMsg struct {
	seq int
	err error
}

func (m Model) branch() string {
	if m.gitStatus == nil || strings.HasPrefix(m.gitStatus.Branch, "(") {
		return ""
	}
	return m.gitStatus.Branch
}

func canPull(m Model) bool {
	_, follows := m.remotes.Upstreams[m.branch()]
	return m.isGitRepo && follows
}

func canPush(m Model) bool {
	return m.isGitRepo && m.branch() != "" && len(m.remotes.Names) > 0
}

// hasUnsent shows Push in the bar only when there may be something to send.
func hasUnsent(m Model) bool {
	up, follows := m.remotes.Upstreams[m.branch()]
	return canPush(m) && (!follows || up.Branch != m.branch() || m.gitStatus.Ahead > 0)
}

// toggleSync is F8 and F9: open the panel and check, go to it if it is open
// but not focused, or close it.
func (m Model) toggleSync(pull bool) (tea.Model, tea.Cmd) {
	s := &m.sync
	running := s.phase == syncRunning && s.seq > 0
	if s.show && (s.pull == pull || running) {
		if m.sidePanelFocused() {
			return m.leaveSidePanel()
		}
		return m.enterSidePanel()
	}
	m, focusCmd := m.enterSidePanel()
	m = m.hideSidePanel()
	m.sync.show = true
	if running {
		return m, focusCmd // one at a time: show the one that is busy
	}
	m.sync.pull = pull
	nm, cmd := m.checkSync()
	return nm, tea.Batch(focusCmd, cmd)
}

// checkSync asks the remote what is new.
func (m Model) checkSync() (tea.Model, tea.Cmd) {
	s := &m.sync
	s.seq++
	s.phase, s.err, s.plan, s.top = syncChecking, nil, git.SyncPlan{}, 0
	seq, pull, provider := s.seq, s.pull, m.gitProvider
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), syncCheckTimeout)
		defer cancel()
		check := provider.PlanPush
		if pull {
			check = provider.PlanPull
		}
		plan, err := check(ctx)
		return syncPlanMsg{seq: seq, plan: plan, err: err}
	}
}

func (m Model) applySyncPlan(msg syncPlanMsg) (tea.Model, tea.Cmd) {
	s := &m.sync
	if msg.seq != s.seq || s.phase != syncChecking {
		return m, nil
	}
	s.phase, s.plan, s.err = syncPreview, msg.plan, msg.err
	if msg.err != nil {
		s.phase = syncFailed
	}
	return m, m.refreshGitStatus() // the fetch may have changed ↑ and ↓
}

// syncReady reports whether the previewed pull or push can be started.
func (m Model) syncReady() bool {
	s := m.sync
	if s.phase != syncPreview {
		return false
	}
	if s.pull {
		return s.plan.CanPull()
	}
	return s.plan.CanPush()
}

// startSync does what the preview showed.
func (m Model) startSync() (tea.Model, tea.Cmd) {
	if !m.syncReady() {
		return m, nil
	}
	m.sync.phase = syncRunning
	seq, pull, plan, provider := m.sync.seq, m.sync.pull, m.sync.plan, m.gitProvider
	return m, func() tea.Msg {
		if pull {
			return syncDoneMsg{seq: seq, err: provider.Pull(plan)}
		}
		ctx, cancel := context.WithTimeout(context.Background(), syncPushTimeout)
		defer cancel()
		return syncDoneMsg{seq: seq, err: provider.Push(ctx, plan)}
	}
}

func (m Model) applySyncDone(msg syncDoneMsg) (tea.Model, tea.Cmd) {
	s := &m.sync
	if msg.seq != s.seq || s.phase != syncRunning {
		return m, nil
	}
	s.phase, s.err, s.top = syncDone, msg.err, 0
	if msg.err != nil {
		s.phase = syncFailed
	}
	return m, m.refreshGitStatus()
}

func (m Model) syncVerb() string {
	if m.sync.pull {
		return "Pull"
	}
	return "Push"
}

// syncButtons are the actions that make sense right now.
func (m Model) syncButtons() []sideButton {
	closeB := sideButton{key: tea.KeyPressMsg{Code: tea.KeyEscape}, keyLabel: "Esc", label: "Close"}
	again := sideButton{key: tea.KeyPressMsg{Code: 'r', Text: "r"}, keyLabel: "r", label: "Check again"}
	switch {
	case m.sync.phase == syncChecking || m.sync.phase == syncRunning:
		return nil
	case m.syncReady():
		n := m.sync.plan.Ahead
		if m.sync.pull {
			n = m.sync.plan.Behind
		}
		label := m.syncVerb() + " " + plural(n, "commit", "commits")
		if n == 0 {
			label = "Push new branch"
		}
		closeB.label = "Cancel"
		return []sideButton{{key: tea.KeyPressMsg{Code: tea.KeyEnter}, keyLabel: "Enter", label: label, active: true}, closeB}
	}
	return []sideButton{again, closeB}
}

func (m Model) scrollSync(by int) Model {
	visible := max(m.sideInnerHeight()-syncFixedRows, 1)
	maxTop := max(len(m.syncText(m.sideInnerWidth()))-visible, 0)
	m.sync.top = max(min(m.sync.top+by, maxTop), 0)
	return m
}

func (m Model) handleSyncKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	page := max(m.sideInnerHeight()-syncFixedRows, 1)
	switch msg.String() {
	case "esc":
		return m.leaveSidePanel()
	case "enter":
		return m.startSync()
	case "r":
		if m.sync.phase != syncChecking && m.sync.phase != syncRunning {
			return m.checkSync()
		}
	case "up", "k":
		return m.scrollSync(-1), nil
	case "down", "j":
		return m.scrollSync(1), nil
	case "pgup":
		return m.scrollSync(-page), nil
	case "pgdown":
		return m.scrollSync(page), nil
	}
	return m, nil
}

func (m Model) syncHints() string {
	if m.syncReady() {
		return "enter:" + strings.ToLower(m.syncVerb()) + "  ↑↓:scroll  esc:cancel"
	}
	return "esc:close"
}

// syncLines renders the text of the panel, one string per row.
func (m Model) syncLines() []string {
	inner, visible := m.sideInnerWidth(), max(m.sideInnerHeight()-syncFixedRows, 1)
	status := ""
	switch m.sync.phase {
	case syncChecking:
		status = "Checking…"
	case syncRunning:
		status = m.syncVerb() + "ing…"
	case syncPreview:
		if m.syncReady() {
			status = "Preview. Nothing has changed yet."
		}
	}
	buttons, _ := renderSideButtons(m.syncButtons(), inner)
	head := m.sideHead(lipgloss.NewStyle().Foreground(theme.MutedLavender).Render(status))
	all := m.syncText(inner)
	top := max(min(m.sync.top, len(all)-visible), 0)
	return append([]string{head, buttons, ""}, all[top:min(top+visible, len(all))]...)
}

// syncText explains the current state and lists the commits.
func (m Model) syncText(inner int) []string {
	text := lipgloss.NewStyle().Foreground(theme.Silver)
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)
	bold := lipgloss.NewStyle().Foreground(theme.CyberCyan).Bold(true)
	good := lipgloss.NewStyle().Foreground(theme.MatrixGreen).Bold(true)
	bad := lipgloss.NewStyle().Foreground(theme.NeonRed)

	var out []string
	add := func(style lipgloss.Style, s string) { out = append(out, sideText(style, s, inner)...) }

	s := m.sync
	plan, target := s.plan, s.plan.TargetName()
	behind, ahead := plural(plan.Behind, "commit", "commits"), plural(plan.Ahead, "commit", "commits")
	list := func() {
		out = append(out, "")
		now := time.Now()
		for _, c := range plan.Commits {
			age := " " + historyAge(c.Time, now)
			left := ansi.Truncate(c.Short+" "+cleanLine(c.Subject), max(inner-len(age), 0), "…")
			gap := strings.Repeat(" ", max(inner-ansi.StringWidth(left)-len(age), 0))
			out = append(out, ansi.Truncate(text.Render(left)+gap+muted.Render(age), inner, ""))
		}
		total := plan.Ahead
		if s.pull {
			total = plan.Behind
		}
		if more := total - len(plan.Commits); more > 0 {
			add(muted, fmt.Sprintf("and %d older", more))
		}
	}

	switch {
	case s.phase == syncChecking:
		add(muted, "Asking the remote what is new. Your files don't change.")
	case s.phase == syncFailed:
		add(bad, syncProblem(s.err, s.pull))
	case s.phase == syncRunning && s.pull:
		add(bold, fmt.Sprintf("Adding %s from %s to %s…", behind, target, plan.Branch))
		list()
	case s.phase == syncRunning:
		add(bold, fmt.Sprintf("Sending %s to %s…", ahead, target))
		list()
	case s.phase == syncDone && s.pull:
		add(good, fmt.Sprintf("Done. %s now has %s from %s.", plan.Branch, behind, target))
		list()
	case s.phase == syncDone && plan.Ahead == 0:
		add(good, fmt.Sprintf("Done. The new branch %s is on the remote.", target))
	case s.phase == syncDone:
		add(good, fmt.Sprintf("Done. %s sent to %s.", ahead, target))
		list()

	// Preview
	case s.pull && plan.Behind == 0:
		add(good, "Nothing to pull. "+plan.Branch+" has everything from "+target+".")
	case plan.Ahead > 0 && plan.Behind > 0:
		add(bad, fmt.Sprintf("%s and %s have both moved on: %s only here, %s only there.", plan.Branch, target, ahead, behind))
		out = append(out, "")
		add(text, "They need a merge or a rebase first. dk doesn't do that for you, so nothing was changed. Use a terminal (Alt+3) or ask your agent.")
	case len(plan.Overlap) > 0:
		add(bad, "The pull would change files you haven't committed yet. Commit them first, then check again.")
		out = append(out, "")
		for _, f := range plan.Overlap {
			add(text, f)
		}
	case s.pull:
		add(bold, fmt.Sprintf("%s from %s will be added to %s.", behind, target, plan.Branch))
		list()
	case plan.Behind > 0:
		add(text, fmt.Sprintf("Nothing to push. %s has %s you don't have yet. F8 pulls them.", target, behind))
	case plan.New && plan.Ahead == 0:
		add(bold, fmt.Sprintf("%s will be created as a new branch. It has no commits of its own yet.", target))
	case plan.New:
		add(bold, fmt.Sprintf("%s will be created as a new branch with %s.", target, ahead))
		list()
	case plan.Ahead == 0:
		add(good, "Nothing to push. "+target+" has all your commits.")
	default:
		add(bold, fmt.Sprintf("%s will be sent to %s.", ahead, target))
		list()
	}
	return out
}

// syncProblem explains a failure without showing git's raw output.
func syncProblem(err error, pull bool) string {
	switch {
	case errors.Is(err, git.ErrNoUpstream):
		return "This branch isn't on the remote, so there is nothing to pull."
	case errors.Is(err, git.ErrNoRemote):
		return "This repository has no remote to push to."
	case errors.Is(err, git.ErrNoBranch):
		return "You are not on a branch with commits."
	case errors.Is(err, git.ErrMoved):
		return "The branch changed after this preview, so nothing was done. Press r to check again."
	case errors.Is(err, git.ErrBehind):
		return "The remote got new commits in the meantime, so nothing was pushed. Press r to check again."
	case errors.Is(err, git.ErrRefused):
		return "The remote refused the push. The branch may be protected, so it may need a pull request."
	case errors.Is(err, git.ErrAccess):
		return "No access to the remote. Check that you are signed in and that the address is right (git remote -v in a terminal, Alt+3)."
	case errors.Is(err, git.ErrOffline):
		return "Couldn't reach the remote, or it took too long. Check your connection, then press r."
	case pull:
		return "The pull failed. Run \"git pull --ff-only\" in a terminal (Alt+3) to see why, or press r to check again."
	}
	return "The push failed. Run \"git push\" in a terminal (Alt+3) to see why, or press r to check again."
}
