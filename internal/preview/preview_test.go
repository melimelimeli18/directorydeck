package preview

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, data, 0o644))
	return path
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

func plain(lines []string) string { return ansi.Strip(strings.Join(lines, "\n")) }

func requireFits(t *testing.T, lines []string, width int) {
	t.Helper()
	for _, l := range lines {
		require.LessOrEqual(t, ansi.StringWidth(l), width, "%q", l)
	}
}

func TestKindOf(t *testing.T) {
	for name, want := range map[string]Kind{
		"README.md": Markdown, "a/B.MARKDOWN": Markdown,
		"logo.PNG": Image, "photo.jpeg": Image, "x.webp": Image,
		"report.pdf": PDF,
		"main.go":    None, "md": None, "logo.svg": None, "": None,
	} {
		assert.Equal(t, want, KindOf(name), name)
	}
	assert.False(t, Markdown.IsBinary())
	assert.True(t, PDF.IsBinary())
}

func TestMarkdown(t *testing.T) {
	src := "---\ntitle: Hi\n---\n# Heading\n\nSome **bold** text with a very long line that has to be wrapped somewhere.\n\n" +
		"| A | B |\n|---|---|\n| one | two |\n\n- [x] done\n\n\x1b[2Jafter\n"
	doc, err := Load(write(t, "a.md", []byte(src)))
	require.NoError(t, err)

	for _, w := range []int{80, 30, 5, 1} {
		requireFits(t, doc.Render(w, 10), w)
	}
	raw := strings.Join(doc.Render(80, 10), "\n")
	assert.NotContains(t, raw, "\x1b[2J", "a file can't control the terminal")
	out := ansi.Strip(raw)
	assert.Contains(t, out, "Heading")
	assert.NotContains(t, out, "# Heading")
	assert.NotContains(t, out, "**")
	assert.Contains(t, out, "title: Hi")
	assert.Contains(t, out, "[✓] done")
}

func TestMarkdownHTML(t *testing.T) {
	out := plain(renderMarkdown("<div><h3>Title</h3>Text</div>\n\n```html\n<p>a</p><p>b</p>\n```\n", 60))
	assert.Regexp(t, `Title\s*\n\s*Text`, out)
	assert.Contains(t, out, "<p>a</p><p>b</p>", "code stays as it is")
}

func TestEmptyMarkdown(t *testing.T) {
	doc, err := Load(write(t, "a.md", nil))
	require.NoError(t, err)
	assert.Equal(t, []string{"(empty file)"}, doc.Render(40, 10))
}

func TestPictureColours(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{255, 0, 0, 255})
	img.Set(0, 1, color.NRGBA{0, 0, 255, 255})
	img.Set(1, 1, color.NRGBA{0, 255, 0, 255}) // transparent above
	lines := drawPicture(img, 2, 1)
	require.Len(t, lines, 1)
	assert.Equal(t, "\x1b[0m\x1b[38;2;255;0;0m\x1b[48;2;0;0;255m▀\x1b[0m\x1b[38;2;0;255;0m▄\x1b[0m", lines[0])
}

func TestPictureFitsAndKeepsShape(t *testing.T) {
	for _, size := range [][2]int{{1200, 300}, {300, 1200}, {3, 3}, {2000, 1}} {
		doc, err := Load(write(t, "a.png", pngBytes(t, image.NewNRGBA(image.Rect(0, 0, size[0], size[1])))))
		require.NoError(t, err)
		for _, area := range [][2]int{{80, 24}, {10, 5}, {1, 1}} {
			lines := doc.Render(area[0], area[1])
			requireFits(t, lines, area[0])
			assert.LessOrEqual(t, len(lines), max(area[1], 3))
		}
		assert.Contains(t, plain(doc.Render(80, 24)), fmt.Sprintf("%d × %d PNG", size[0], size[1]))
	}
	w, h := fit(1200, 300, 80, 44)
	assert.Equal(t, [2]int{80, 20}, [2]int{w, h})
	w, h = fit(16, 16, 80, 44)
	assert.Equal(t, [2]int{16, 16}, [2]int{w, h}, "small pictures are not enlarged")
}

func TestErrorsArePlain(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "gone.md"))
	assert.EqualError(t, err, "This file no longer exists.")

	_, err = Load(write(t, "a.png", []byte("not a picture")))
	assert.EqualError(t, err, damaged(Image).Error())

	good := pngBytes(t, image.NewNRGBA(image.Rect(0, 0, 50, 50)))
	_, err = Load(write(t, "a.png", good[:len(good)/2]))
	assert.EqualError(t, err, damaged(Image).Error())

	_, err = Load(write(t, "a.md", make([]byte, maxMarkdownBytes+1)))
	assert.ErrorContains(t, err, "too large to preview")
}

// makePDF builds a small PDF: one page per text, blank when the text is empty.
func makePDF(texts ...string) []byte {
	var kids []string
	objs := []string{"<</Type/Catalog/Pages 2 0 R>>", "", "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>"}
	for _, s := range texts {
		body := "0 0 1 rg 0 0 200 100 re f"
		if s != "" {
			body = "BT /F1 12 Tf 10 50 Td (" + s + ") Tj ET"
		}
		n := len(objs) + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", n))
		objs = append(objs,
			fmt.Sprintf("<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]/Contents %d 0 R/Resources<</Font<</F1 3 0 R>>>>>>", n+1),
			fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(body), body))
	}
	objs[1] = fmt.Sprintf("<</Type/Pages/Count %d/Kids[%s]>>", len(texts), strings.Join(kids, " "))

	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, o := range objs {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, start)
	return b.Bytes()
}

// One test for everything about PDF: starting the engine is slow.
func TestPDF(t *testing.T) {
	doc, err := Load(write(t, "a.pdf", makePDF("Hello from page one", "")))
	require.NoError(t, err)
	lines := doc.Render(60, 20)
	requireFits(t, lines, 60)
	out := plain(lines)
	assert.Contains(t, out, "Page 1 of 2")
	assert.Contains(t, out, "Hello from page one")
	assert.Contains(t, out, "Page 2 of 2")
	assert.Contains(t, out, "drawn as a picture")
	assert.Contains(t, strings.Join(lines, ""), "8;2;0;0;255m", "the blue page is drawn")

	_, err = Load(write(t, "a.pdf", []byte("not a pdf")))
	assert.EqualError(t, err, damaged(PDF).Error())

	_, err = Load(write(t, "b.pdf", makePDF("Still works after an error")))
	assert.NoError(t, err)
}
