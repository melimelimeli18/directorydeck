package app

// Pull requests (dk only, F7).
//
// The panel lists the pull requests of a GitHub repository with their
// progress: state, checks and review. Enter or a click opens one. A clone of
// a fork has two repositories, and "s" switches between them.
//
// This file holds the state and input handling; prsview.go draws it.

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/avitaltamir/vibecommander/internal/git"
	"github.com/avitaltamir/vibecommander/internal/github"
)

const (
	prLimit     = 50
	prTimeout   = 30 * time.Second
	prFixedRows = 3 // status, buttons and blank line above the content
	prRowHeight = 2 // every pull request takes two rows
)

// prState is everything the pull request panel remembers.
type prState struct {
	show    bool
	repo    string // "github.com/owner/repo" of the list
	all     bool   // closed and merged ones too
	seq     int    // increases with every load; stale results are dropped
	loading bool
	loaded  bool
	err     error
	list    []github.PR
	sel     int
	top     int // first visible pull request

	// Opened pull request; nil while the list is shown.
	open          *github.PR
	detail        github.Detail
	detailLoading bool
	detailErr     error
	detailTop     int
}

type prsLoadedMsg struct {
	seq  int
	list []github.PR
	err  error
}

type prDetailMsg struct {
	url    string
	detail github.Detail
	err    error
}

// githubRepos lists the GitHub repositories among the remotes, origin first.
func githubRepos(r git.Remotes) []string {
	var repos []string
	seen := map[string]bool{}
	for _, name := range r.Names {
		if repo := github.RepoOf(git.WebURL(r.URLs[name])); repo != "" && !seen[repo] {
			seen[repo] = true
			repos = append(repos, repo)
		}
	}
	return repos
}

func onGitHub(m Model) bool { return m.isGitRepo && len(githubRepos(m.remotes)) > 0 }

// togglePRs is F7: open the panel, go to it if it is open but not focused,
// or close it.
func (m Model) togglePRs() (tea.Model, tea.Cmd) {
	switch {
	case m.prs.show && m.sidePanelFocused():
		return m.leaveSidePanel()
	case m.prs.show:
		return m.enterSidePanel()
	}
	m, focusCmd := m.enterSidePanel()
	m = m.hideSidePanel()
	m.prs.show = true

	repos := githubRepos(m.remotes)
	known := false
	for _, r := range repos {
		known = known || r == m.prs.repo
	}
	if !known {
		m = m.forgetPRs()
		m.prs.repo = repos[0]
	}
	nm, cmd := m.loadPRs()
	return nm, tea.Batch(focusCmd, cmd)
}

// forgetPRs drops the list, for when it no longer fits what is asked for.
func (m Model) forgetPRs() Model {
	m.prs.list, m.prs.loaded, m.prs.err = nil, false, nil
	m.prs.sel, m.prs.top = 0, 0
	return m
}

// loadPRs reads the list again. The previous list stays visible meanwhile.
func (m Model) loadPRs() (tea.Model, tea.Cmd) {
	m.prs.seq++
	m.prs.loading = true
	seq, repo, all := m.prs.seq, m.prs.repo, m.prs.all
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), prTimeout)
		defer cancel()
		list, err := github.List(ctx, repo, all, prLimit)
		return prsLoadedMsg{seq: seq, list: list, err: err}
	}
}

// applyPRs shows a loaded list and keeps the same pull request selected.
func (m Model) applyPRs(msg prsLoadedMsg) Model {
	p := &m.prs
	if msg.seq != p.seq {
		return m
	}
	p.loading = false
	p.err = msg.err
	if msg.err != nil {
		return m
	}
	selected := 0
	if p.sel < len(p.list) {
		selected = p.list[p.sel].Number
	}
	p.loaded = true
	p.list = msg.list
	p.sel = 0
	for i, pr := range p.list {
		if pr.Number == selected {
			p.sel = i
		}
	}
	return m.selectPR(p.sel)
}

func (m Model) prVisibleRows() int { return max(m.sideInnerHeight()-prFixedRows, 1) }

// selectPR selects entry i, limited to the list, and scrolls to it.
func (m Model) selectPR(i int) Model {
	p := &m.prs
	visible := max(m.prVisibleRows()/prRowHeight, 1)
	p.sel = max(min(i, len(p.list)-1), 0)
	p.top = max(min(p.top, p.sel, len(p.list)-visible), 0)
	if p.sel >= p.top+visible {
		p.top = p.sel - visible + 1
	}
	return m
}

func (m Model) openPR(i int) (tea.Model, tea.Cmd) {
	if i < 0 || i >= len(m.prs.list) {
		return m, nil
	}
	m.prs.sel = i
	pr := m.prs.list[i]
	m.prs.open = &pr
	return m.loadPRDetail()
}

func (m Model) loadPRDetail() (tea.Model, tea.Cmd) {
	p := &m.prs
	p.detail, p.detailErr, p.detailLoading, p.detailTop = github.Detail{}, nil, true, 0
	repo, number, link := p.repo, p.open.Number, p.open.URL
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), prTimeout)
		defer cancel()
		d, err := github.View(ctx, repo, number)
		return prDetailMsg{url: link, detail: d, err: err}
	}
}

// applyPRDetail shows a loaded pull request, unless another one is open now.
func (m Model) applyPRDetail(msg prDetailMsg) Model {
	p := &m.prs
	if p.open == nil || p.open.URL != msg.url {
		return m
	}
	p.detailLoading, p.detailErr, p.detail = false, msg.err, msg.detail
	return m
}

func (m Model) scrollPRDetail(by int) Model {
	maxTop := max(len(m.prDetailLines(m.sideInnerWidth()))-m.prVisibleRows(), 0)
	m.prs.detailTop = max(min(m.prs.detailTop+by, maxTop), 0)
	return m
}

// prButtons are the actions of the panel.
func (m Model) prButtons() []sideButton {
	letter := func(r rune, label string, active bool) sideButton {
		return sideButton{key: tea.KeyPressMsg{Code: r, Text: string(r)}, keyLabel: string(r), label: label, active: active}
	}
	if m.prs.open != nil {
		return []sideButton{letter('o', "Open in browser", false), letter('c', "Copy link", false)}
	}
	filter := "Show all"
	if m.prs.all {
		filter = "Show open only"
	}
	buttons := []sideButton{letter('f', filter, m.prs.all)}
	if len(githubRepos(m.remotes)) > 1 {
		buttons = append(buttons, letter('s', "Switch repository", false))
	}
	return append(buttons, letter('r', "Refresh", false))
}

// handlePRKey handles keys while the panel is open.
func (m Model) handlePRKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "o" || k == "c" {
		link := ""
		switch {
		case m.prs.open != nil:
			link = m.prs.open.URL
		case m.prs.sel < len(m.prs.list):
			link = m.prs.list[m.prs.sel].URL
		default:
			return m, nil
		}
		return m, useLink(k == "o", "This pull request has no link.", func() (string, error) { return link, nil })
	}

	if m.prs.open != nil {
		page := m.prVisibleRows()
		switch k {
		case "esc", "backspace", "left":
			m.prs.open = nil
		case "up", "k":
			return m.scrollPRDetail(-1), nil
		case "down", "j":
			return m.scrollPRDetail(1), nil
		case "pgup":
			return m.scrollPRDetail(-page), nil
		case "pgdown", "space":
			return m.scrollPRDetail(page), nil
		case "home":
			m.prs.detailTop = 0
		case "end":
			return m.scrollPRDetail(1 << 30), nil
		case "r":
			return m.loadPRDetail()
		}
		return m, nil
	}

	page := max(m.prVisibleRows()/prRowHeight, 1)
	switch k {
	case "esc":
		return m.leaveSidePanel()
	case "up", "k":
		return m.selectPR(m.prs.sel - 1), nil
	case "down", "j":
		return m.selectPR(m.prs.sel + 1), nil
	case "pgup":
		return m.selectPR(m.prs.sel - page), nil
	case "pgdown", "space":
		return m.selectPR(m.prs.sel + page), nil
	case "home":
		return m.selectPR(0), nil
	case "end":
		return m.selectPR(len(m.prs.list)), nil
	case "enter", "right":
		return m.openPR(m.prs.sel)
	case "r":
		return m.loadPRs()
	case "f":
		m = m.forgetPRs()
		m.prs.all = !m.prs.all
		return m.loadPRs()
	case "s":
		repos := githubRepos(m.remotes)
		if len(repos) < 2 {
			return m, nil
		}
		next := repos[0]
		for i, r := range repos {
			if r == m.prs.repo {
				next = repos[(i+1)%len(repos)]
			}
		}
		m = m.forgetPRs()
		m.prs.repo = next
		return m.loadPRs()
	}
	return m, nil
}

// prClick opens the pull request on the clicked row. In an opened one, a
// click on the first row goes back.
func (m Model) prClick(row int) (tea.Model, tea.Cmd) {
	if m.prs.open != nil {
		if row == 0 {
			m.prs.open = nil
		}
		return m, nil
	}
	if row < prFixedRows {
		return m, nil
	}
	return m.openPR(m.prs.top + (row-prFixedRows)/prRowHeight)
}

// prWheel scrolls the list or the opened pull request.
func (m Model) prWheel(by int) Model {
	if m.prs.open != nil {
		return m.scrollPRDetail(3 * by)
	}
	visible := max(m.prVisibleRows()/prRowHeight, 1)
	m.prs.top = max(min(m.prs.top+by, len(m.prs.list)-visible), 0)
	return m
}
