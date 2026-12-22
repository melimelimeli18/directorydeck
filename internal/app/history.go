package app

// Commit history (dk only, F6).
//
// The panel shows the commit graph of all branches with messages, authors
// and dates. Enter or a click opens a commit: its full message, the files
// it changed and the patch. Esc goes back to the list, then closes.
//
// This file holds the state and input handling; historyview.go draws it.

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/avitaltamir/vibecommander/internal/git"
)

const (
	historyLimit     = 500
	historyTimeout   = 15 * time.Second
	historyFixedRows = 2 // status and blank line above the content
)

// historyState is everything the history panel remembers.
type historyState struct {
	show    bool
	seq     int // increases with every load; stale results are dropped
	loading bool
	loaded  bool
	err     error
	log     git.Log
	sel     int // selected graph line, always one with a commit
	top     int // first visible graph line

	// Opened commit; nil while the list is shown.
	commit        *git.Commit
	detail        git.CommitDetail
	detailLoading bool
	detailErr     error
	link          string // web page of the commit; "" if it has none
	linkErr       error
	detailTop     int
}

// historyLoadedMsg carries the commit graph.
type historyLoadedMsg struct {
	seq int
	log git.Log
	err error
}

// historyDetailMsg carries one opened commit.
type historyDetailMsg struct {
	hash   string
	detail git.CommitDetail
	err    error

	link    string
	linkErr error
}

// toggleHistory is F6: open the panel, go to it if it is open but not
// focused, or close it.
func (m Model) toggleHistory() (tea.Model, tea.Cmd) {
	switch {
	case m.history.show && m.sidePanelFocused():
		return m.leaveSidePanel()
	case m.history.show:
		return m.enterSidePanel()
	}
	return m.openHistory()
}

// openHistory shows the panel and reads the history again. The previous list
// stays visible while the new one loads.
func (m Model) openHistory() (tea.Model, tea.Cmd) {
	m, focusCmd := m.enterSidePanel()
	m = m.hideSidePanel()
	m.history.show = true
	nm, cmd := m.loadHistory()
	return nm, tea.Batch(focusCmd, cmd)
}

func (m Model) loadHistory() (tea.Model, tea.Cmd) {
	m.history.seq++
	m.history.loading = true
	seq, provider := m.history.seq, m.gitProvider
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
		defer cancel()
		log, err := provider.GetLog(ctx, historyLimit)
		return historyLoadedMsg{seq: seq, log: log, err: err}
	}
}

// applyHistory shows a loaded graph and keeps the same commit selected.
func (m Model) applyHistory(msg historyLoadedMsg) Model {
	h := &m.history
	if msg.seq != h.seq {
		return m
	}
	h.loading = false
	h.err = msg.err
	if msg.err != nil {
		return m
	}
	selected := ""
	if c := m.historyCommitAt(h.sel); c != nil {
		selected = c.Hash
	}
	h.loaded = true
	h.log = msg.log
	h.sel = m.nextCommitLine(-1, +1)
	for i, l := range h.log.Lines {
		if l.Commit != nil && l.Commit.Hash == selected {
			h.sel = i
			break
		}
	}
	return m.historyKeepVisible()
}

func (m Model) historyCommitAt(i int) *git.Commit {
	if i < 0 || i >= len(m.history.log.Lines) {
		return nil
	}
	return m.history.log.Lines[i].Commit
}

// nextCommitLine moves from line i to the next line with a commit, skipping
// lines that only connect branches. It stays put when there is none.
func (m Model) nextCommitLine(i, dir int) int {
	for j := i + dir; j >= 0 && j < len(m.history.log.Lines); j += dir {
		if m.historyCommitAt(j) != nil {
			return j
		}
	}
	return i
}

func (m Model) historyVisibleRows() int {
	return max(m.sideInnerHeight()-historyFixedRows, 1)
}

func (m Model) historyKeepVisible() Model {
	h := &m.history
	visible := m.historyVisibleRows()
	if h.sel < h.top {
		h.top = h.sel
	}
	if h.sel >= h.top+visible {
		h.top = h.sel - visible + 1
	}
	h.top = max(min(h.top, len(h.log.Lines)-visible), 0)
	return m
}

func (m Model) moveHistory(dir, steps int) Model {
	for range steps {
		m.history.sel = m.nextCommitLine(m.history.sel, dir)
	}
	return m.historyKeepVisible()
}

// openHistoryCommit opens the commit on graph line i.
func (m Model) openHistoryCommit(i int) (tea.Model, tea.Cmd) {
	c := m.historyCommitAt(i)
	if c == nil {
		return m, nil
	}
	m.history.sel = i
	m.history.commit = c
	return m.loadHistoryDetail()
}

func (m Model) loadHistoryDetail() (tea.Model, tea.Cmd) {
	h := &m.history
	h.detail = git.CommitDetail{}
	h.detailErr = nil
	h.link, h.linkErr = "", nil
	h.detailLoading = true
	h.detailTop = 0
	hash, provider := h.commit.Hash, m.gitProvider
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
		defer cancel()
		d, err := provider.GetCommit(ctx, hash)
		link, linkErr := provider.CommitLink(ctx, hash)
		return historyDetailMsg{hash: hash, detail: d, err: err, link: link, linkErr: linkErr}
	}
}

// applyHistoryDetail shows a loaded commit, unless another one is open now.
func (m Model) applyHistoryDetail(msg historyDetailMsg) Model {
	h := &m.history
	if h.commit == nil || h.commit.Hash != msg.hash {
		return m
	}
	h.detailLoading = false
	h.detailErr = msg.err
	h.detail = msg.detail
	h.link, h.linkErr = msg.link, msg.linkErr
	return m
}

func (m Model) scrollHistoryDetail(by int) Model {
	maxTop := max(len(m.historyDetailLines(m.sideInnerWidth()))-m.historyVisibleRows(), 0)
	m.history.detailTop = max(min(m.history.detailTop+by, maxTop), 0)
	return m
}

// historyLink opens or copies the link of the opened or selected commit.
func (m Model) historyLink(open bool) tea.Cmd {
	c := m.history.commit
	if c == nil {
		c = m.historyCommitAt(m.history.sel)
	}
	if c == nil {
		return nil
	}
	provider := m.gitProvider
	return useLink(open, noCommitLink(c, m.history.log.HasRemote), func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
		defer cancel()
		return provider.CommitLink(ctx, c.Hash)
	})
}

// noCommitLink explains why a commit has no web page.
func noCommitLink(c *git.Commit, hasRemote bool) string {
	switch {
	case !hasRemote:
		return "No link: this repository has no remote yet."
	case c.Unpushed:
		return "No link yet: this commit isn't pushed."
	}
	return "No link: the remote has no web page."
}

// historyButtons are the actions of the opened commit.
func (m Model) historyButtons() []sideButton {
	if m.history.commit == nil || m.history.link == "" {
		return nil
	}
	return []sideButton{
		{key: tea.KeyPressMsg{Code: 'o', Text: "o"}, keyLabel: "o", label: "Open in browser"},
		{key: tea.KeyPressMsg{Code: 'c', Text: "c"}, keyLabel: "c", label: "Copy link"},
	}
}

// handleHistoryKey handles keys while the panel is open.
func (m Model) handleHistoryKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	page := m.historyVisibleRows()
	if k == "o" || k == "c" {
		return m, m.historyLink(k == "o")
	}
	if m.history.commit != nil {
		switch k {
		case "esc", "backspace", "left":
			m.history.commit = nil
		case "up", "k":
			return m.scrollHistoryDetail(-1), nil
		case "down", "j":
			return m.scrollHistoryDetail(1), nil
		case "pgup":
			return m.scrollHistoryDetail(-page), nil
		case "pgdown", "space":
			return m.scrollHistoryDetail(page), nil
		case "home":
			m.history.detailTop = 0
		case "end":
			return m.scrollHistoryDetail(1 << 30), nil
		case "r":
			return m.loadHistoryDetail()
		}
		return m, nil
	}

	switch k {
	case "esc":
		return m.leaveSidePanel()
	case "up", "k":
		return m.moveHistory(-1, 1), nil
	case "down", "j":
		return m.moveHistory(1, 1), nil
	case "pgup":
		return m.moveHistory(-1, page), nil
	case "pgdown", "space":
		return m.moveHistory(1, page), nil
	case "home":
		return m.moveHistory(-1, len(m.history.log.Lines)), nil
	case "end":
		return m.moveHistory(1, len(m.history.log.Lines)), nil
	case "enter", "right":
		return m.openHistoryCommit(m.history.sel)
	case "r":
		return m.loadHistory()
	}
	return m, nil
}

// historyClick opens the commit on the clicked row. In an opened commit, a
// click on the first row goes back.
func (m Model) historyClick(row int) (tea.Model, tea.Cmd) {
	if m.history.commit != nil {
		if row == 0 {
			m.history.commit = nil
		}
		return m, nil
	}
	i := row - historyFixedRows
	if i < 0 || i >= m.historyVisibleRows() {
		return m, nil
	}
	return m.openHistoryCommit(m.history.top + i)
}

// historyWheel scrolls the list or the opened commit.
func (m Model) historyWheel(msg tea.MouseWheelMsg) Model {
	by := 0
	switch msg.Mouse().Button {
	case tea.MouseWheelUp:
		by = -3
	case tea.MouseWheelDown:
		by = 3
	}
	if m.history.commit != nil {
		return m.scrollHistoryDetail(by)
	}
	maxTop := max(len(m.history.log.Lines)-m.historyVisibleRows(), 0)
	m.history.top = max(min(m.history.top+by, maxTop), 0)
	return m
}
