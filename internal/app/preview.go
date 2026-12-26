package app

// Preview (dk only).
//
// Markdown files, pictures and PDF files get one extra button, Alt+V. It
// appears in the bottom bar when such a file is open, and switches between the
// file as it is and its preview. Pictures and PDF files can't be read as text,
// so until the preview is on, the viewer shows a card with the same button.

import (
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/avitaltamir/vibecommander/internal/components/content"
	"github.com/avitaltamir/vibecommander/internal/preview"
	"github.com/avitaltamir/vibecommander/internal/theme"
)

type previewState struct {
	on   bool
	seq  int // increases with every change; late results are dropped
	doc  *preview.Doc
	err  error
	top  int    // first visible line
	card string // facts about a picture or PDF, read when it was opened

	// The lines for the last size and theme. A pointer, so View can fill it.
	drawn *previewLines
}

type previewLines struct {
	width, height, theme int
	lines                []string
}

type previewLoadedMsg struct {
	seq int
	doc *preview.Doc
	err error
}

func (m Model) previewKind() preview.Kind {
	if !m.deck {
		return preview.None
	}
	return preview.KindOf(m.content.CurrentPath())
}

// canPreview reports whether the file in the viewer has a preview.
func canPreview(m Model) bool {
	return m.previewKind() != preview.None && !m.sidePanelOpen()
}

// previewCovers reports whether the preview or its card is drawn in place of
// the viewer.
func (m Model) previewCovers() bool {
	return canPreview(m) && (m.preview.on || m.previewKind().IsBinary())
}

// openForPreview prepares for a newly opened file. It returns true when the
// file is a picture or PDF, which must not be loaded as text.
func (m Model) openForPreview(path string) (Model, bool) {
	m.preview = previewState{seq: m.preview.seq + 1}
	kind := preview.KindOf(path)
	if !m.deck || !kind.IsBinary() {
		return m, false
	}
	m.preview.card = kind.String()
	if info, err := os.Stat(path); err == nil {
		m.preview.card += " · " + preview.FormatSize(info.Size())
	}
	m.content, _ = m.content.Update(content.ShowPathMsg{Path: path})
	return m, true
}

// togglePreview switches between the file and its preview.
func (m Model) togglePreview() (tea.Model, tea.Cmd) {
	var focusCmd tea.Cmd
	if m.focus != PanelContent {
		m, focusCmd = m.setFocus(PanelContent)
	}
	m.preview = previewState{on: !m.preview.on, seq: m.preview.seq + 1, card: m.preview.card}
	if !m.preview.on {
		return m, focusCmd
	}
	seq, path := m.preview.seq, m.content.CurrentPath()
	return m, tea.Batch(focusCmd, func() tea.Msg {
		doc, err := preview.Load(path)
		return previewLoadedMsg{seq: seq, doc: doc, err: err}
	})
}

func (m Model) applyPreview(msg previewLoadedMsg) Model {
	if msg.seq != m.preview.seq {
		return m // another file was opened, or the preview was closed
	}
	m.preview.doc, m.preview.err = msg.doc, msg.err
	m.preview.drawn = &previewLines{}
	return m
}

// previewSize is the text area: one cell of padding left and right.
func (m Model) previewSize() (int, int) {
	w, h := m.content.Size()
	return max(w-2, 1), max(h, 1)
}

// previewBody returns all lines of the loaded preview.
func (m Model) previewBody() []string {
	d := m.preview.drawn
	if m.preview.doc == nil || d == nil {
		return nil
	}
	w, h := m.previewSize()
	if t := theme.CurrentThemeIndex(); d.lines == nil || d.width != w || d.height != h || d.theme != t {
		*d = previewLines{width: w, height: h, theme: t, lines: m.preview.doc.Render(w, h)}
	}
	return d.lines
}

func (m Model) previewMaxTop() int {
	_, h := m.previewSize()
	return max(len(m.previewBody())-h, 0)
}

func (m Model) scrollPreview(by int) Model {
	last := m.previewMaxTop()
	m.preview.top = max(min(min(m.preview.top, last)+by, last), 0)
	return m
}

// handlePreviewKey handles the keyboard while the preview or its card is shown.
func (m Model) handlePreviewKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if !m.preview.on {
		if k == "enter" {
			return m.togglePreview()
		}
		return m, nil
	}
	_, page := m.previewSize()
	switch k {
	case "esc":
		return m.togglePreview()
	case "up", "k":
		return m.scrollPreview(-1), nil
	case "down", "j":
		return m.scrollPreview(1), nil
	case "pgup", "b", "ctrl+u":
		return m.scrollPreview(1 - page), nil
	case "pgdown", "space", "f", "ctrl+d":
		return m.scrollPreview(page - 1), nil
	case "home", "g":
		return m.scrollPreview(-m.previewMaxTop()), nil
	case "end", "G":
		return m.scrollPreview(m.previewMaxTop()), nil
	}
	return m, nil
}

func (m Model) previewWheel(msg tea.MouseWheelMsg) Model {
	switch msg.Mouse().Button {
	case tea.MouseWheelUp:
		return m.scrollPreview(-3)
	case tea.MouseWheelDown:
		return m.scrollPreview(3)
	}
	return m
}

// previewClick focuses the viewer; a click on the card opens the preview.
func (m Model) previewClick() (tea.Model, tea.Cmd) {
	if !m.preview.on {
		return m.togglePreview()
	}
	if m.focus == PanelContent {
		return m, nil
	}
	return m.setFocus(PanelContent)
}

// previewView renders what replaces the viewer.
func (m Model) previewView() string {
	if !m.preview.on {
		return m.previewMessage(
			lipgloss.NewStyle().Foreground(theme.CyberCyan).Bold(true).Render(cleanLine(filepath.Base(m.content.CurrentPath()))),
			lipgloss.NewStyle().Foreground(theme.MutedLavender).Render(m.preview.card),
			"",
			renderDeckChip("Alt+V", "Preview", false, false),
			"",
			lipgloss.NewStyle().Foreground(theme.MutedLavender).Render("Click here or press Alt+V to see it."),
		)
	}
	if m.preview.err != nil {
		return m.previewMessage(lipgloss.NewStyle().Foreground(theme.NeonRed).Render(m.preview.err.Error()))
	}
	if m.preview.doc == nil {
		wait := "Opening the preview…"
		if m.previewKind() == preview.PDF {
			wait = "Opening the PDF… The very first one can take about 15 seconds."
		}
		return m.previewMessage(lipgloss.NewStyle().Foreground(theme.MutedLavender).Render(wait))
	}
	lines := m.previewBody()
	_, h := m.previewSize()
	top := min(m.preview.top, m.previewMaxTop())
	return " " + strings.Join(lines[top:min(top+h, len(lines))], "\n ")
}

// previewMessage centres a few lines in the viewer.
func (m Model) previewMessage(lines ...string) string {
	w, h := m.previewSize()
	var rows []string
	for _, l := range lines {
		rows = append(rows, strings.Split(ansi.Wrap(l, w, ""), "\n")...)
	}
	rows = rows[:min(len(rows), h)]
	return lipgloss.Place(w+2, h, lipgloss.Center, lipgloss.Center,
		lipgloss.JoinVertical(lipgloss.Center, rows...))
}

// previewTitle adapts the title and hints of the viewer.
func (m Model) previewTitle(opts theme.PanelTitleOptions) theme.PanelTitleOptions {
	opts.ScrollPercent = -1
	if !m.preview.on {
		opts.BottomHints = "enter:preview"
	} else {
		opts.Title += " · preview"
		opts.BottomHints = "esc:back to the file"
		if last := m.previewMaxTop(); last > 0 {
			opts.ScrollPercent = float64(min(m.preview.top, last)) * 100 / float64(last)
			opts.BottomHints = "↑↓:scroll  " + opts.BottomHints
		}
	}
	if m.focus != PanelContent || lipgloss.Width(opts.BottomHints) > m.layout.RightWidth-8 {
		opts.BottomHints = ""
	}
	return opts
}
