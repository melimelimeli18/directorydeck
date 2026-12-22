package app

// Drawing of the pull request panel (see prs.go).

import (
	"errors"
	"fmt"
	"image/color"
	"regexp"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/avitaltamir/vibecommander/internal/github"
	"github.com/avitaltamir/vibecommander/internal/theme"
)

func (m Model) prHints() string {
	if m.prs.open != nil {
		return "↑↓:scroll  o:browser  c:copy link  esc:back"
	}
	return "↑↓:choose  enter:open  o:browser  c:copy link  esc:close"
}

// prLines renders the text of the panel, one string per row.
func (m Model) prLines() []string {
	inner, visible := m.sideInnerWidth(), m.prVisibleRows()
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)
	buttons, _ := renderSideButtons(m.prButtons(), inner)

	if m.prs.open == nil {
		return append([]string{m.sideHead(muted.Render(m.prStatus())), buttons, ""}, m.prListLines(inner, visible)...)
	}
	status := fmt.Sprintf("  #%d", m.prs.open.Number)
	if m.sideNotice != "" {
		status = "  " + m.sideNotice
	}
	back := lipgloss.NewStyle().Foreground(theme.MagentaBlaze).Bold(true).Render("‹ Back")
	all := m.prDetailLines(inner)
	top := max(min(m.prs.detailTop, len(all)-visible), 0)
	return append([]string{m.sideHead(back + muted.Render(status)), buttons, ""}, all[top:min(top+visible, len(all))]...)
}

// prStatus is the short text above the list. It always names the repository.
func (m Model) prStatus() string {
	p := m.prs
	if m.sideNotice != "" {
		return m.sideNotice
	}
	repo := cleanLine(strings.TrimPrefix(p.repo, "github.com/"))
	switch {
	case p.loading:
		return repo + " · Loading…"
	case p.err != nil && p.loaded:
		return repo + " · Refresh failed. Press r to try again."
	case p.err != nil:
		return repo
	case len(p.list) >= prLimit:
		return fmt.Sprintf("%s · newest %d", repo, prLimit)
	case p.all:
		return repo + " · " + plural(len(p.list), "pull request", "pull requests")
	}
	return repo + " · " + fmt.Sprintf("%d open", len(p.list))
}

// prProblem explains a failed gh call without showing its raw output.
func prProblem(err error) string {
	switch {
	case errors.Is(err, github.ErrNoCLI):
		return "Pull requests need the GitHub CLI. Install it from https://cli.github.com, run \"gh auth login\", then press r."
	case errors.Is(err, github.ErrAuth):
		return "You are not signed in to GitHub. Run \"gh auth login\" in a terminal (Alt+3), then press r."
	case errors.Is(err, github.ErrNotFound):
		return "GitHub can't find this repository, or your account has no access to it."
	case errors.Is(err, github.ErrOffline):
		return "Couldn't reach GitHub. Check your connection, then press r."
	}
	return "Couldn't read the pull requests. Press r to try again."
}

// prListLines renders the visible part of the list.
func (m Model) prListLines(inner, visible int) []string {
	p := m.prs
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)
	switch {
	case !p.loaded && p.err != nil:
		return sideText(muted, prProblem(p.err), inner)
	case !p.loaded:
		return nil // the first row says it is loading
	case len(p.list) == 0 && p.all:
		return sideText(muted, "This repository has no pull requests yet.", inner)
	case len(p.list) == 0:
		return sideText(muted, "No open pull requests. Press f to see closed and merged ones.", inner)
	}
	var out []string
	now := time.Now()
	for i := p.top; i < len(p.list) && len(out)+prRowHeight <= max(visible, prRowHeight); i++ {
		out = append(out, renderPR(p.list[i], i == p.sel, inner, now)...)
	}
	return out
}

// prPart is a piece of progress text with its colour.
type prPart struct {
	text  string
	color color.Color
}

// prProgress says where a pull request stands: state, checks, review.
func prProgress(pr github.PR) []prPart {
	var parts []prPart
	add := func(c color.Color, s string) { parts = append(parts, prPart{s, c}) }
	switch {
	case pr.State == "MERGED":
		add(theme.MagentaBlaze, "Merged")
	case pr.State == "CLOSED":
		add(theme.NeonRed, "Closed")
	case pr.IsDraft:
		add(theme.MutedLavender, "Draft")
	default:
		add(theme.MatrixGreen, "Open")
	}

	n := github.CountChecks(pr.Checks)
	total := len(pr.Checks) - n[github.CheckSkipped]
	switch {
	case n[github.CheckFailed] > 0:
		add(theme.NeonRed, fmt.Sprintf("✗ %d of %s failed", n[github.CheckFailed], plural(total, "check", "checks")))
	case n[github.CheckRunning] > 0:
		add(theme.ElectricYellow, fmt.Sprintf("● %d of %s running", n[github.CheckRunning], plural(total, "check", "checks")))
	case total > 0:
		add(theme.MatrixGreen, "✓ "+plural(total, "check", "checks")+" passed")
	default:
		add(theme.MutedLavender, "No checks")
	}

	if pr.State == "OPEN" {
		switch pr.Review {
		case "APPROVED":
			add(theme.MatrixGreen, "Approved")
		case "CHANGES_REQUESTED":
			add(theme.NeonRed, "Changes requested")
		case "REVIEW_REQUIRED":
			add(theme.ElectricYellow, "Waiting for review")
		}
	}
	return parts
}

// renderPR renders two rows: "#7 Title   2h ago" and the progress below it.
func renderPR(pr github.PR, selected bool, inner int, now time.Time) []string {
	number := fmt.Sprintf("#%-5d ", pr.Number)
	age := " " + historyAge(pr.Updated, now)
	title := ansi.Truncate(cleanLine(pr.Title), max(inner-len(number)-len(age), 0), "…")
	gap := strings.Repeat(" ", max(inner-len(number)-ansi.StringWidth(title)-len(age), 0))

	indent := strings.Repeat(" ", len(number))
	plain, colored := indent, indent
	for i, p := range prProgress(pr) {
		if i > 0 {
			plain += " · "
			colored += lipgloss.NewStyle().Foreground(theme.DimPurple).Render(" · ")
		}
		plain += p.text
		colored += lipgloss.NewStyle().Foreground(p.color).Render(p.text)
	}

	if selected {
		style := lipgloss.NewStyle().Foreground(theme.VoidPurple).Background(theme.CyberCyan).Bold(true)
		plain = ansi.Truncate(plain, inner, "…")
		plain += strings.Repeat(" ", max(inner-ansi.StringWidth(plain), 0))
		return []string{style.Render(ansi.Truncate(number+title+gap+age, inner, "")), style.Render(plain)}
	}
	first := lipgloss.NewStyle().Foreground(theme.CyberCyan).Render(number) +
		lipgloss.NewStyle().Foreground(theme.Silver).Render(title) + gap +
		lipgloss.NewStyle().Foreground(theme.MutedLavender).Render(age)
	return []string{ansi.Truncate(first, inner, ""), ansi.Truncate(colored, inner, "…")}
}

// Pull request templates hide their instructions in these.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// prDetailLines renders the opened pull request, wrapped to the panel width.
func (m Model) prDetailLines(inner int) []string {
	text := lipgloss.NewStyle().Foreground(theme.Silver)
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)
	bold := lipgloss.NewStyle().Foreground(theme.CyberCyan).Bold(true)

	var out []string
	add := func(style lipgloss.Style, s string) { out = append(out, sideText(style, s, inner)...) }
	blank := func() { out = append(out, "") }

	pr := *m.prs.open
	if !m.prs.detailLoading && m.prs.detailErr == nil {
		pr = m.prs.detail.PR // newer than the list
	}
	add(bold, pr.Title)
	for _, p := range prProgress(pr) {
		add(lipgloss.NewStyle().Foreground(p.color), p.text)
	}
	add(muted, "By "+pr.Author.Login+" · "+pr.Head+" → "+pr.Base)
	add(muted, pr.URL)
	blank()

	switch {
	case m.prs.detailLoading:
		add(muted, "Loading details…")
		return out
	case m.prs.detailErr != nil:
		add(muted, prProblem(m.prs.detailErr))
		return out
	}

	d := m.prs.detail
	add(text, fmt.Sprintf("%s changed, +%d −%d", plural(d.ChangedFiles, "file", "files"), d.Additions, d.Deletions))
	if d.State == "OPEN" && d.Mergeable == "CONFLICTING" {
		add(lipgloss.NewStyle().Foreground(theme.NeonRed), "Has conflicts with "+d.Base)
	}
	if n := len(d.Comments); n > 0 {
		add(text, plural(n, "comment", "comments")+" (press o to read them in the browser)")
	}

	if len(d.Checks) > 0 {
		blank()
		add(bold, "Checks")
		for _, c := range d.Checks {
			switch c.State {
			case github.CheckFailed:
				add(lipgloss.NewStyle().Foreground(theme.NeonRed), "✗ "+c.Name)
			case github.CheckRunning:
				add(lipgloss.NewStyle().Foreground(theme.ElectricYellow), "● "+c.Name)
			case github.CheckPassed:
				add(lipgloss.NewStyle().Foreground(theme.MatrixGreen), "✓ "+c.Name)
			default:
				add(muted, "- "+c.Name+" (skipped)")
			}
		}
	}
	if len(d.Reviews) > 0 {
		blank()
		add(bold, "Reviews")
		words := map[string]string{"APPROVED": "approved", "CHANGES_REQUESTED": "requested changes",
			"COMMENTED": "commented", "DISMISSED": "review was dismissed", "PENDING": "review not submitted"}
		for _, r := range d.Reviews {
			add(text, r.Author.Login+": "+words[r.State])
		}
	}

	blank()
	add(bold, "Description")
	body := strings.TrimSpace(htmlComment.ReplaceAllString(strings.ReplaceAll(d.Body, "\r\n", "\n"), ""))
	if body == "" {
		add(muted, "No description.")
		return out
	}
	for _, l := range strings.Split(body, "\n") {
		add(text, l)
	}
	return out
}
