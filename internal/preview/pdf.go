package preview

// PDF files are read with PDFium (the engine in Chrome), compiled to
// WebAssembly. Nothing has to be installed, and the engine runs in a sandbox
// without access to files. Preparing it takes several seconds the first time;
// the result is kept in the user's cache folder, so later starts are quick.

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	pdfium "github.com/klippa-app/go-pdfium"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"

	"github.com/avitaltamir/vibecommander/internal/theme"
)

const (
	maxPages     = 200 // pages read from one file
	maxPictures  = 20  // pages without text that are drawn as a picture
	pictureWidth = 400
	textWidth    = 100 // longer lines are hard to read
)

type pdfPage struct {
	text    string
	picture image.Image // only when the page has no text, e.g. a scan
}

type pdfDoc struct {
	pages []pdfPage
	total int
}

// engine starts PDFium once. A failed start is tried again next time.
var engine struct {
	sync.Mutex
	pool pdfium.Pool
}

func startEngine() (pdfium.Pool, error) {
	engine.Lock()
	defer engine.Unlock()
	if engine.pool != nil {
		return engine.pool, nil
	}
	config := wazero.NewRuntimeConfig()
	if dir, err := os.UserCacheDir(); err == nil {
		// Without a cache it still works, only slower.
		if cache, err := wazero.NewCompilationCacheWithDir(filepath.Join(dir, "directorydeck", "pdf")); err == nil {
			config = config.WithCompilationCache(cache)
		}
	}
	pool, err := webassembly.Init(webassembly.Config{
		MaxIdle: 1, MaxTotal: 1,
		RuntimeConfig: config,
		FSConfig:      wazero.NewFSConfig(), // no files
	})
	if err != nil {
		return nil, userError("Couldn't start the PDF reader.")
	}
	engine.pool = pool
	return pool, nil
}

func loadPDF(data []byte) (pdfDoc, error) {
	pool, err := startEngine()
	if err != nil {
		return pdfDoc{}, err
	}
	reader, err := pool.GetInstance(time.Minute)
	if err != nil {
		return pdfDoc{}, userError("The PDF reader is still busy with another file. Try again in a moment.")
	}
	defer reader.Close()

	opened, err := reader.OpenDocument(&requests.OpenDocument{File: &data})
	if errors.Is(err, pdfiumerrors.ErrPassword) {
		return pdfDoc{}, userError("This PDF is protected with a password, so it can't be previewed.")
	}
	if err != nil {
		return pdfDoc{}, err
	}
	count, err := reader.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: opened.Document})
	if err != nil {
		return pdfDoc{}, err
	}

	doc := pdfDoc{total: count.PageCount}
	pictures := 0
	for i := range min(doc.total, maxPages) {
		page := requests.Page{ByIndex: &requests.PageByIndex{Document: opened.Document, Index: i}}
		var p pdfPage
		// One unreadable page doesn't hide the others.
		if text, err := reader.GetPageText(&requests.GetPageText{Page: page}); err == nil {
			p.text = strings.TrimSpace(cleanText(text.Text))
		}
		if p.text == "" && pictures < maxPictures {
			pictures++
			p.picture = drawPage(reader, page)
		}
		doc.pages = append(doc.pages, p)
	}
	return doc, nil
}

func drawPage(reader pdfium.Pdfium, page requests.Page) image.Image {
	r, err := reader.RenderPageInPixels(&requests.RenderPageInPixels{Page: page, Width: pictureWidth, Height: 3 * pictureWidth})
	if err != nil {
		return nil
	}
	defer r.Cleanup()
	b := r.Result.Image.Bounds()
	return scale(r.Result.Image, b.Dx(), b.Dy()) // the original is freed by Cleanup
}

func (d pdfDoc) render(width int) []string {
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)
	head := lipgloss.NewStyle().Foreground(theme.CyberCyan).Bold(true)
	text := lipgloss.NewStyle().Foreground(theme.Silver)
	width = min(width, textWidth)

	var lines []string
	add := func(style lipgloss.Style, s string) {
		for _, l := range strings.Split(ansi.Wrap(s, width, ""), "\n") {
			lines = append(lines, style.Render(l))
		}
	}
	add(muted, "Text of the PDF. The page layout and pictures are not shown.")
	for i, p := range d.pages {
		lines = append(lines, "")
		add(head, fmt.Sprintf("Page %d of %d", i+1, d.total))
		switch {
		case p.text != "":
			add(text, p.text)
		case p.picture != nil:
			add(muted, "No text on this page, so it is drawn as a picture.")
			b := p.picture.Bounds()
			lines = append(lines, drawPicture(p.picture, width, b.Dy())...)
		default:
			add(muted, "No text on this page.")
		}
	}
	if d.total > len(d.pages) {
		lines = append(lines, "")
		add(muted, fmt.Sprintf("Only the first %d of %d pages are shown.", len(d.pages), d.total))
	}
	return lines
}
