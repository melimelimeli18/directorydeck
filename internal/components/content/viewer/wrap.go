package viewer

import (
	"strings"

	"github.com/avitaltamir/vibecommander/internal/softwrap"
)

// Word wrap. With wrap on, one line of the file can take several rows of the
// viewport, so rows and lines are translated here. With wrap off they are
// the same thing. While wrap is on, selection columns are byte offsets, which
// is what copying needs.

func (m Model) wrapWidth() int { return max(m.viewport.Width()-lineNumberWidth, 1) }

// Wrap returns whether long lines are wrapped.
func (m Model) Wrap() bool { return m.wrap }

// SetWrap turns word wrap on or off and keeps the same line at the top.
func (m Model) SetWrap(on bool) Model {
	if m.wrap == on {
		return m
	}
	top := m.topLine()
	m.wrap = on
	m.selection.ClearSelection()
	if m.ready && m.content != "" {
		m.viewport.SetXOffset(0)
		m.viewport.SetContent(m.renderContent())
		m.viewport.SetYOffset(m.rowOfLine(top))
	}
	return m
}

func (m Model) topLine() int {
	if !m.wrap {
		return m.viewport.YOffset()
	}
	line, _ := softwrap.LineAt(strings.Split(m.content, "\n"), m.viewport.YOffset(), m.wrapWidth())
	return line
}

// rowOfLine returns the viewport row at which a line (0-based) starts.
func (m Model) rowOfLine(line int) int {
	if !m.wrap {
		return line
	}
	return softwrap.RowOf(strings.Split(m.content, "\n"), line, m.wrapWidth())
}

// rowOfMatch returns the row that shows the first search match of a line.
func (m Model) rowOfMatch(line int) int {
	row := m.rowOfLine(line)
	lines := strings.Split(m.content, "\n")
	if !m.wrap || m.searchRegex == nil || line >= len(lines) {
		return row
	}
	if loc := m.searchRegex.FindStringIndex(lines[line]); loc != nil {
		cell := softwrap.CellAt(lines[line], loc[0])
		for i, start := range softwrap.Breaks(lines[line], m.wrapWidth()) {
			if i > 0 && cell >= start {
				row++
			}
		}
	}
	return row
}

// wrappedPosition translates a viewport row and cell to a line and byte offset.
func (m Model) wrappedPosition(row, cell int) (line, col int) {
	lines := strings.Split(m.content, "\n")
	line, start := softwrap.LineAt(lines, row, m.wrapWidth())
	if line >= len(lines) {
		return line, 0
	}
	return line, softwrap.ByteAt(lines[line], start+cell)
}

// wrappedSelection draws the selection on a line, before it is wrapped.
func (m Model) wrappedSelection(styled, raw string, line int) string {
	s := &m.selection.Selection // m is a copy
	if s.Start.Line == line {
		s.Start.Column = softwrap.CellAt(raw, s.Start.Column)
	}
	if s.End.Line == line {
		s.End.Column = softwrap.CellAt(raw, s.End.Column)
	}
	return m.renderLineWithSelection(softwrap.Expand(styled), line)
}
