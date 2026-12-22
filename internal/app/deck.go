package app

// DirectoryDeck (dk) mode.
//
// dk runs the same app as vc, with these differences:
//   - every main action is in a bottom bar, labelled with its key, and can be clicked,
//   - Ctrl+P opens a command palette: type a word ("push", "simpan") and press Enter,
//   - help is grouped by task instead of being a key list,
//   - the AI pane is turned off, because agents run in Herdr next to dk.
//
// The bar, the palette and the click handling all read from one command list
// (deckCommands), so they can never disagree about what exists.

import (
	"math"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/avitaltamir/vibecommander/internal/components/gitpanel"
	"github.com/avitaltamir/vibecommander/internal/theme"
)

// Options configures the application.
type Options struct {
	// Deck turns on DirectoryDeck mode (the dk binary).
	Deck bool
}

// deckCommand is one thing the user can do. It shows up in the palette when
// enabled, and in the bottom bar too when inBar says so.
type deckCommand struct {
	id       string
	title    string   // palette text, e.g. "Show or hide Git panel"
	short    string   // bar label, e.g. "Git"
	keyLabel string   // key shown on the chip, e.g. "F4"; empty for click/palette-only
	keywords []string // extra words the palette matches, English and Indonesian

	enabled func(m Model) bool // nil = always
	inBar   func(m Model) bool // nil = never
	active  func(m Model) bool // highlighted in the bar
	run     func(m Model) (tea.Model, tea.Cmd)
}

func (c deckCommand) isEnabled(m Model) bool { return c.enabled == nil || c.enabled(m) }

// pressKey runs a command by replaying its key press, so a click,
// a palette pick and a key press always do exactly the same thing.
func pressKey(k tea.KeyPressMsg) func(Model) (tea.Model, tea.Cmd) {
	return func(m Model) (tea.Model, tea.Cmd) { return m.Update(k) }
}

func always(Model) bool      { return true }
func inRepo(m Model) bool    { return m.isGitRepo }
func hasStaged(m Model) bool { return m.isGitRepo && m.gitPanel.StagedCount() > 0 }
func canStage(m Model) bool {
	return m.isGitRepo && (m.focus == PanelFileTree || m.focus == PanelGitPanel)
}

// deckCommands is the single list of dk commands, in bar order.
func deckCommands() []deckCommand {
	return []deckCommand{
		{
			id: "help", title: "Help: what can I do here?", short: "Help", keyLabel: "F1",
			keywords: []string{"keys", "shortcuts", "bantuan", "tolong"},
			inBar:    always, active: func(m Model) bool { return m.showHelp },
			run: pressKey(tea.KeyPressMsg{Code: tea.KeyF1}),
		},
		{
			id: "files", title: "Go to the file list", short: "Files", keyLabel: "F2",
			keywords: []string{"tree", "folder", "browse", "berkas", "daftar"},
			inBar:    always, active: func(m Model) bool { return m.focus == PanelFileTree },
			run: pressKey(tea.KeyPressMsg{Code: tea.KeyF2}),
		},
		{
			id: "view", title: "Go to the viewer (again for full screen)", short: "View", keyLabel: "F3",
			keywords: []string{"open", "read", "fullscreen", "lihat", "baca"},
			inBar:    always, active: func(m Model) bool { return m.focus == PanelContent && !m.sidePanelOpen() },
			run: pressKey(tea.KeyPressMsg{Code: tea.KeyF3}),
		},
		{
			id: "git", title: "Show or hide the Git panel", short: "Git", keyLabel: "F4",
			keywords: []string{"changes", "status", "diff", "perubahan"},
			enabled:  inRepo, inBar: inRepo, active: func(m Model) bool { return m.gitPanelVisible },
			run: pressKey(tea.KeyPressMsg{Code: tea.KeyF4}),
		},
		{
			id: "stage", title: "Stage or unstage the selected file", short: "Stage", keyLabel: "Space",
			keywords: []string{"add", "unstage", "tambah", "pilih"},
			enabled:  canStage, inBar: canStage,
			run: pressKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}),
		},
		{
			id: "commit", title: "Commit staged files", short: "Commit",
			keywords: []string{"save", "message", "simpan", "komit"},
			enabled:  hasStaged, inBar: hasStaged,
			run: func(m Model) (tea.Model, tea.Cmd) {
				return m.Update(gitpanel.OpenCommitMsg{})
			},
		},
		{
			id: "find", title: "Search text in all files", short: "Find", keyLabel: "F5",
			keywords: []string{"grep", "find in files", "content", "text", "cari teks", "isi"},
			inBar:    always, active: func(m Model) bool { return m.showFind },
			run: func(m Model) (tea.Model, tea.Cmd) { return m.toggleFind() },
		},
		{
			id: "history", title: "Show commit history (tree with messages)", short: "Commit History", keyLabel: "F6",
			keywords: []string{"log", "graph", "branches", "riwayat", "pohon", "pesan"},
			enabled:  inRepo, inBar: inRepo, active: func(m Model) bool { return m.history.show },
			run: func(m Model) (tea.Model, tea.Cmd) { return m.toggleHistory() },
		},
		{
			id: "search", title: "Search files by name", keyLabel: "/",
			keywords: []string{"filter", "file name", "cari", "nama file"},
			run: func(m Model) (tea.Model, tea.Cmd) {
				nm, cmd := m.setFocus(PanelFileTree)
				nm2, cmd2 := nm.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
				return nm2, tea.Batch(cmd, cmd2)
			},
		},
		{
			id: "terminal", title: "Show or hide a terminal", keyLabel: "Alt+3",
			keywords: []string{"shell", "console", "command line"},
			run:      pressKey(tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt}),
		},
		{
			id: "theme", title: "Change theme", keyLabel: "Alt+T",
			keywords: []string{"color", "colour", "dark", "tema", "warna"},
			run:      pressKey(tea.KeyPressMsg{Code: 't', Mod: tea.ModAlt}),
		},
		{
			id: "wrap", title: "Wrap long lines to the panel width (on/off)", keyLabel: "Alt+Z",
			keywords: []string{"word wrap", "unwrap", "bungkus", "lipat", "baris panjang"},
			run:      pressKey(tea.KeyPressMsg{Code: 'z', Mod: tea.ModAlt}),
		},
		{
			id: "wider", title: "Make the file list wider", keyLabel: "Alt+]",
			keywords: []string{"resize", "panel", "lebar"},
			run:      pressKey(tea.KeyPressMsg{Code: ']', Mod: tea.ModAlt}),
		},
		{
			id: "narrower", title: "Make the file list narrower", keyLabel: "Alt+[",
			keywords: []string{"resize", "panel", "sempit"},
			run:      pressKey(tea.KeyPressMsg{Code: '[', Mod: tea.ModAlt}),
		},
		{
			id: "palette", title: "Find a command", short: "Commands", keyLabel: "Ctrl+P",
			inBar: always,
			run:   func(m Model) (tea.Model, tea.Cmd) { return m.openPalette() },
		},
		{
			id: "quit", title: "Quit DirectoryDeck", short: "Quit", keyLabel: "Ctrl+Q",
			keywords: []string{"exit", "close", "keluar", "tutup"},
			inBar:    always,
			run:      pressKey(tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl}),
		},
	}
}

// deckCommand looks a command up by id.
func (m Model) deckCommand(id string) (deckCommand, bool) {
	for _, c := range deckCommands() {
		if c.id == id {
			return c, true
		}
	}
	return deckCommand{}, false
}

// runDeckCommand runs a command if it can run right now.
func (m Model) runDeckCommand(id string) (tea.Model, tea.Cmd) {
	c, ok := m.deckCommand(id)
	if !ok || !c.isEnabled(m) {
		return m, nil
	}
	return c.run(m)
}

// deckKeyMap adds F-keys to the default bindings and disables the AI keys.
func deckKeyMap(k KeyMap) KeyMap {
	k.Help = addKey(k.Help, "f1", "F1", "help")
	k.FocusTree = addKey(k.FocusTree, "f2", "F2", "files")
	k.FocusContent = addKey(k.FocusContent, "f3", "F3", "view")
	k.ToggleGitPanel = addKey(k.ToggleGitPanel, "f4", "F4", "git")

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

// ---------------------------------------------------------------------------
// Bottom bar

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
var deckBarDropOrder = []string{"commit", "stage", "history", "git", "view", "files", "find"}

// deckBarUnlabelOrder is the order in which chips lose their label (the key
// stays) when the bar is too narrow. Commit has no key, so it keeps its label.
var deckBarUnlabelOrder = []string{"view", "files", "find", "git", "help", "stage", "palette", "history", "quit"}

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

// ---------------------------------------------------------------------------
// Overlays: help and quit

// overlayOrigin returns the top-left cell of a box centred with lipgloss.Place.
func (m Model) overlayOrigin(box string) (int, int) {
	center := func(total, size int) int {
		gap := total - size
		if gap <= 0 {
			return 0
		}
		// Same rounding as lipgloss.Place: the larger half goes after the box.
		return gap - int(math.Round(float64(gap)*0.5))
	}
	return center(m.width, lipgloss.Width(box)), center(m.height, lipgloss.Height(box))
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
		head.Render("Don't remember a key?"),
		row("Ctrl+P", "Type what you want, e.g. \"commit\" or \"tema\""),
		"",
		head.Render("Look around"),
		row("F2", "Go to the file list"),
		row("Enter", "Open the selected file"),
		row("F3", "Go to the viewer (press again for full screen)"),
		row("F5", "Search text in all files (results open at the line)"),
		row("/", "Search file names, or text inside the open file"),
		"",
		head.Render("Review and save changes"),
		row("F4", "Show or hide the Git panel"),
		row("F6", "Show commit history: messages, branches and changes"),
		row("Space", "Stage or unstage the selected file"),
		row("c", "Commit staged files (in the Git panel)"),
		"",
		head.Render("Layout"),
		row("Alt+[  Alt+]", "Make the file list narrower or wider"),
		row("Alt+Z", "Wrap long lines on or off"),
		row("Alt+T", "Change theme"),
		row("Alt+3", "Show or hide a terminal"),
		"",
		muted.Render("Everything in the bottom bar can be clicked."),
		muted.Render("F1 or any key closes this help · Ctrl+Q quits."),
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.CyberCyan).
		Padding(1, 3).
		Render(lipgloss.JoinVertical(lipgloss.Left, lines...))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

// deckQuitBox renders the quit dialog box (not yet centred).
func (m Model) deckQuitBox() string {
	text := lipgloss.NewStyle().Foreground(theme.Silver)
	keyS := lipgloss.NewStyle().Foreground(theme.VoidPurple).Background(theme.CyberCyan).Bold(true).Padding(0, 1)

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.MagentaBlaze).
		Padding(1, 4).
		Render(lipgloss.JoinVertical(lipgloss.Center,
			lipgloss.NewStyle().Foreground(theme.MagentaBlaze).Bold(true).Render("Quit DirectoryDeck?"),
			"",
			keyS.Render("Enter")+text.Render(" Quit    ")+keyS.Render("Esc")+text.Render(" Stay"),
		))
}

// renderDeckQuitDialog renders the dk quit confirmation.
func (m Model) renderDeckQuitDialog() string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.deckQuitBox())
}

// deckQuitClick handles a click while the quit dialog is open:
// the left half of the button row quits, the right half stays.
// A click outside the box closes the dialog.
func (m Model) deckQuitClick(x, y int) (tea.Model, tea.Cmd) {
	box := m.deckQuitBox()
	ox, oy := m.overlayOrigin(box)
	w, h := lipgloss.Width(box), lipgloss.Height(box)

	if x < ox || x >= ox+w || y < oy || y >= oy+h {
		m.showQuit = false
		return m, nil
	}
	buttonRow := oy + h - 3 // border, bottom padding, then the button row
	if y != buttonRow {
		return m, nil
	}
	if x < ox+w/2 {
		m.saveState()
		return m, tea.Quit
	}
	m.showQuit = false
	return m, nil
}
