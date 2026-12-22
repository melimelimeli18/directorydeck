package app

// Drawing of the commit history panel (see history.go).

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/avitaltamir/vibecommander/internal/git"
	"github.com/avitaltamir/vibecommander/internal/theme"
)

// historyBox renders the panel (not yet centred).
func (m Model) historyBox() string {
	width := m.findBoxWidth()
	inner := width - 4 // border + horizontal padding
	visible := m.historyVisibleRows()
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)

	var title, status, footer string
	var body []string
	if m.history.commit != nil {
		title, status = "‹ Back", "Commit "+m.history.commit.Short
		footer = "↑↓ scroll · Esc or click Back · F6 close"
		all := m.historyDetailLines(inner)
		top := max(min(m.history.detailTop, len(all)-visible), 0)
		body = all[top:min(top+visible, len(all))]
	} else {
		title, status = "Commit history", m.historyStatus()
		footer = "↑↓ choose · Enter or click to open · r refresh · Esc close"
		body = m.historyListLines(inner, visible)
	}

	title = ansi.Truncate(title, inner, "…")
	status = ansi.Truncate(status, max(inner-lipgloss.Width(title)-1, 0), "…")
	gap := max(inner-lipgloss.Width(title)-lipgloss.Width(status), 0)
	lines := []string{
		lipgloss.NewStyle().Foreground(theme.MagentaBlaze).Bold(true).Render(title) +
			strings.Repeat(" ", gap) + muted.Render(status),
		"",
	}
	lines = append(lines, body...)
	for len(lines) < 2+visible {
		lines = append(lines, "")
	}
	lines = append(lines, "", muted.Render(ansi.Truncate(footer, inner, "…")))

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.CyberCyan).
		Padding(0, 1).
		Width(width).
		Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (m Model) renderHistory() string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.historyBox())
}

// historyStatus is the short text at the top right of the list.
func (m Model) historyStatus() string {
	h := m.history
	switch {
	case h.loading:
		return "Loading…"
	case h.err != nil && h.loaded:
		return "Refresh failed. Press r to try again."
	case h.err != nil || h.log.Count == 0:
		return ""
	case h.log.Truncated:
		return fmt.Sprintf("Newest %d commits", h.log.Count)
	}
	return plural(h.log.Count, "commit", "commits")
}

// historyListLines renders the visible part of the graph.
func (m Model) historyListLines(inner, visible int) []string {
	h := m.history
	note := func(s string) []string {
		style := lipgloss.NewStyle().Foreground(theme.MutedLavender)
		var out []string
		for _, l := range strings.Split(ansi.Wrap(s, inner, ""), "\n") {
			out = append(out, style.Render(l))
		}
		return out
	}
	switch {
	case !h.loaded && h.err != nil:
		return note("Couldn't read the commit history. Press r to try again.")
	case !h.loaded:
		return nil // the title row says it is loading
	case h.log.Count == 0:
		return note("No commits yet. Your first commit will show up here.")
	}

	var out []string
	now := time.Now()
	for i := h.top; i < len(h.log.Lines) && len(out) < visible; i++ {
		out = append(out, renderHistoryLine(h.log.Lines[i], i == h.sel, inner, now))
	}
	return out
}

// renderHistoryLine renders "● │ (main) Message      Author  2h ago".
// Narrow panels leave out the author first, then the date.
func renderHistoryLine(l git.GraphLine, selected bool, inner int, now time.Time) string {
	graph := ansi.Truncate(prettyGraph(l.Graph), max(inner/3, 1), "…")
	if l.Commit == nil {
		return colorGraph(graph)
	}
	c := l.Commit

	when := historyAge(c.Time, now)
	right := ""
	if inner >= 44 {
		right = fmt.Sprintf("%10s", when)
	}
	if inner >= 72 {
		author := ansi.Truncate(cleanLine(c.Author), 18, "…")
		right = author + strings.Repeat(" ", 20-ansi.StringWidth(author)) + right
	}

	left := inner - ansi.StringWidth(graph) - 1
	if right != "" {
		left -= ansi.StringWidth(right) + 2
	}
	refs := ansi.Truncate(formatRefs(c.Refs), max(left/2, 0), "…)")
	if refs != "" {
		refs += " "
	}
	subject := ansi.Truncate(cleanLine(c.Subject), max(left-ansi.StringWidth(refs), 0), "…")
	gap := strings.Repeat(" ", max(inner-ansi.StringWidth(graph)-1-
		ansi.StringWidth(refs)-ansi.StringWidth(subject)-ansi.StringWidth(right), 0))

	if selected {
		return lipgloss.NewStyle().Foreground(theme.VoidPurple).Background(theme.CyberCyan).Bold(true).
			Render(graph + " " + refs + subject + gap + right)
	}
	return colorGraph(graph) + " " +
		lipgloss.NewStyle().Foreground(theme.ElectricYellow).Bold(true).Render(refs) +
		lipgloss.NewStyle().Foreground(theme.Silver).Render(subject) + gap +
		lipgloss.NewStyle().Foreground(theme.MutedLavender).Render(right)
}

// prettyGraph replaces git's ASCII graph with line-drawing characters of the
// same width.
var graphGlyphs = strings.NewReplacer("*", "●", "|", "│", "/", "╱", "\\", "╲", "_", "─", "-", "─")

func prettyGraph(s string) string { return graphGlyphs.Replace(s) }

// colorGraph gives every branch column its own colour.
func colorGraph(s string) string {
	palette := []color.Color{theme.CyberCyan, theme.MagentaBlaze, theme.MatrixGreen, theme.ElectricYellow}
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == ' ' {
			b.WriteByte(' ')
		} else {
			b.WriteString(lipgloss.NewStyle().Foreground(palette[col/2%len(palette)]).Render(string(r)))
		}
		col++
	}
	return b.String()
}

// formatRefs renders branch and tag names; the current branch gets a "*",
// like in "git branch".
func formatRefs(refs []string) string {
	if len(refs) == 0 {
		return ""
	}
	names := make([]string, 0, len(refs))
	for _, r := range refs {
		r = strings.Replace(r, "HEAD -> ", "*", 1)
		r = strings.TrimPrefix(r, "tag: ")
		names = append(names, cleanLine(r))
	}
	return "(" + strings.Join(names, ", ") + ")"
}

// historyAge is a short age for recent commits and a date for older ones.
func historyAge(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return t.Local().Format("2006-01-02")
}

// historyDetailLines renders the opened commit, wrapped to the panel width.
func (m Model) historyDetailLines(inner int) []string {
	h := m.history
	text := lipgloss.NewStyle().Foreground(theme.Silver)
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)
	bold := lipgloss.NewStyle().Foreground(theme.CyberCyan).Bold(true)
	added := lipgloss.NewStyle().Foreground(theme.MatrixGreen)
	removed := lipgloss.NewStyle().Foreground(theme.NeonRed)
	hunk := lipgloss.NewStyle().Foreground(theme.MagentaBlaze)

	var out []string
	add := func(style lipgloss.Style, s string) {
		s = cleanLine(s)
		if ansi.StringWidth(s) <= inner {
			out = append(out, style.Render(s))
			return
		}
		for _, l := range strings.Split(ansi.Wrap(s, inner, ""), "\n") {
			out = append(out, style.Render(l))
		}
	}

	switch {
	case h.detailLoading:
		add(muted, "Loading commit…")
		return out
	case h.detailErr != nil:
		add(muted, "Couldn't read this commit. Press r to try again.")
		return out
	}

	d := h.detail
	for i, l := range strings.Split(d.Message, "\n") {
		if i == 0 {
			add(bold, l)
		} else {
			add(text, l)
		}
	}
	out = append(out, "")
	add(muted, d.Author+" <"+d.Email+">")
	add(muted, d.Time.Local().Format("2 Jan 2006 15:04")+" · "+d.Hash)
	if refs := formatRefs(d.Refs); refs != "" {
		add(muted, refs)
	}
	if len(d.Parents) > 1 {
		add(muted, "Merge: changes compared with the first parent")
	}
	out = append(out, "")

	if len(d.Changes) == 0 {
		add(muted, "This commit changes no files.")
	}
	inPatch, inHunk := false, false
	for _, l := range d.Changes {
		style := text
		switch {
		case strings.HasPrefix(l, "diff --git "):
			inPatch, inHunk = true, false
			style = bold
		case !inPatch:
			// file summary
		case strings.HasPrefix(l, "@@"):
			inHunk = true
			style = hunk
		case !inHunk:
			style = muted // index, ---, +++ and mode lines
		case strings.HasPrefix(l, "+"):
			style = added
		case strings.HasPrefix(l, "-"):
			style = removed
		}
		add(style, l)
	}
	if d.Truncated {
		out = append(out, "")
		add(muted, "This commit is very large. Only the first part is shown.")
	}
	return out
}
