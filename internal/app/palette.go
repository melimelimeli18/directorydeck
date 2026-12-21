package app

// Command palette (dk only): Ctrl+P, type a few letters, Enter runs the command.
// It lists every command from deckCommands that can run right now.

import (
	"sort"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/avitaltamir/vibecommander/internal/theme"
)

const (
	paletteMaxRows = 10
	paletteWidth   = 60
)

// openPalette shows the palette with an empty query.
func (m Model) openPalette() (tea.Model, tea.Cmd) {
	m.showPalette = true
	m.showHelp = false
	m.paletteIndex = 0
	m.paletteInput = textinput.New()
	m.paletteInput.Prompt = ""
	m.paletteInput.Placeholder = "Type what you want to do…"
	m.paletteInput.CharLimit = 60
	cmd := m.paletteInput.Focus()
	return m, cmd
}

func (m Model) closePalette() Model {
	m.showPalette = false
	m.paletteInput.Blur()
	return m
}

// paletteMatches returns the enabled commands that match the query, best first.
func (m Model) paletteMatches() []deckCommand {
	query := strings.ToLower(strings.TrimSpace(m.paletteInput.Value()))

	type scored struct {
		c     deckCommand
		score int
		order int
	}
	var out []scored
	for i, c := range deckCommands() {
		if c.id == "palette" || !c.isEnabled(m) {
			continue
		}
		s := paletteScore(c, query)
		if s > 0 {
			out = append(out, scored{c, s, i})
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].score != out[b].score {
			return out[a].score > out[b].score
		}
		return out[a].order < out[b].order
	})

	cmds := make([]deckCommand, len(out))
	for i, s := range out {
		cmds[i] = s.c
	}
	return cmds
}

// paletteScore ranks how well a command matches the query (0 = no match).
// Every word of the query has to match the title, a keyword or the key.
func paletteScore(c deckCommand, query string) int {
	if query == "" {
		return 1
	}
	title := strings.ToLower(c.title)
	words := strings.ToLower(strings.Join(append([]string{c.short, c.keyLabel}, c.keywords...), " "))

	total := 0
	for _, q := range strings.Fields(query) {
		switch {
		case strings.HasPrefix(title, q):
			total += 100
		case containsWordPrefix(title, q):
			total += 60
		case containsWordPrefix(words, q):
			total += 50
		case strings.Contains(title, q) || strings.Contains(words, q):
			total += 20
		case isSubsequence(q, title):
			total += 5
		default:
			return 0
		}
	}
	return total
}

func containsWordPrefix(s, q string) bool {
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ':' || r == '(' || r == ')' }) {
		if strings.HasPrefix(w, q) {
			return true
		}
	}
	return false
}

func isSubsequence(q, s string) bool {
	i := 0
	for _, r := range s {
		if i < len(q) && rune(q[i]) == r {
			i++
		}
	}
	return i == len(q)
}

// handlePaletteKey handles keys while the palette is open.
func (m Model) handlePaletteKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	matches := m.paletteMatches()
	switch msg.String() {
	case "esc", "ctrl+p":
		return m.closePalette(), nil
	case "up", "ctrl+k":
		if m.paletteIndex > 0 {
			m.paletteIndex--
		}
		return m, nil
	case "down", "ctrl+j", "tab":
		if m.paletteIndex < min(len(matches), paletteMaxRows)-1 {
			m.paletteIndex++
		}
		return m, nil
	case "enter":
		if len(matches) == 0 {
			return m, nil
		}
		id := matches[min(m.paletteIndex, len(matches)-1)].id
		return m.closePalette().runDeckCommand(id)
	}

	var cmd tea.Cmd
	before := m.paletteInput.Value()
	m.paletteInput, cmd = m.paletteInput.Update(msg)
	if m.paletteInput.Value() != before {
		m.paletteIndex = 0 // new query: start from the best match
	}
	return m, cmd
}

// paletteBox renders the palette box (not yet centred) and the screen row
// offset, inside the box, of the first result.
func (m Model) paletteBox() (string, int) {
	width := min(paletteWidth, max(m.width-4, 20))
	inner := width - 4 // border + horizontal padding

	title := lipgloss.NewStyle().Foreground(theme.MagentaBlaze).Bold(true)
	prompt := lipgloss.NewStyle().Foreground(theme.CyberCyan).Bold(true)
	text := lipgloss.NewStyle().Foreground(theme.Silver)
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)
	keyS := lipgloss.NewStyle().Foreground(theme.ElectricYellow)
	selected := lipgloss.NewStyle().Foreground(theme.VoidPurple).Background(theme.CyberCyan).Bold(true)

	m.paletteInput.SetWidth(inner - 2)
	lines := []string{
		title.Render("Commands"),
		prompt.Render("› ") + m.paletteInput.View(),
		"",
	}
	firstRow := len(lines)

	matches := m.paletteMatches()
	if len(matches) == 0 {
		lines = append(lines, muted.Render("No command matches \""+m.paletteInput.Value()+"\"."))
	}
	for i, c := range matches {
		if i == paletteMaxRows {
			lines = append(lines, muted.Render("…more. Keep typing to narrow down."))
			break
		}
		name := c.title
		k := c.keyLabel
		gap := inner - lipgloss.Width(name) - lipgloss.Width(k) - 2
		if gap < 1 {
			k, gap = "", max(inner-lipgloss.Width(name)-2, 1)
		}
		row := " " + name + strings.Repeat(" ", gap) + k + " "
		if i == m.paletteIndex {
			lines = append(lines, selected.Render(row))
		} else {
			lines = append(lines, text.Render(" "+name)+strings.Repeat(" ", gap)+keyS.Render(k)+" ")
		}
	}
	lines = append(lines, "", muted.Render("↑↓ choose · Enter run · Esc close · or click"))

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.CyberCyan).
		Padding(0, 1).
		Width(width).
		Render(lipgloss.JoinVertical(lipgloss.Left, lines...))

	return box, 1 + firstRow // top border, then lines
}

// renderPalette renders the centred palette.
func (m Model) renderPalette() string {
	box, _ := m.paletteBox()
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

// paletteClick runs the clicked result; a click outside the box closes the palette.
func (m Model) paletteClick(x, y int) (tea.Model, tea.Cmd) {
	box, firstRow := m.paletteBox()
	ox, oy := m.overlayOrigin(box)
	w, h := lipgloss.Width(box), lipgloss.Height(box)
	if x < ox || x >= ox+w || y < oy || y >= oy+h {
		return m.closePalette(), nil
	}
	matches := m.paletteMatches()
	i := y - oy - firstRow
	if i < 0 || i >= min(len(matches), paletteMaxRows) {
		return m, nil
	}
	return m.closePalette().runDeckCommand(matches[i].id)
}
