package app

// "Search text in files" (dk only, F5).
//
// Type a word: results are grouped by file. Each file name is followed by
// the lines inside it that contain the word, with the word highlighted.
// Enter or a click opens the file at that line in the viewer.

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/avitaltamir/vibecommander/internal/components/content"
	"github.com/avitaltamir/vibecommander/internal/search"
	"github.com/avitaltamir/vibecommander/internal/theme"
)

const (
	findMinQuery  = 2
	findLimit     = 500
	findDebounce  = 200 * time.Millisecond
	findTimeout   = 15 * time.Second
	findFixedRows = 3 // status, input and blank line above the results
)

// findDebounceMsg fires after typing pauses; seq ties it to one query.
type findDebounceMsg struct{ seq int }

// findResultMsg carries the result of one search.
type findResultMsg struct {
	seq   int
	query string
	res   search.Result
	err   error
}

// findRow is one visible line of the results: a file header (match == -1)
// or one matching line of that file.
type findRow struct {
	file, match int
}

// toggleFind is F5: open the panel, go to it if it is open but not focused,
// or close it.
func (m Model) toggleFind() (tea.Model, tea.Cmd) {
	if m.showFind && m.sidePanelFocused() {
		return m.leaveSidePanel()
	}
	return m.openFind()
}

// openFind shows the search panel. The previous query and results are kept.
func (m Model) openFind() (tea.Model, tea.Cmd) {
	if !m.findReady {
		m.findInput = textinput.New()
		m.findInput.Prompt = ""
		m.findInput.Placeholder = "Type text to find in all files…"
		m.findInput.CharLimit = 120
		m.findReady = true
	}
	m, focusCmd := m.enterSidePanel()
	m.history.show = false
	m.showFind = true
	return m, tea.Batch(focusCmd, m.findInput.Focus())
}

// findRows flattens the results into header and match rows.
func (m Model) findRows() []findRow {
	var rows []findRow
	for fi, f := range m.findRes.Files {
		rows = append(rows, findRow{file: fi, match: -1})
		for mi := range f.Matches {
			rows = append(rows, findRow{file: fi, match: mi})
		}
	}
	return rows
}

// findVisibleRows is how many result rows fit in the panel.
func (m Model) findVisibleRows() int {
	return max(m.sideInnerHeight()-findFixedRows, 1)
}

// handleFindKey handles keys while the panel is open.
func (m Model) handleFindKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	rows := m.findRows()
	switch msg.String() {
	case "esc":
		return m.leaveSidePanel()
	case "up", "ctrl+k":
		m.findSel = m.nextMatchRow(rows, m.findSel, -1)
		m = m.findKeepVisible()
		return m, nil
	case "down", "ctrl+j", "tab":
		m.findSel = m.nextMatchRow(rows, m.findSel, +1)
		m = m.findKeepVisible()
		return m, nil
	case "pgup":
		for range m.findVisibleRows() {
			m.findSel = m.nextMatchRow(rows, m.findSel, -1)
		}
		m = m.findKeepVisible()
		return m, nil
	case "pgdown":
		for range m.findVisibleRows() {
			m.findSel = m.nextMatchRow(rows, m.findSel, +1)
		}
		m = m.findKeepVisible()
		return m, nil
	case "enter":
		return m.openFindRow(m.findSel)
	}

	before := m.findInput.Value()
	var cmd tea.Cmd
	m.findInput, cmd = m.findInput.Update(msg)
	if m.findInput.Value() == before {
		return m, cmd
	}

	// New query: wait for typing to pause, then search.
	m.findSeq++
	if len([]rune(strings.TrimSpace(m.findInput.Value()))) < findMinQuery {
		m.findSearching = false
		m.findRes = search.Result{}
		m.findErr = nil
		m.findQuery = ""
		return m, cmd
	}
	m.findSearching = true
	seq := m.findSeq
	return m, tea.Batch(cmd, tea.Tick(findDebounce, func(time.Time) tea.Msg { return findDebounceMsg{seq: seq} }))
}

// nextMatchRow moves from row i to the next match row in direction dir.
// It stays put when there is no match row that way.
func (m Model) nextMatchRow(rows []findRow, i, dir int) int {
	for j := i + dir; j >= 0 && j < len(rows); j += dir {
		if rows[j].match >= 0 {
			return j
		}
	}
	return i
}

// findKeepVisible scrolls so the selected row (and its file name) can be seen.
func (m Model) findKeepVisible() Model {
	visible := m.findVisibleRows()
	if m.findSel-1 < m.findTop {
		m.findTop = max(m.findSel-1, 0) // show the file header above the first match too
	}
	if m.findSel >= m.findTop+visible {
		m.findTop = m.findSel - visible + 1
	}
	return m
}

// runFind starts the search for the current query.
func (m Model) runFind() tea.Cmd {
	seq, root := m.findSeq, m.workDir
	query := strings.TrimSpace(m.findInput.Value())
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), findTimeout)
		defer cancel()
		res, err := search.Text(ctx, root, query, findLimit)
		return findResultMsg{seq: seq, query: query, res: res, err: err}
	}
}

// applyFindResult shows a finished search, unless a newer one was started.
func (m Model) applyFindResult(msg findResultMsg) Model {
	if msg.seq != m.findSeq {
		return m // stale: the user kept typing
	}
	m.findSearching = false
	m.findErr = msg.err
	m.findRes = msg.res
	m.findQuery = msg.query
	m.findTop = 0
	m.findSel = 0
	if rows := m.findRows(); len(rows) > 1 {
		m.findSel = 1 // first match of the first file
	}
	return m
}

// openFindRow opens the file of row i at its line. A header row opens the
// file at its first match.
func (m Model) openFindRow(i int) (tea.Model, tea.Cmd) {
	rows := m.findRows()
	if i < 0 || i >= len(rows) {
		return m, nil
	}
	r := rows[i]
	f := m.findRes.Files[r.file]
	mi := max(r.match, 0)
	if mi >= len(f.Matches) {
		return m, nil
	}
	path := filepath.Join(m.workDir, filepath.FromSlash(f.Path))
	line, query := f.Matches[mi].Line, m.findQuery

	m.findSel = i
	m = m.hideSidePanel()
	nm, focusCmd := m.setFocus(PanelContent)
	return nm, tea.Batch(focusCmd, func() tea.Msg {
		return content.OpenFileAtMsg{Path: path, Line: line, Highlight: query}
	})
}

// findStatus is the short text at the top right of the panel.
func (m Model) findStatus() string {
	q := strings.TrimSpace(m.findInput.Value())
	switch {
	case len([]rune(q)) < findMinQuery:
		return fmt.Sprintf("Type at least %d characters", findMinQuery)
	case m.findSearching:
		return "Searching…"
	case m.findErr != nil:
		return "Search failed. Try again."
	case m.findRes.Total == 0:
		return "No matches"
	}
	s := plural(m.findRes.Total, "match", "matches") + " in " + plural(len(m.findRes.Files), "file", "files")
	if m.findRes.Truncated {
		s += fmt.Sprintf(" · showing the first %d", findLimit)
	}
	return s
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

const findHints = "↑↓:choose  enter:open  esc:close"

// findLines renders the text of the panel, one string per row.
func (m Model) findLines() []string {
	inner := m.sideInnerWidth()

	prompt := lipgloss.NewStyle().Foreground(theme.CyberCyan).Bold(true)
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)
	fileS := lipgloss.NewStyle().Foreground(theme.CyberCyan).Bold(true)
	lineNo := lipgloss.NewStyle().Foreground(theme.DimPurple)
	text := lipgloss.NewStyle().Foreground(theme.Silver)
	hit := lipgloss.NewStyle().Foreground(theme.ElectricYellow).Bold(true).Underline(true)
	selected := lipgloss.NewStyle().Foreground(theme.VoidPurple).Background(theme.CyberCyan).Bold(true)

	m.findInput.SetWidth(max(inner-3, 1)) // prompt and cursor
	lines := []string{
		m.sideHead(muted.Render(m.findStatus())),
		prompt.Render("› ") + m.findInput.View(),
		"",
	}

	note := func(s string) {
		for _, l := range strings.Split(ansi.Wrap(s, inner, ""), "\n") {
			lines = append(lines, muted.Render(l))
		}
	}

	rows := m.findRows()
	visible := m.findVisibleRows()
	q := strings.TrimSpace(m.findInput.Value())
	switch {
	case len(rows) == 0 && !m.findSearching && m.findErr == nil && len([]rune(q)) >= findMinQuery:
		note("No file contains \"" + q + "\".")
	case len(rows) == 0 && len([]rune(q)) < findMinQuery:
		note("Results show each file, with its matching lines below it.")
	}

	for i := m.findTop; i < len(rows) && i < m.findTop+visible; i++ {
		r := rows[i]
		f := m.findRes.Files[r.file]
		if r.match < 0 {
			name := ansi.Truncate(f.Path, inner-8, "…")
			lines = append(lines, fileS.Render(name)+muted.Render(fmt.Sprintf("  (%d)", len(f.Matches))))
			continue
		}
		mt := f.Matches[r.match]
		num := fmt.Sprintf("%6d  ", mt.Line)
		snippet := findSnippet(mt.Text, m.findQuery, inner-lipgloss.Width(num))
		if i == m.findSel {
			row := num + snippet
			row += strings.Repeat(" ", max(inner-lipgloss.Width(row), 0))
			lines = append(lines, selected.Render(row))
			continue
		}
		lines = append(lines, lineNo.Render(num)+highlightAll(snippet, m.findQuery, text, hit))
	}

	return lines
}

// findClick opens the result on the clicked row.
func (m Model) findClick(row int) (tea.Model, tea.Cmd) {
	i := row - findFixedRows
	if i < 0 || i >= m.findVisibleRows() {
		return m, nil
	}
	return m.openFindRow(m.findTop + i)
}

// findWheel scrolls the results.
func (m Model) findWheel(msg tea.MouseWheelMsg) Model {
	maxTop := max(len(m.findRows())-m.findVisibleRows(), 0)
	switch msg.Mouse().Button {
	case tea.MouseWheelUp:
		m.findTop = max(m.findTop-3, 0)
	case tea.MouseWheelDown:
		m.findTop = min(m.findTop+3, maxTop)
	}
	return m
}

// findSnippet cleans a line for display and cuts it to width, keeping the
// first match visible.
func findSnippet(line, query string, width int) string {
	line = cleanLine(line)
	if width <= 1 {
		return ""
	}
	if ansi.StringWidth(line) <= width {
		return line
	}
	col := search.MatchColumn(line, query)
	start := 0
	if col > width/2 {
		start = col - width/3
		// Don't cut a multi-byte character in half.
		for start > 0 && !utf8Start(line[start]) {
			start--
		}
		line = "…" + line[start:]
	}
	return ansi.Truncate(line, width, "…")
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

// cleanLine replaces tabs and drops control characters so a file can't
// break the layout or send escape codes to the terminal.
func cleanLine(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString("  ")
		case unicode.IsControl(r):
			// skip
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimRight(b.String(), " ")
}

// highlightAll styles every case-insensitive occurrence of query in s.
func highlightAll(s, query string, base, hit lipgloss.Style) string {
	if query == "" {
		return base.Render(s)
	}
	lower, q := strings.ToLower(s), strings.ToLower(query)
	if len(lower) != len(s) {
		// Lower-casing changed byte lengths (rare scripts): skip highlighting.
		return base.Render(s)
	}
	var b strings.Builder
	for {
		i := strings.Index(lower, q)
		if i < 0 {
			b.WriteString(base.Render(s))
			return b.String()
		}
		b.WriteString(base.Render(s[:i]))
		b.WriteString(hit.Render(s[i : i+len(q)]))
		s, lower = s[i+len(q):], lower[i+len(q):]
	}
}
