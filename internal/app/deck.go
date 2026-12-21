package app

// DirectoryDeck (dk) mode.
//
// dk runs the same app as vc with three differences:
//   - every main action is shown in a bottom bar with its F-key and can be clicked,
//   - the help overlay is grouped by task instead of being a key list,
//   - the AI pane is turned off, because agents run in Herdr next to dk.

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/avitaltamir/vibecommander/internal/theme"
)

// Options configures the application.
type Options struct {
	// Deck turns on DirectoryDeck mode (the dk binary).
	Deck bool
}

// deckActionID identifies an action in the dk action bar.
type deckActionID int

const (
	deckActionHelp deckActionID = iota
	deckActionFiles
	deckActionView
	deckActionGit
	deckActionQuit
)

// deckAction is one entry of the action bar.
type deckAction struct {
	id     deckActionID
	key    string          // label shown on the key chip, e.g. "F1"
	label  string          // what the action does, e.g. "Help"
	press  tea.KeyPressMsg // key press that a click is translated into
	active bool            // highlighted because it is the current state
}

// deckHitbox is the clickable column range of one action, in screen cells.
type deckHitbox struct {
	id         deckActionID
	start, end int // [start, end)
}

// deckKeyMap adds F-keys to the default bindings and disables the AI keys.
func deckKeyMap(k KeyMap) KeyMap {
	k.Help = addKey(k.Help, "f1", "F1", "help")
	k.FocusTree = addKey(k.FocusTree, "f2", "F2", "files")
	k.FocusContent = addKey(k.FocusContent, "f3", "F3", "view")
	k.ToggleGitPanel = addKey(k.ToggleGitPanel, "f4", "F4", "git")
	k.Quit = addKey(k.Quit, "f10", "F10", "quit")

	// No AI pane in dk: agents run in Herdr. Disabled bindings never match.
	k.LaunchAI.SetEnabled(false)
	k.SelectAI.SetEnabled(false)
	return k
}

// addKey returns b with one more key, and uses that key for the help text.
func addKey(b key.Binding, k, helpKey, helpDesc string) key.Binding {
	return key.NewBinding(
		key.WithKeys(append(b.Keys(), k)...),
		key.WithHelp(helpKey, helpDesc),
	)
}

// deckActions lists the actions shown in the bar, in order.
// Only actions that work right now are listed: no buttons for features that don't exist yet.
func (m Model) deckActions() []deckAction {
	actions := []deckAction{
		{id: deckActionHelp, key: "F1", label: "Help", press: tea.KeyPressMsg{Code: tea.KeyF1}, active: m.showHelp},
		{id: deckActionFiles, key: "F2", label: "Files", press: tea.KeyPressMsg{Code: tea.KeyF2}, active: m.focus == PanelFileTree},
		{id: deckActionView, key: "F3", label: "View", press: tea.KeyPressMsg{Code: tea.KeyF3}, active: m.focus == PanelContent},
	}
	if m.isGitRepo {
		actions = append(actions, deckAction{
			id: deckActionGit, key: "F4", label: "Git", press: tea.KeyPressMsg{Code: tea.KeyF4}, active: m.gitPanelVisible,
		})
	}
	actions = append(actions, deckAction{
		id: deckActionQuit, key: "F10", label: "Quit", press: tea.KeyPressMsg{Code: tea.KeyF10},
	})
	return actions
}

// deckBarLayout renders the action chips and returns where each one sits.
// The bar has one cell of left padding (theme.StatusBarStyle), so chips start at x=1.
// When the full labels don't fit in maxWidth, it falls back to key-only chips.
func (m Model) deckBarLayout(maxWidth int) (string, []deckHitbox) {
	actions := m.deckActions()
	for _, compact := range []bool{false, true} {
		var b strings.Builder
		var boxes []deckHitbox
		x := 1 // left padding of the bar
		for i, a := range actions {
			if i > 0 {
				b.WriteString("  ")
				x += 2
			}
			chip := renderDeckChip(a, compact)
			w := lipgloss.Width(chip)
			boxes = append(boxes, deckHitbox{id: a.id, start: x, end: x + w})
			b.WriteString(chip)
			x += w
		}
		if x-1 <= maxWidth || compact {
			return b.String(), boxes
		}
	}
	return "", nil
}

// renderDeckChip renders "F1 Help" with the key as a filled tag.
func renderDeckChip(a deckAction, compact bool) string {
	keyStyle := lipgloss.NewStyle().
		Foreground(theme.VoidPurple).
		Background(theme.CyberCyan).
		Bold(true).
		Padding(0, 1)
	labelStyle := lipgloss.NewStyle().Foreground(theme.Silver)
	if a.active {
		keyStyle = keyStyle.Background(theme.MagentaBlaze)
		labelStyle = labelStyle.Foreground(theme.MagentaBlaze).Bold(true)
	}
	if compact {
		return keyStyle.Render(a.key)
	}
	return keyStyle.Render(a.key) + " " + labelStyle.Render(a.label)
}

// renderActionBar renders the dk bottom bar: actions on the left, branch on the right.
func (m Model) renderActionBar() string {
	width := m.layout.TotalWidth
	style := theme.StatusBarStyle.Width(width)
	inner := width - 2 // left and right padding

	branch := m.deckBranchInfo()
	chips, _ := m.deckBarLayout(inner)

	gap := inner - lipgloss.Width(chips) - lipgloss.Width(branch)
	if gap < 1 {
		// Not enough room for both: the actions matter more than the branch name.
		branch = ""
		gap = max(inner-lipgloss.Width(chips), 0)
	}
	return style.Render(chips + strings.Repeat(" ", gap) + branch)
}

// deckBranchInfo shows branch, uncommitted changes and ahead/behind.
func (m Model) deckBranchInfo() string {
	if !m.isGitRepo || m.gitStatus == nil || m.gitStatus.Branch == "" {
		return ""
	}
	s := lipgloss.NewStyle().Foreground(theme.MagentaBlaze).Render(theme.GitBranchIcon) +
		lipgloss.NewStyle().Foreground(theme.CyberCyan).Render(" "+m.gitStatus.Branch)
	if m.gitStatus.IsDirty {
		s += lipgloss.NewStyle().Foreground(theme.ElectricYellow).Render(" ● changes")
	}
	if m.gitStatus.Ahead > 0 {
		s += lipgloss.NewStyle().Foreground(theme.MatrixGreen).Render(" ↑" + itoa(m.gitStatus.Ahead))
	}
	if m.gitStatus.Behind > 0 {
		s += lipgloss.NewStyle().Foreground(theme.NeonRed).Render(" ↓" + itoa(m.gitStatus.Behind))
	}
	return s
}

// deckActionAt returns the action under screen column x of the bar.
func (m Model) deckActionAt(x int) (deckActionID, bool) {
	_, boxes := m.deckBarLayout(m.layout.TotalWidth - 2)
	for _, b := range boxes {
		if x >= b.start && x < b.end {
			return b.id, true
		}
	}
	return 0, false
}

// runDeckAction runs a clicked action by replaying its key press,
// so a click and a key press always do exactly the same thing.
func (m Model) runDeckAction(id deckActionID) (tea.Model, tea.Cmd) {
	for _, a := range m.deckActions() {
		if a.id == id {
			return m.Update(a.press)
		}
	}
	return m, nil
}

// renderDeckHelp renders help grouped by what you want to do.
func (m Model) renderDeckHelp() string {
	title := lipgloss.NewStyle().Foreground(theme.MagentaBlaze).Bold(true)
	head := lipgloss.NewStyle().Foreground(theme.CyberCyan).Bold(true)
	keyS := lipgloss.NewStyle().Foreground(theme.ElectricYellow).Bold(true).Width(14)
	text := lipgloss.NewStyle().Foreground(theme.Silver)
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)

	row := func(k, desc string) string { return keyS.Render(k) + text.Render(desc) }

	lines := []string{
		title.Render("DIRECTORYDECK · what you can do"),
		"",
		head.Render("Look around"),
		row("F2", "Go to the file list"),
		row("Enter", "Open the selected file"),
		row("F3", "Go to the viewer (press again for full screen)"),
		row("/", "Search files, or text inside the open file"),
		"",
		head.Render("Review and save changes"),
		row("F4", "Show or hide the Git panel"),
		row("Space", "Stage or unstage the selected file"),
		row("c", "Commit staged files (in the Git panel)"),
		"",
		head.Render("Layout"),
		row("Alt+[  Alt+]", "Make the file list narrower or wider"),
		row("Alt+T", "Change theme"),
		row("Alt+3", "Show or hide a terminal"),
		"",
		muted.Render("Everything in the bottom bar can be clicked."),
		muted.Render("F1 or any key closes this help · F10 quits."),
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.CyberCyan).
		Padding(1, 3).
		Render(lipgloss.JoinVertical(lipgloss.Left, lines...))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

// renderDeckQuitDialog renders the dk quit confirmation.
func (m Model) renderDeckQuitDialog() string {
	text := lipgloss.NewStyle().Foreground(theme.Silver)
	keyS := lipgloss.NewStyle().Foreground(theme.VoidPurple).Background(theme.CyberCyan).Bold(true).Padding(0, 1)

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.MagentaBlaze).
		Padding(1, 4).
		Render(lipgloss.JoinVertical(lipgloss.Center,
			lipgloss.NewStyle().Foreground(theme.MagentaBlaze).Bold(true).Render("Quit DirectoryDeck?"),
			"",
			keyS.Render("Enter")+text.Render(" Quit    ")+keyS.Render("Esc")+text.Render(" Stay"),
		))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
