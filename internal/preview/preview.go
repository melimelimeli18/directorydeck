// Package preview draws Markdown, pictures and PDF files as terminal text.
//
// Load does the slow work (reading, decoding) and is meant to run in the
// background. Doc.Render only lays the result out for a given size.
package preview

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Kind is a type of file that can be previewed.
type Kind int

const (
	None Kind = iota
	Markdown
	Image
	PDF
)

// KindOf tells from the file name which preview a file has.
func KindOf(path string) Kind {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdown", ".mkd":
		return Markdown
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff":
		return Image
	case ".pdf":
		return PDF
	}
	return None
}

// IsBinary reports whether the file itself can't be read as text.
func (k Kind) IsBinary() bool { return k == Image || k == PDF }

func (k Kind) String() string {
	switch k {
	case Markdown:
		return "Markdown file"
	case Image:
		return "Picture"
	case PDF:
		return "PDF document"
	}
	return "File"
}

// Files above these sizes are refused instead of freezing the app.
const (
	maxMarkdownBytes = 2 << 20
	maxFileBytes     = 200 << 20
)

// userError is an error whose text can be shown as it is.
type userError string

func (e userError) Error() string { return string(e) }

// Doc is a loaded file, ready to be drawn at any size.
type Doc struct {
	Kind Kind

	markdown string
	picture  picture
	pdf      pdfDoc
}

// Load reads and decodes a file. Every error it returns is a plain sentence
// that can be shown to the user.
func Load(path string) (doc *Doc, err error) {
	kind := KindOf(path)
	defer func() {
		if recover() != nil { // a damaged file must not take the app down
			doc, err = nil, damaged(kind)
		}
	}()

	info, err := os.Stat(path)
	if err != nil {
		return nil, readError(err)
	}
	limit := int64(maxFileBytes)
	if kind == Markdown {
		limit = maxMarkdownBytes
	}
	if info.Size() > limit {
		return nil, userError(fmt.Sprintf("This file is too large to preview (%s, the limit is %s).",
			FormatSize(info.Size()), FormatSize(limit)))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, readError(err)
	}

	doc = &Doc{Kind: kind}
	switch kind {
	case Markdown:
		doc.markdown = cleanText(string(data))
	case Image:
		doc.picture, err = loadPicture(data)
	case PDF:
		doc.pdf, err = loadPDF(data)
	default:
		return nil, userError("This type of file has no preview.")
	}
	var plain userError
	if err != nil && !errors.As(err, &plain) {
		err = damaged(kind)
	}
	if err != nil {
		return nil, err
	}
	return doc, nil
}

// Render lays the document out. No line is wider than width. Pictures also
// fit in height; everything else can be longer and is meant to be scrolled.
func (d *Doc) Render(width, height int) []string {
	if width < 1 || height < 1 {
		return nil
	}
	switch d.Kind {
	case Markdown:
		return renderMarkdown(d.markdown, width)
	case Image:
		return d.picture.render(width, height)
	case PDF:
		return d.pdf.render(width)
	}
	return nil
}

func readError(err error) error {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return userError("This file no longer exists.")
	case errors.Is(err, os.ErrPermission):
		return userError("You don't have permission to read this file.")
	}
	return userError("Couldn't read this file.")
}

func damaged(k Kind) error {
	switch k {
	case Image:
		return userError("Couldn't open this picture. It may be damaged, or not really a picture.")
	case PDF:
		return userError("Couldn't open this PDF. It may be damaged, or not really a PDF.")
	}
	return userError("Couldn't preview this file.")
}

// cleanText drops control characters, so a file can't send commands to the
// terminal. Line breaks stay; tabs become spaces.
func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if (r != '\n' && unicode.IsControl(r)) || r == '\ufeff' {
			return -1
		}
		return r
	}, s)
}

// FormatSize writes a file size the way people read it.
func FormatSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}
