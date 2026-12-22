// Package softwrap breaks long lines to a width without changing the text,
// like an editor's word wrap. It works on lines that carry ANSI colours and
// can translate between wrapped rows and positions in the original line.
package softwrap

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const tabWidth = 4 // same as lipgloss, which draws the unwrapped view

// Expand turns tabs into spaces and drops carriage returns, so that every
// character has a known width.
func Expand(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	return strings.ReplaceAll(s, "\t", strings.Repeat(" ", tabWidth))
}

// Breaks returns the cell at which each row of a plain line starts. The first
// is always 0. Rows end after a space where possible, otherwise mid-word.
func Breaks(line string, width int) []int {
	line = Expand(line)
	starts := []int{0}
	if len(line) <= width { // bytes >= cells
		return starts
	}
	width = max(width, 1)
	col, rowStart, afterSpace := 0, 0, 0
	seenText := false // don't break inside the indentation
	var state byte
	for len(line) > 0 {
		seq, w, n, next := ansi.DecodeSequence(line, state, nil)
		state, line = next, line[n:]
		if w == 0 {
			continue
		}
		space := seq == " "
		if col+w > rowStart+width && col > rowStart {
			switch {
			case space:
				rowStart = col + w // the space hangs past the edge, unseen
			case afterSpace > rowStart:
				rowStart = afterSpace
			default:
				rowStart = col
			}
			// A space that ends the line doesn't need a row of its own.
			if !space || len(line) > 0 {
				starts = append(starts, rowStart)
			}
			seenText = !space
		}
		col += w
		if space {
			if seenText {
				afterSpace = col
			}
		} else {
			seenText = true
		}
	}
	return starts
}

// Wrap splits a styled line into rows. raw is the same line without styling.
// Colours that are on at the end of a row continue on the next one.
func Wrap(styled, raw string, width int) []string {
	styled = Expand(styled)
	starts := Breaks(raw, width)
	if len(starts) == 1 && ansi.StringWidth(styled) <= width {
		return []string{styled}
	}
	var rows []string
	var row strings.Builder
	active := "" // colour sequences since the last reset
	col := 0
	var state byte
	for len(styled) > 0 {
		seq, w, n, next := ansi.DecodeSequence(styled, state, nil)
		state, styled = next, styled[n:]
		if w == 0 {
			row.WriteString(seq)
			if strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") {
				if seq == "\x1b[0m" || seq == "\x1b[m" {
					active = ""
				} else {
					active += seq
				}
			}
			continue
		}
		if len(rows)+1 < len(starts) && col >= starts[len(rows)+1] {
			if active != "" {
				row.WriteString("\x1b[0m")
			}
			rows = append(rows, row.String())
			row.Reset()
			row.WriteString(active)
		}
		if col+w <= starts[len(rows)]+max(width, 1) {
			row.WriteString(seq)
		}
		col += w
	}
	return append(rows, row.String())
}

// RowOf returns the first row of a line once all lines are wrapped.
func RowOf(lines []string, line, width int) int {
	row := 0
	for _, l := range lines[:max(min(line, len(lines)), 0)] {
		row += len(Breaks(l, width))
	}
	return row
}

// LineAt returns which line a wrapped row belongs to, and the cell of that
// line at which the row starts. Rows past the end give len(lines).
func LineAt(lines []string, row, width int) (line, cell int) {
	for i, l := range lines {
		starts := Breaks(l, width)
		if row < len(starts) {
			return i, starts[max(row, 0)]
		}
		row -= len(starts)
	}
	return len(lines), 0
}

// ByteAt returns the byte offset in raw of the character at a cell.
func ByteAt(raw string, cell int) int {
	raw = strings.TrimRight(raw, "\r")
	offset := 0
	walk(raw, func(at, col, w int) bool {
		if col+w > cell {
			return false
		}
		offset = at
		return true
	})
	return offset
}

// CellAt returns the cell at which the byte offset of raw is drawn.
func CellAt(raw string, offset int) int {
	return ansi.StringWidth(Expand(raw[:max(min(offset, len(raw)), 0)]))
}

// walk calls f for every character with the offset after it, the cell it
// starts at and its width, until f returns false.
func walk(s string, f func(after, col, w int) bool) {
	var state byte
	at, col := 0, 0
	for at < len(s) {
		seq, w, n, next := ansi.DecodeSequence(s[at:], state, nil)
		state = next
		if seq == "\t" {
			w = tabWidth
		}
		at += n
		if !f(at, col, w) {
			return
		}
		col += w
	}
}
