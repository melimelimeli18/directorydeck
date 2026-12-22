package softwrap

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestWrapAtWords(t *testing.T) {
	for _, c := range []struct {
		in    string
		width int
		want  []string
	}{
		{"short", 10, []string{"short"}},
		{"", 10, []string{""}},
		{"one two three", 8, []string{"one two ", "three"}},
		{"one two three", 7, []string{"one two", "three"}}, // the space hangs unseen
		{"one two ", 7, []string{"one two"}},
		{"abcdefghij", 4, []string{"abcd", "efgh", "ij"}},
		{"\tabcdefgh", 6, []string{"    ab", "cdefgh"}}, // not after the indentation
		{"漢字漢字", 5, []string{"漢字", "漢字"}},
		{"one two\r", 20, []string{"one two"}},
	} {
		assert.Equal(t, c.want, Wrap(c.in, c.in, c.width), "%q at %d", c.in, c.width)
	}
}

func TestWrapKeepsColours(t *testing.T) {
	styled := "\x1b[31mone two three\x1b[0m four"
	rows := Wrap(styled, ansi.Strip(styled), 8)
	assert.Equal(t, []string{"\x1b[31mone two \x1b[0m", "\x1b[31mthree\x1b[0m ", "four"}, rows)
}

func TestWrapNeverExceedsWidthOrLosesText(t *testing.T) {
	text := "\tif err := doSomething(ctx, \"panjang 漢字 sekali\"); err != nil { return fmt.Errorf(\"x: %w\", err) }"
	squash := func(s string) string { return strings.ReplaceAll(Expand(s), " ", "") }
	for width := 2; width < 120; width++ {
		rows := Wrap(text, text, width)
		assert.Len(t, rows, len(Breaks(text, width)))
		for _, r := range rows {
			assert.LessOrEqual(t, ansi.StringWidth(r), width)
		}
		assert.Equal(t, squash(text), squash(strings.Join(rows, "")), "width %d", width)
	}
	assert.NotEmpty(t, Wrap("漢字", "漢字", 0), "a zero width must not hang")
}

func TestPositions(t *testing.T) {
	lines := []string{"abcdefghij", "x", "one two three"} // 3 + 1 + rows at width 4
	assert.Equal(t, 0, RowOf(lines, 0, 4))
	assert.Equal(t, 3, RowOf(lines, 1, 4))
	assert.Equal(t, 4, RowOf(lines, 2, 4))

	line, cell := LineAt(lines, 2, 4)
	assert.Equal(t, []int{0, 8}, []int{line, cell})
	line, _ = LineAt(lines, 3, 4)
	assert.Equal(t, 1, line)
	line, _ = LineAt(lines, 99, 4)
	assert.Equal(t, 3, line)

	assert.Equal(t, 1, ByteAt("\tab", 4))
	assert.Equal(t, 4, CellAt("\tab", 1))
	assert.Equal(t, 3, ByteAt("漢字", 2))
	assert.Equal(t, 2, ByteAt("ab\r", 99))
}
