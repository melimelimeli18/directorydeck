package app

import (
	"image"
	"image/png"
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

var altV = tea.KeyPressMsg{Code: 'v', Mod: tea.ModAlt}

func previewFiles(t *testing.T) (md, pic, code string) {
	t.Helper()
	dir := t.TempDir()
	md, pic, code = filepath.Join(dir, "a.md"), filepath.Join(dir, "a.png"), filepath.Join(dir, "a.go")
	require.NoError(t, os.WriteFile(md, []byte("# Title\n\n"+strings.Repeat("**word**\n\n", 100)), 0o644))
	require.NoError(t, os.WriteFile(code, []byte("package a\n"), 0o644))
	f, err := os.Create(pic)
	require.NoError(t, err)
	require.NoError(t, png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 64, 32))))
	require.NoError(t, f.Close())
	return md, pic, code
}

// deliver runs the update and the messages its command produces.
func deliver(m Model, msg tea.Msg) Model {
	nm, cmd := m.Update(msg)
	m = nm.(Model)
	if cmd == nil {
		return m
	}
	switch out := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range out {
			if c != nil {
				if inner := c(); inner != nil {
					m = deliver(m, inner)
				}
			}
		}
	default:
		m = deliver(m, out)
	}
	return m
}

func screen(m Model) string {
	return ansi.Strip(m.renderRightPanel() + "\n" + m.renderStatusBar())
}

func TestPreviewButtonOnlyForPreviewableFiles(t *testing.T) {
	md, pic, code := previewFiles(t)
	m := readyDeck(t, 160, 30)
	assert.NotContains(t, screen(m), "Alt+V")
	assert.Contains(t, screen(deliver(m, content.OpenFileMsg{Path: md})), "Alt+V  Preview")
	assert.Contains(t, screen(deliver(m, content.OpenFileMsg{Path: pic})), "Alt+V  Preview")
	assert.NotContains(t, screen(deliver(m, content.OpenFileMsg{Path: code})), "Alt+V")
}

func TestPreviewButtonStaysOnNarrowBar(t *testing.T) {
	md, _, _ := previewFiles(t)
	for w, want := range map[int]string{40: "Alt+V", 60: "Alt+V", 80: "Alt+V  Preview"} {
		m := deliver(readyDeck(t, w, 24), content.OpenFileMsg{Path: md})
		assert.Contains(t, ansi.Strip(m.renderStatusBar()), want, "width %d", w)
	}
}

func TestPreviewMarkdownByClickingTheBar(t *testing.T) {
	md, _, code := previewFiles(t)
	m := deliver(readyDeck(t, 160, 30), content.OpenFileMsg{Path: md})
	assert.Contains(t, screen(m), "**word**", "opens as text first")

	_, boxes := m.deckBarLayout(m.layout.TotalWidth - 2)
	x := -1
	for _, b := range boxes {
		if b.id == "preview" {
			x = b.start
		}
	}
	require.NotEqual(t, -1, x)
	click := tea.MouseClickMsg{X: x, Y: m.height - 1, Button: tea.MouseLeft}

	m = deliver(m, click)
	assert.True(t, m.preview.on)
	assert.Contains(t, screen(m), "a.md · preview")
	assert.Contains(t, screen(m), "Title")
	assert.NotContains(t, screen(m), "**")

	assert.NotContains(t, screen(deliver(m, tea.KeyPressMsg{Code: tea.KeyEnd})), "Title", "scrolls")
	wheel := tea.MouseWheelMsg{X: m.layout.LeftWidth + 5, Y: 5, Button: tea.MouseWheelDown}
	assert.Equal(t, 3, deliver(m, wheel).preview.top)
	assert.False(t, deliver(m, tea.KeyPressMsg{Code: tea.KeyEscape}).preview.on)
	assert.False(t, deliver(m, content.OpenFileMsg{Path: code}).preview.on, "another file opens as text")

	m = deliver(m, click)
	assert.Contains(t, screen(m), "**word**", "the same button goes back")
}

func TestPreviewPictureCard(t *testing.T) {
	_, pic, _ := previewFiles(t)
	m := deliver(readyDeck(t, 160, 30), content.OpenFileMsg{Path: pic})
	assert.Contains(t, screen(m), "Click here or press Alt+V")
	assert.NotContains(t, screen(m), "IHDR", "raw bytes are never shown")

	m = deliver(m, tea.MouseClickMsg{X: m.layout.LeftWidth + 20, Y: 10, Button: tea.MouseLeft})
	assert.Contains(t, screen(m), "64 × 32 PNG")

	// Full screen draws the preview too, at the new size.
	m = deliver(m, tea.KeyPressMsg{Code: tea.KeyF3})
	require.Equal(t, PanelContent, m.fullscreen)
	w, _ := m.previewSize()
	assert.Equal(t, 156, w)
	assert.Contains(t, ansi.Strip(m.previewView()), "64 × 32 PNG")
}

func TestPreviewDropsLateResults(t *testing.T) {
	md, pic, _ := previewFiles(t)
	m := deliver(readyDeck(t, 160, 30), content.OpenFileMsg{Path: md})
	nm, _ := m.Update(altV)
	late := previewLoadedMsg{seq: nm.(Model).preview.seq}
	m = deliver(nm.(Model), content.OpenFileMsg{Path: pic})
	assert.Nil(t, deliver(m, late).preview.drawn)
}

func TestPreviewError(t *testing.T) {
	_, pic, _ := previewFiles(t)
	m := deliver(readyDeck(t, 160, 30), content.OpenFileMsg{Path: pic})
	require.NoError(t, os.Remove(pic))
	assert.Contains(t, screen(deliver(m, altV)), "This file no longer exists.")
}

func TestVcHasNoPreview(t *testing.T) {
	md, _, _ := previewFiles(t)
	nm, _ := New().Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	m := deliver(nm.(Model), content.OpenFileMsg{Path: md})
	m = deliver(m, altV)
	assert.False(t, m.preview.on)
	assert.False(t, m.previewCovers())
}
