package app

// The dk bottom bar: every chip is a command from deckCommands and can be
// clicked. It also holds the short texts that belong to the panels around it.

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/avitaltamir/vibecommander/internal/theme"
)

// deckHitbox is the clickable column range of one bar chip, in screen cells.
type deckHitbox struct {
	id         string
	start, end int // [start, end)
}

// deckBarCommands lists the commands shown in the bar right now.
func (m Model) deckBarCommands() []deckCommand {
	var out []deckCommand
	for _, c := range deckCommands() {
		if c.inBar != nil && c.inBar(m) && c.isEnabled(m) {
			out = append(out, c)
		}
	}
	return out
}

// deckBarDropOrder is the order in which chips are left out when the bar is
// too narrow even with key-only chips. Help, Commands and Quit always stay:
// with those three, everything else can still be reached.
var deckBarDropOrder = []string{"commit", "stage", "prs", "push", "pull", "history", "git", "view", "files", "find", "preview"}

// deckBarUnlabelOrder is the order in which chips lose their label (the key
// stays) when the bar is too narrow. Commit has no key, so it keeps its label.
var deckBarUnlabelOrder = []string{"view", "files", "find", "git", "help", "stage", "palette", "prs", "pull", "push", "history", "quit", "preview"}

// deckBarLayout renders the chips and returns where each one sits.
// The bar has one cell of left padding (theme.StatusBarStyle), so chips start at x=1.
// When everything doesn't fit in maxWidth it writes "Ctrl+" as "^", then takes
// labels away one by one, then leaves out the least important chips.
func (m Model) deckBarLayout(maxWidth int) (string, []deckHitbox) {
	cmds := m.deckBarCommands()

	if bar, boxes, w := m.layoutChips(cmds, false, nil); w <= maxWidth {
		return bar, boxes
	}
	keyOnly := map[string]bool{}
	for _, id := range append([]string{""}, deckBarUnlabelOrder...) {
		keyOnly[id] = true
		if bar, boxes, w := m.layoutChips(cmds, true, keyOnly); w <= maxWidth {
			return bar, boxes
		}
	}
	for _, drop := range deckBarDropOrder {
		cmds = withoutCommand(cmds, drop)
		if bar, boxes, w := m.layoutChips(cmds, true, keyOnly); w <= maxWidth {
			return bar, boxes
		}
	}
	bar, boxes, _ := m.layoutChips(cmds, true, keyOnly)
	return bar, boxes
}

// layoutChips renders chips separated by two spaces and returns the total width.
// shortKeys writes "Ctrl+" as "^"; chips in keyOnly are drawn without a label.
func (m Model) layoutChips(cmds []deckCommand, shortKeys bool, keyOnly map[string]bool) (string, []deckHitbox, int) {
	var b strings.Builder
	var boxes []deckHitbox
	x := 1 // left padding of the bar
	for i, c := range cmds {
		if i > 0 {
			b.WriteString("  ")
			x += 2
		}
		active := c.active != nil && c.active(m)
		keyLabel := c.keyLabel
		if shortKeys {
			keyLabel = strings.Replace(keyLabel, "Ctrl+", "^", 1)
		}
		chip := renderDeckChip(keyLabel, c.short, active, keyOnly[c.id])
		w := lipgloss.Width(chip)
		boxes = append(boxes, deckHitbox{id: c.id, start: x, end: x + w})
		b.WriteString(chip)
		x += w
	}
	return b.String(), boxes, x - 1
}

func withoutCommand(cmds []deckCommand, id string) []deckCommand {
	out := cmds[:0:0]
	for _, c := range cmds {
		if c.id != id {
			out = append(out, c)
		}
	}
	return out
}

// renderDeckChip renders "F1 Help": the key as a filled tag, then the label.
// A command without a key is drawn as a single filled button.
func renderDeckChip(keyLabel, label string, active, keyOnly bool) string {
	keyStyle := lipgloss.NewStyle().
		Foreground(theme.VoidPurple).
		Background(theme.CyberCyan).
		Bold(true).
		Padding(0, 1)
	labelStyle := lipgloss.NewStyle().Foreground(theme.Silver)
	if active {
		keyStyle = keyStyle.Background(theme.MagentaBlaze)
		labelStyle = labelStyle.Foreground(theme.MagentaBlaze).Bold(true)
	}
	if keyLabel == "" {
		return keyStyle.Background(theme.MatrixGreen).Render(label)
	}
	if keyOnly {
		return keyStyle.Render(keyLabel)
	}
	return keyStyle.Render(keyLabel) + " " + labelStyle.Render(label)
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

// deckGitEmptyText explains why the Git panel lists no files.
func (m Model) deckGitEmptyText() string {
	switch {
	case m.gitStatusErr != nil:
		return "Couldn't read the changes. Trying again…"
	case m.gitStatus == nil:
		return "Reading changes…"
	}
	return "No changes. Everything is committed. F6 shows past commits."
}

// withWrapHint adds the word wrap key to the viewer's hints if it fits.
func (m Model) withWrapHint(hints string) string {
	full := hints + "  alt+z:wrap"
	if m.content.Wrap() {
		full = hints + "  alt+z:unwrap"
	}
	if lipgloss.Width(full) > m.layout.RightWidth-8 {
		return hints
	}
	return full
}

// deckBarCommandAt returns the command under screen column x of the bar.
func (m Model) deckBarCommandAt(x int) (string, bool) {
	_, boxes := m.deckBarLayout(m.layout.TotalWidth - 2)
	for _, b := range boxes {
		if x >= b.start && x < b.end {
			return b.id, true
		}
	}
	return "", false
}
