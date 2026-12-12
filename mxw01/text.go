package mxw01

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// TextAlign controls horizontal placement of text.
type TextAlign int

const (
	AlignLeft TextAlign = iota
	AlignCenter
	AlignRight
)

// TextOptions controls text rendering. Zero values select defaults.
type TextOptions struct {
	SizePt      float64 // 12
	Bold        bool    // synthetic bold
	Align       TextAlign
	LineSpacing float64 // 1.2
	Margin      int     // dots, 8
	Threshold   uint8   // 128
}

var goRegular = func() *opentype.Font {
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		panic(err)
	}
	return f
}()

// RenderText lays out UTF-8 text on the paper and returns a 1bpp bitmap.
// For labels the result is exactly one label tall and the text is centered
// vertically. For continuous roll the result has the text height plus margins;
// paper feed is added by the printer methods.
func RenderText(text string, opt TextOptions, paper Paper) (*Bitmap, error) {
	if opt.SizePt <= 0 {
		opt.SizePt = 12
	}
	if opt.LineSpacing <= 0 {
		opt.LineSpacing = 1.2
	}
	if opt.Margin == 0 {
		opt.Margin = 8
	}
	if opt.Threshold == 0 {
		opt.Threshold = 128
	}

	face, err := opentype.NewFace(goRegular, &opentype.FaceOptions{
		Size:    opt.SizePt,
		DPI:     203,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, fmt.Errorf("mxw01: create font face: %w", err)
	}
	defer face.Close()

	maxWidth := paper.Printable() - 2*opt.Margin
	if maxWidth <= 0 {
		return nil, fmt.Errorf("mxw01: paper %q has no printable width", paper.Name)
	}
	measure := func(s string) int {
		w := font.MeasureString(face, s).Ceil()
		if opt.Bold {
			w++
		}
		return w
	}
	lines := wrapText(text, maxWidth, measure)

	metrics := face.Metrics()
	lineHeight := int(math.Ceil(float64(metrics.Height) / 64 * opt.LineSpacing))
	contentHeight := len(lines) * lineHeight
	height := contentHeight + 2*opt.Margin
	if paper.IsLabel() {
		if contentHeight > paper.LabelHeight-2*opt.Margin {
			return nil, fmt.Errorf("%w: text needs %d dots on a %d-dot label", ErrTooTall, contentHeight, paper.LabelHeight)
		}
		height = paper.LabelHeight
	}

	img := image.NewGray(image.Rect(0, 0, Width, height))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Gray{Y: 255}), image.Point{}, draw.Src)
	d := font.Drawer{Dst: img, Src: image.Black, Face: face}

	left := (Width - paper.Printable()) / 2
	top := opt.Margin
	if paper.IsLabel() {
		top = (paper.LabelHeight - contentHeight) / 2
	}
	ascent := metrics.Ascent.Ceil()
	for i, line := range lines {
		w := measure(line)
		x := left + opt.Margin
		switch opt.Align {
		case AlignCenter:
			x += (maxWidth - w) / 2
		case AlignRight:
			x += maxWidth - w
		}
		baseline := top + i*lineHeight + ascent
		d.Dot = fixed.P(x, baseline)
		d.DrawString(line)
		if opt.Bold {
			d.Dot = fixed.P(x+1, baseline)
			d.DrawString(line)
		}
	}
	return bitmapFromGray(img, ImageOptions{Threshold: opt.Threshold, Dither: DitherNone}), nil
}

func wrapText(text string, limit int, measure func(string) int) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var out []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range words {
			for measure(word) > limit {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				cut := splitWord(word, limit, measure)
				out = append(out, cut)
				word = word[len(cut):]
			}
			if line == "" {
				line = word
				continue
			}
			candidate := line + " " + word
			if measure(candidate) <= limit {
				line = candidate
			} else {
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	return out
}

func splitWord(word string, limit int, measure func(string) int) string {
	runes := []rune(word)
	n := len(runes)
	for n > 1 && measure(string(runes[:n])) > limit {
		n--
	}
	return string(runes[:max(n, 1)])
}
