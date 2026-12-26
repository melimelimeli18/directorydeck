package preview

import (
	"fmt"
	"image/color"
	"regexp"
	"strings"

	"github.com/charmbracelet/glamour"
	gansi "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/avitaltamir/vibecommander/internal/theme"
)

func renderMarkdown(source string, width int) []string {
	width = min(width, textWidth)
	if strings.TrimSpace(source) == "" {
		return []string{"(empty file)"}
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(markdownStyle()),
		glamour.WithWordWrap(width),
		glamour.WithColorProfile(termenv.TrueColor), // Bubble Tea adapts it to the terminal
	)
	out := source
	if err == nil {
		if styled, err := r.Render(breakHTML(fenceFrontMatter(source))); err == nil {
			out = styled
		}
	}
	lines := strings.Split(ansi.Wrap(out, width, ""), "\n")
	blank := func(s string) bool { return strings.TrimSpace(ansi.Strip(s)) == "" }
	for len(lines) > 1 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 1 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// fenceFrontMatter shows the settings block at the top of a file as code.
// Markdown would read it as a ruler and a heading.
func fenceFrontMatter(s string) string {
	if !strings.HasPrefix(s, "---\n") {
		return s
	}
	body, rest, ok := strings.Cut(s[4:], "\n---\n")
	if !ok || !strings.Contains(body, ":") {
		return s
	}
	return "```yaml\n" + body + "\n```\n\n" + rest
}

var htmlBlockEnd = regexp.MustCompile(`(?i)(</(?:h[1-6]|p|div|td|th|tr|li|summary)>|<br\s*/?>)[ \t]*(\S)`)

// breakHTML starts a new line where HTML would. Only the text of HTML tags is
// drawn, so without this a heading runs into the paragraph after it.
func breakHTML(s string) string {
	lines := strings.Split(s, "\n")
	fenced := false
	for i, l := range lines {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
		}
		if fenced || strings.Contains(l, "`") || strings.HasPrefix(l, "|") {
			continue // code and tables stay as they are
		}
		lines[i] = htmlBlockEnd.ReplaceAllString(l, "$1\n$2")
	}
	return strings.Join(lines, "\n")
}

// markdownStyle is glamour's dark style in the colours of the current theme.
func markdownStyle() gansi.StyleConfig {
	s := styles.DarkStyleConfig
	yes, zero := true, uint(0)

	s.Document.Margin = &zero
	s.Document.Color = hex(theme.Silver)
	s.Heading.Color = hex(theme.CyberCyan)
	s.H1 = gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: hex(theme.MagentaBlaze), Bold: &yes, Underline: &yes}}
	s.H6.Color = hex(theme.MutedLavender)
	// The size of a heading is shown by its colour, not by "##".
	for _, h := range []*gansi.StyleBlock{&s.H2, &s.H3, &s.H4, &s.H5, &s.H6} {
		h.Prefix = ""
	}
	for _, h := range []*gansi.StyleBlock{&s.H3, &s.H4, &s.H5} {
		h.Color = hex(theme.ElectricYellow)
	}
	s.BlockQuote.Color = hex(theme.MutedLavender)
	s.HorizontalRule.Color = hex(theme.DimPurple)
	s.Link.Color = hex(theme.MutedLavender)
	s.LinkText.Color = hex(theme.CyberCyan)
	s.Image.Color = hex(theme.MutedLavender)
	s.ImageText.Color = hex(theme.MutedLavender)
	s.Code.Color = hex(theme.MatrixGreen)
	s.Code.BackgroundColor = nil
	s.Code.Prefix, s.Code.Suffix = "", ""
	return s
}

func hex(c color.Color) *string {
	r, g, b, _ := c.RGBA()
	s := fmt.Sprintf("#%02X%02X%02X", r>>8, g>>8, b>>8)
	return &s
}
