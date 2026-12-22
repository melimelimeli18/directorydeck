package viewer

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func wrapped(t *testing.T, content string, w, h int) Model {
	t.Helper()
	m := New().SetSize(w, h).SetWrap(true).Focus()
	m, _ = m.Update(FileLoadedMsg{Path: "notes.txt", Content: content})
	return m
}

func rows(m Model) []string {
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return lines
}

func TestWrapShowsWholeLine(t *testing.T) {
	m := wrapped(t, "one two three four\nnext", 7+9, 5)
	assert.Equal(t, []string{"   1 │ one two", "     │ three", "     │ four", "   2 │ next"}, rows(m)[:4])

	m = m.SetWrap(false)
	assert.Equal(t, "   2 │ next", rows(m)[1])

	m = m.SetWrap(true).SetSize(60, 5)
	assert.Equal(t, "   1 │ one two three four", rows(m)[0], "follows the new width")
}

func TestWrapKeepsPlace(t *testing.T) {
	var b strings.Builder
	for i := range 100 {
		fmt.Fprintf(&b, "line%d %s\n", i+1, strings.Repeat("word ", 20))
	}
	m := New().SetSize(40, 10)
	m, _ = m.Update(FileLoadedMsg{Path: "a.txt", Content: b.String()})
	m.viewport.SetYOffset(50)
	for _, step := range []func(Model) Model{
		func(m Model) Model { return m.SetWrap(true) },
		func(m Model) Model { return m.SetSize(25, 10) },
		func(m Model) Model { return m.SetWrap(false) },
	} {
		m = step(m)
		assert.Contains(t, rows(m)[0], "line51 ")
	}
}

func TestWrapScrollsToMatchInsideLongLine(t *testing.T) {
	m := New().SetSize(30, 6).SetWrap(true)
	m, _ = m.Update(FileLoadedMsg{Path: "a.txt", Content: strings.Repeat("filler ", 200) + "NEEDLE", Line: 1, Highlight: "needle"})
	assert.Contains(t, ansi.Strip(m.View()), "NEEDLE")
}

func TestWrapSelectionCopiesTheRightText(t *testing.T) {
	m := wrapped(t, "\tone two three four", 7+9, 5) // rows: "    one", "two three", "four"
	at := func(col, row int) tea.Mouse {
		return tea.Mouse{X: 1 + lineNumberWidth + col, Y: 1 + row, Button: tea.MouseLeft}
	}
	assert.Contains(t, rows(m)[1], "two three")
	m, _ = m.Update(tea.MouseClickMsg(at(4, 0)))
	m, _ = m.Update(tea.MouseReleaseMsg(at(3, 1)))
	assert.Equal(t, "one two", m.GetSelectedText())
	assert.Contains(t, rows(m)[1], "two three", "selecting doesn't change the text")
}
