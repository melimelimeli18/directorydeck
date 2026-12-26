package preview

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif" // decoders
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	_ "golang.org/x/image/bmp" // decoders
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/avitaltamir/vibecommander/internal/theme"
)

const (
	maxPixels = 100_000_000 // decoding needs about 4 bytes per pixel
	keepWidth = 1000        // no terminal is wider, so don't keep more
)

// picture is a decoded image, already made smaller than a big screen.
type picture struct {
	img           image.Image
	format        string
	width, height int // of the original
	size          int64
}

func loadPicture(data []byte) (picture, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return picture{}, err
	}
	if cfg.Width < 1 || cfg.Height < 1 {
		return picture{}, damaged(Image)
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return picture{}, userError(fmt.Sprintf("This picture is too large to preview (%d × %d pixels).", cfg.Width, cfg.Height))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return picture{}, err
	}
	w, h := fit(cfg.Width, cfg.Height, keepWidth, keepWidth)
	return picture{
		img: scale(img, w, h), format: strings.ToUpper(format),
		width: cfg.Width, height: cfg.Height, size: int64(len(data)),
	}, nil
}

func (p picture) render(width, height int) []string {
	muted := lipgloss.NewStyle().Foreground(theme.MutedLavender)
	info := fmt.Sprintf("%d × %d %s · %s · drawn with blocks, small details are lost",
		p.width, p.height, p.format, FormatSize(p.size))
	lines := []string{muted.Render(ansi.Truncate(info, width, "…")), ""}
	return append(lines, drawPicture(p.img, width, max(height-len(lines), 1))...)
}

// drawPicture draws img in at most cols × rows cells, centred. One cell holds
// two pixels: the colour of "▀" is the upper one, its background the lower one.
func drawPicture(img image.Image, cols, rows int) []string {
	b := img.Bounds()
	w, h := fit(b.Dx(), b.Dy(), cols, rows*2)
	px := scale(img, w, h)
	indent := strings.Repeat(" ", (cols-w)/2)

	lines := make([]string, 0, (h+1)/2)
	for y := 0; y < h; y += 2 {
		var line strings.Builder
		line.WriteString(indent)
		last := ""
		for x := 0; x < w; x++ {
			style, glyph := cell(px, x, y)
			if style != last {
				line.WriteString("\x1b[0m" + style)
				last = style
			}
			line.WriteString(glyph)
		}
		line.WriteString("\x1b[0m")
		lines = append(lines, line.String())
	}
	return lines
}

// cell returns the colours and the character for the pixels at y and y+1.
// Transparent pixels show the background of the terminal.
func cell(px *image.NRGBA, x, y int) (style, glyph string) {
	color := func(y int) (string, bool) {
		if y >= px.Rect.Dy() {
			return "", false
		}
		c := px.NRGBAAt(x, y)
		return fmt.Sprintf("8;2;%d;%d;%dm", c.R, c.G, c.B), c.A >= 128
	}
	top, hasTop := color(y)
	bottom, hasBottom := color(y + 1)
	switch {
	case hasTop && hasBottom:
		return "\x1b[3" + top + "\x1b[4" + bottom, "▀"
	case hasTop:
		return "\x1b[3" + top, "▀"
	case hasBottom:
		return "\x1b[3" + bottom, "▄"
	}
	return "", " "
}

// fit returns the largest size with the shape of w × h that is within
// maxW × maxH. It never makes a picture larger.
func fit(w, h, maxW, maxH int) (int, int) {
	ratio := min(1, float64(maxW)/float64(w), float64(maxH)/float64(h))
	return max(int(float64(w)*ratio), 1), max(int(float64(h)*ratio), 1)
}

func scale(img image.Image, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)
	return out
}
