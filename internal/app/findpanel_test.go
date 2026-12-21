package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/avitaltamir/vibecommander/internal/components/content"
)

// collectMsgs runs a command and returns every message it produces,
// following batches.
func collectMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, collectMsgs(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func findDeck(t *testing.T) (Model, string) {
	t.Helper()
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
	}
	write("readme.md", "# Product\nThe deck shows your product.\n")
	write("src/app.go", "package app\n\n// product name\nconst x = 1\n")
	write("notes.txt", "nothing here\n")

	m := readyDeck(t, 120, 40)
	m.workDir = root
	nm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyF5})
	m = nm.(Model)
	require.True(t, m.showFind)
	return m, root
}

// search types the query and runs the debounced search to completion.
func searchFor(t *testing.T, m Model, query string) Model {
	t.Helper()
	var last tea.Cmd
	for _, r := range query {
		nm, cmd := m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		m, last = nm.(Model), cmd
	}
	// Run the debounce tick, then the search it starts.
	for _, msg := range collectMsgs(last) {
		if d, ok := msg.(findDebounceMsg); ok {
			nm, cmd := m.Update(d)
			m = nm.(Model)
			for _, res := range collectMsgs(cmd) {
				nm, _ := m.Update(res)
				m = nm.(Model)
			}
		}
	}
	return m
}

func TestFindGroupsMatchesUnderTheirFile(t *testing.T) {
	m, _ := findDeck(t)
	m = searchFor(t, m, "product")

	require.Len(t, m.findRes.Files, 2)
	assert.Equal(t, 3, m.findRes.Total)

	screen := ansi.Strip(m.renderFind())
	assert.Contains(t, screen, "3 matches in 2 files")

	// File name, then its matching lines (with line numbers) right below it.
	lines := strings.Split(screen, "\n")
	idx := func(s string) int {
		for i, l := range lines {
			if strings.Contains(l, s) {
				return i
			}
		}
		t.Fatalf("%q not on screen", s)
		return -1
	}
	readme := idx("readme.md")
	assert.Equal(t, readme+1, idx("1  # Product"))
	assert.Equal(t, readme+2, idx("2  The deck shows your product."))
	app := idx("src/app.go")
	assert.Equal(t, app+1, idx("3  // product name"))
	assert.NotContains(t, screen, "notes.txt")
}

func TestFindEmptyAndShortQueries(t *testing.T) {
	m, _ := findDeck(t)
	assert.Contains(t, ansi.Strip(m.renderFind()), "Type at least 2 characters")

	m = searchFor(t, m, "zzz-nope")
	screen := ansi.Strip(m.renderFind())
	assert.Contains(t, screen, "No matches")
	assert.Contains(t, screen, `No file contains "zzz-nope".`)
}

func TestFindStaleResultsAreDropped(t *testing.T) {
	m, _ := findDeck(t)
	m = searchFor(t, m, "product")
	old := m.findRes

	// A result for an older query arrives late: it must not replace the current one.
	nm, _ := m.Update(findResultMsg{seq: m.findSeq - 1, query: "pr"})
	assert.Equal(t, old, nm.(Model).findRes)
}

func TestFindOpensFileAtLine(t *testing.T) {
	m, root := findDeck(t)
	m = searchFor(t, m, "product")

	// Selection starts on the first match; move down to the second.
	nm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = nm.(Model)
	nm, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got := nm.(Model)

	assert.False(t, got.showFind)
	assert.Equal(t, PanelContent, got.focus)

	var open *content.OpenFileAtMsg
	for _, msg := range collectMsgs(cmd) {
		if o, ok := msg.(content.OpenFileAtMsg); ok {
			open = &o
		}
	}
	require.NotNil(t, open, "Enter opens the file")
	assert.Equal(t, filepath.Join(root, "readme.md"), open.Path)
	assert.Equal(t, 2, open.Line)
	assert.Equal(t, "product", open.Highlight)
}

func TestFindSelectionSkipsFileHeaders(t *testing.T) {
	m, _ := findDeck(t)
	m = searchFor(t, m, "product")
	rows := m.findRows()

	for range 5 {
		nm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		m = nm.(Model)
		assert.GreaterOrEqual(t, rows[m.findSel].match, 0, "selection is always on a matching line")
	}
	assert.Equal(t, len(rows)-1, m.findSel, "stops at the last match")
}

func TestFindClick(t *testing.T) {
	m, _ := findDeck(t)
	m = searchFor(t, m, "product")

	x, y := findCell(t, m.renderFind(), "// product name")
	nm, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	assert.False(t, nm.(Model).showFind)

	var open *content.OpenFileAtMsg
	for _, msg := range collectMsgs(cmd) {
		if o, ok := msg.(content.OpenFileAtMsg); ok {
			open = &o
		}
	}
	require.NotNil(t, open)
	assert.Equal(t, 3, open.Line)

	t.Run("outside closes and keeps the query", func(t *testing.T) {
		m, _ := findDeck(t)
		m = searchFor(t, m, "product")
		nm, _ := m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
		got := nm.(Model)
		assert.False(t, got.showFind)

		nm, _ = got.Update(tea.KeyPressMsg{Code: tea.KeyF5})
		assert.Equal(t, "product", nm.(Model).findInput.Value(), "reopening keeps the last search")
	})
}

func TestFindInBarAndPalette(t *testing.T) {
	m := readyDeck(t, 160, 40)
	assert.Contains(t, ids(m.deckBarCommands()), "find")

	m = typeText(t, openPaletteModel(t), "cari teks")
	require.NotEmpty(t, m.paletteMatches())
	assert.Equal(t, "find", m.paletteMatches()[0].id)
}

func TestFindSnippet(t *testing.T) {
	long := strings.Repeat("a", 200) + "NEEDLE" + strings.Repeat("b", 50)
	s := findSnippet(long, "needle", 60)
	assert.Contains(t, s, "NEEDLE", "the match stays visible in a long line")
	assert.LessOrEqual(t, ansi.StringWidth(s), 60)

	assert.Equal(t, "a  b", findSnippet("a\tb\x1b", "x", 60), "tabs expand, control characters are dropped")
}
