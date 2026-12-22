package app

// Side panel (dk only).
//
// "Search text in files" (F5), "Commit history" (F6), "Pull requests" (F7), pull (F8)
// and push (F9) // are shown in place of
// the viewer, on the right. The file list, the Git panel and the bottom bar
// stay visible and usable. The panel has the keyboard while the right side is
// focused; opening a file from anywhere brings the viewer back.

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/avitaltamir/vibecommander/internal/theme"
)

func (m Model) sidePanelOpen() bool {
	return m.deck && (m.showFind || m.history.show || m.prs.show || m.sync.show)
}

func (m Model) sidePanelFocused() bool {
	return m.sidePanelOpen() && m.focus == PanelContent
}

// enterSidePanel focuses the right side for a panel that is about to open, and
// remembers where to go back to.
func (m Model) enterSidePanel() (Model, tea.Cmd) {
	if !m.sidePanelOpen() {
		m.sideReturn = m.focus
	}
	if m.fullscreen != PanelNone {
		m.fullscreen = PanelNone
		m = m.updateSizes()
	}
	m.showHelp = false
	if m.focus == PanelContent {
		return m, nil
	}
	return m.setFocus(PanelContent)
}

// hideSidePanel shows the viewer again and leaves the focus alone.
func (m Model) hideSidePanel() Model {
	m.showFind = false
	if m.findReady {
		m.findInput.Blur()
	}
	m.history.show = false
	m.history.commit = nil
	m.prs.show = false
	m.prs.open = nil
	m.sync.show = false
	m.sideNotice = ""
	return m
}

// leaveSidePanel closes the panel and goes back to where the user came from.
func (m Model) leaveSidePanel() (tea.Model, tea.Cmd) {
	wasFocused := m.sidePanelFocused()
	m = m.hideSidePanel()
	target := m.sideReturn
	if (target == PanelGitPanel && !m.gitPanelVisible) || (target == PanelMiniBuffer && !m.miniVisible) {
		target = PanelFileTree
	}
	if !wasFocused || target == PanelContent {
		return m, nil
	}
	return m.setFocus(target)
}

// sidePanelPassesKey reports keys that keep their normal meaning while the
// panel has the keyboard.
func sidePanelPassesKey(k string) bool {
	switch k {
	case "f1", "f2", "f4", "f5", "f6", "f7", "f8", "f9", "ctrl+p", "ctrl+q",
		"alt+1", "alt+3", "alt+g", "alt+t", "alt+z", "alt+[", "alt+]":
		return true
	}
	return false
}

func (m Model) handleSidePanelKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.sideNotice = ""
	if k := msg.String(); k == "f3" || k == "alt+2" {
		return m.hideSidePanel(), nil // "go to the viewer"
	}
	switch {
	case m.history.show:
		return m.handleHistoryKey(msg)
	case m.prs.show:
		return m.handlePRKey(msg)
	case m.sync.show:
		return m.handleSyncKey(msg)
	}
	return m.handleFindKey(msg)
}

// Size of the text area: borders, then one cell of padding left and right.
func (m Model) sideInnerWidth() int  { return max(m.layout.RightWidth-4, 1) }
func (m Model) sideInnerHeight() int { return max(m.layout.MainHeight-2, 1) }

// sideCloseLabel is the clickable close button at the right of the first row.
func (m Model) sideCloseLabel() string {
	if m.sideInnerWidth() < 40 {
		return "✕"
	}
	return "✕ Close"
}

// sideHead renders the first row: text on the left, the close button right.
func (m Model) sideHead(left string) string {
	inner, label := m.sideInnerWidth(), m.sideCloseLabel()
	left = ansi.Truncate(left, max(inner-ansi.StringWidth(label)-1, 0), "…")
	gap := max(inner-ansi.StringWidth(left)-ansi.StringWidth(label), 0)
	return left + strings.Repeat(" ", gap) +
		lipgloss.NewStyle().Foreground(theme.CyberCyan).Render(label)
}

// sideButton is a clickable action on the second row of a side panel.
// A click replays its key.
type sideButton struct {
	key             tea.KeyPressMsg
	keyLabel, label string
	active          bool
}

// sideButtons are the buttons of the open panel.
func (m Model) sideButtons() []sideButton {
	switch {
	case m.history.show:
		return m.historyButtons()
	case m.prs.show:
		return m.prButtons()
	case m.sync.show:
		return m.syncButtons()
	}
	return nil
}

// renderSideButtons renders the buttons and returns where each one sits.
// When they don't fit, only the keys are shown.
func renderSideButtons(buttons []sideButton, maxWidth int) (string, []deckHitbox) {
	for _, keyOnly := range []bool{false, true} {
		var chips []string
		var boxes []deckHitbox
		x := 0
		for _, b := range buttons {
			chip := renderDeckChip(b.keyLabel, b.label, b.active, keyOnly)
			w := ansi.StringWidth(chip)
			chips = append(chips, chip)
			boxes = append(boxes, deckHitbox{start: x, end: x + w})
			x += w + 2
		}
		if x-2 <= maxWidth {
			return strings.Join(chips, "  "), boxes
		}
	}
	return "", nil
}

// renderSidePanel renders the right side while the panel is open.
func (m Model) renderSidePanel() string {
	title, hints, lines := "SEARCH TEXT", findHints, m.findLines()
	switch {
	case m.history.show:
		title, hints, lines = "COMMIT HISTORY", m.historyHints(), m.historyLines()
	case m.prs.show:
		title, hints, lines = "PULL REQUESTS", m.prHints(), m.prLines()
	case m.sync.show:
		title, hints, lines = strings.ToUpper(m.syncVerb()), m.syncHints(), m.syncLines()
	}
	focused := m.focus == PanelContent
	if !focused {
		hints = ""
	}
	return theme.RenderPanelWithTitle(
		" "+strings.Join(lines, "\n "),
		theme.PanelTitleOptions{
			Title:         ansi.Truncate(title, max(m.layout.RightWidth-8, 0), "…"),
			ScrollPercent: -1,
			BottomHints:   ansi.Truncate(hints, max(m.layout.RightWidth-8, 0), "…"),
		},
		m.layout.RightWidth, m.layout.MainHeight, focused,
	)
}

// sidePanelClick focuses the panel and handles a click at screen position x, y.
func (m Model) sidePanelClick(x, y int) (tea.Model, tea.Cmd) {
	m.sideNotice = ""
	var focusCmd tea.Cmd
	if m.focus != PanelContent {
		m, focusCmd = m.setFocus(PanelContent)
	}
	px, py, _, _ := m.layout.RightPanelBounds()
	col, row := x-px-2, y-py-1 // border and padding, border
	if row < 0 || row >= m.sideInnerHeight() {
		return m, focusCmd
	}
	if row == 1 {
		_, boxes := renderSideButtons(m.sideButtons(), m.sideInnerWidth())
		for i, b := range boxes {
			if col >= b.start && col < b.end {
				nm, cmd := m.handleSidePanelKey(m.sideButtons()[i].key)
				return nm, tea.Batch(focusCmd, cmd)
			}
		}
	}
	var nm tea.Model
	var cmd tea.Cmd
	switch {
	case row == 0 && col >= m.sideInnerWidth()-ansi.StringWidth(m.sideCloseLabel()):
		nm, cmd = m.leaveSidePanel()
	case m.history.show:
		nm, cmd = m.historyClick(row)
	case m.prs.show:
		nm, cmd = m.prClick(row)
	case m.sync.show:
		nm = m // only the buttons can be clicked
	default:
		nm, cmd = m.findClick(row)
	}
	return nm, tea.Batch(focusCmd, cmd)
}

func (m Model) sidePanelWheel(msg tea.MouseWheelMsg) Model {
	by := 0
	switch msg.Mouse().Button {
	case tea.MouseWheelUp:
		by = -1
	case tea.MouseWheelDown:
		by = 1
	}
	switch {
	case m.history.show:
		return m.historyWheel(msg)
	case m.prs.show:
		return m.prWheel(by)
	case m.sync.show:
		return m.scrollSync(3 * by)
	}
	return m.findWheel(msg)
}

// sideText renders one line of text, wrapped to the panel width.
func sideText(style lipgloss.Style, s string, inner int) []string {
	var out []string
	for _, l := range strings.Split(ansi.Wrap(cleanLine(s), inner, ""), "\n") {
		out = append(out, style.Render(l))
	}
	return out
}
