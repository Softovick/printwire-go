package mxw01

import (
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"

	"golang.org/x/image/draw"
)

// Dither selects how grayscale is reduced for 1bpp printing.
type Dither int

const (
	DitherFloydSteinberg Dither = iota
	DitherAtkinson
	DitherNone
)

// Fit selects how an image is scaled into the printable area.
type Fit int

const (
	FitContain Fit = iota
	FitCover
	FitStretch
	// FitNone prints the image 1:1 without scaling or implicit margins.
	// The image must be at most 384 dots wide; a label must be at most one
	// label tall. Narrower images are centered with white margins.
	FitNone
)

// ImageOptions controls image rendering. Zero values select sensible defaults.
type ImageOptions struct {
	Dither    Dither
	Threshold uint8 // 1bpp threshold, default 128
	Invert    bool
	Rotate    int // clockwise degrees: 0, 90, 180, 270
	Fit       Fit
	Gray      bool // use the printer's 16-level 4bpp mode
	Margin    int  // dots, default 8
}

// DecodeImage decodes PNG, JPEG or GIF.
func DecodeImage(r io.Reader) (image.Image, error) {
	img, _, err := image.Decode(r)
	if err != nil {
		return nil, fmt.Errorf("mxw01: decode image: %w", err)
	}
	return img, nil
}

// RenderImageFile decodes a file and renders it.
func RenderImageFile(path string, opt ImageOptions, paper Paper) (*Bitmap, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := DecodeImage(f)
	if err != nil {
		return nil, err
	}
	return RenderImage(img, opt, paper)
}

// RenderImage scales an image into the paper area, dithers it and returns a
// bitmap. For labels the result is exactly one label tall.
func RenderImage(img image.Image, opt ImageOptions, paper Paper) (*Bitmap, error) {
	if opt.Margin <= 0 {
		opt.Margin = 8
	}
	if opt.Threshold == 0 {
		opt.Threshold = 128
	}
	if opt.Rotate%90 != 0 {
		return nil, fmt.Errorf("%w: rotation %d", ErrUnsupported, opt.Rotate)
	}

	gray := rotateGray(toGray(img), opt.Rotate)
	if opt.Fit == FitNone {
		return renderExact(gray, opt, paper)
	}
	boxWidth := paper.Printable() - 2*opt.Margin
	boxHeight := 0
	if paper.IsLabel() {
		boxHeight = paper.LabelHeight - 2*opt.Margin
	}
	if boxWidth <= 0 || (paper.IsLabel() && boxHeight <= 0) {
		return nil, fmt.Errorf("mxw01: paper %q has no printable area", paper.Name)
	}

	scaled := fitGray(gray, boxWidth, boxHeight, opt.Fit)
	height := scaled.Bounds().Dy() + 2*opt.Margin
	if paper.IsLabel() {
		height = paper.LabelHeight
	}
	canvas := image.NewGray(image.Rect(0, 0, Width, height))
	for i := range canvas.Pix {
		canvas.Pix[i] = 255
	}
	x := (Width - scaled.Bounds().Dx()) / 2
	y := opt.Margin
	if paper.IsLabel() {
		y = (height - scaled.Bounds().Dy()) / 2
	}
	draw.Draw(canvas, image.Rect(x, y, x+scaled.Bounds().Dx(), y+scaled.Bounds().Dy()),
		scaled, scaled.Bounds().Min, draw.Src)

	return bitmapFromGray(canvas, opt), nil
}

// renderExact places the image without resampling. QR codes and pre-rendered
// labels must use this mode: scaling changes module widths and destroys them.
func renderExact(gray *image.Gray, opt ImageOptions, paper Paper) (*Bitmap, error) {
	w, h := gray.Bounds().Dx(), gray.Bounds().Dy()
	if limit := paper.Printable(); w > limit {
		return nil, fmt.Errorf("%w: image is %d dots wide, paper allows %d", ErrUnsupported, w, limit)
	}
	height := h
	if paper.IsLabel() {
		if h > paper.LabelHeight {
			return nil, fmtTooTall(h, paper.LabelHeight)
		}
		height = paper.LabelHeight
	}
	canvas := image.NewGray(image.Rect(0, 0, Width, height))
	for i := range canvas.Pix {
		canvas.Pix[i] = 255
	}
	x := (Width - w) / 2
	y := 0
	if paper.IsLabel() {
		y = (height - h) / 2
	}
	draw.Draw(canvas, image.Rect(x, y, x+w, y+h), gray, gray.Bounds().Min, draw.Src)
	return bitmapFromGray(canvas, opt), nil
}

func toGray(img image.Image) *image.Gray {
	b := img.Bounds()
	out := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			r, g, bl := uint32(c.R), uint32(c.G), uint32(c.B)
			if c.A != 255 {
				a := uint32(c.A)
				r = (r*a + 255*(255-a)) / 255
				g = (g*a + 255*(255-a)) / 255
				bl = (bl*a + 255*(255-a)) / 255
			}
			out.Pix[y*out.Stride+x] = uint8((299*r + 587*g + 114*bl) / 1000)
		}
	}
	return out
}

func rotateGray(src *image.Gray, deg int) *image.Gray {
	deg = ((deg % 360) + 360) % 360
	if deg == 0 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	var out *image.Gray
	switch deg {
	case 90:
		out = image.NewGray(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out.Pix[x*out.Stride+(h-1-y)] = src.Pix[y*src.Stride+x]
			}
		}
	case 180:
		out = image.NewGray(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out.Pix[(h-1-y)*out.Stride+(w-1-x)] = src.Pix[y*src.Stride+x]
			}
		}
	case 270:
		out = image.NewGray(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out.Pix[(w-1-x)*out.Stride+y] = src.Pix[y*src.Stride+x]
			}
		}
	default:
		return src
	}
	return out
}

func fitGray(src *image.Gray, boxWidth, boxHeight int, fit Fit) *image.Gray {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w == 0 || h == 0 {
		return src
	}
	var sx, sy float64
	switch fit {
	case FitCover:
		if boxHeight <= 0 {
			boxHeight = h
		}
		s := math.Max(float64(boxWidth)/float64(w), float64(boxHeight)/float64(h))
		sx, sy = s, s
	case FitStretch:
		if boxHeight <= 0 {
			boxHeight = h
		}
		sx, sy = float64(boxWidth)/float64(w), float64(boxHeight)/float64(h)
	default:
		s := float64(boxWidth) / float64(w)
		if boxHeight > 0 && float64(h)*s > float64(boxHeight) {
			s = float64(boxHeight) / float64(h)
		}
		sx, sy = s, s
	}
	nw := max(1, int(math.Round(float64(w)*sx)))
	nh := max(1, int(math.Round(float64(h)*sy)))
	out := image.NewGray(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(out, out.Bounds(), src, src.Bounds(), draw.Src, nil)

	if fit == FitCover && boxHeight > 0 {
		if nw > boxWidth || nh > boxHeight {
			x0 := max(0, (nw-boxWidth)/2)
			y0 := max(0, (nh-boxHeight)/2)
			crop := image.NewGray(image.Rect(0, 0, boxWidth, boxHeight))
			draw.Draw(crop, crop.Bounds(), out, image.Point{X: x0, Y: y0}, draw.Src)
			return crop
		}
	}
	return out
}

func bitmapFromGray(img *image.Gray, opt ImageOptions) *Bitmap {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	threshold := int(opt.Threshold)
	if threshold == 0 {
		threshold = 128
	}
	buf := make([]int, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := int(img.Pix[y*img.Stride+x])
			if opt.Invert {
				v = 255 - v
			}
			buf[y*w+x] = v
		}
	}

	out := NewBitmap(h, opt.Gray)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if opt.Gray {
				level := (buf[i] + 8) / 17
				if level < 0 {
					level = 0
				} else if level > 15 {
					level = 15
				}
				target := level * 17
				err := buf[i] - target
				out.SetGray(x, y, 15-level)
				if opt.Dither != DitherNone {
					spreadGray(buf, w, h, x, y, err, opt.Dither)
				}
				continue
			}
			target := 255
			if buf[i] < threshold {
				target = 0
			}
			err := buf[i] - target
			if target == 0 {
				out.Set(x, y)
			}
			if opt.Dither != DitherNone {
				spread1bpp(buf, w, h, x, y, err, opt.Dither)
			}
		}
	}
	return out
}

func spread1bpp(buf []int, w, h, x, y, err int, d Dither) {
	if d == DitherAtkinson {
		for _, p := range []struct{ dx, dy int }{
			{1, 0}, {2, 0}, {-1, 1}, {0, 1}, {1, 1}, {0, 2},
		} {
			nx, ny := x+p.dx, y+p.dy
			if nx >= 0 && nx < w && ny >= 0 && ny < h {
				buf[ny*w+nx] += err / 8
			}
		}
		return
	}
	for _, p := range []struct {
		dx, dy, num int
	}{
		{1, 0, 7}, {-1, 1, 3}, {0, 1, 5}, {1, 1, 1},
	} {
		nx, ny := x+p.dx, y+p.dy
		if nx >= 0 && nx < w && ny >= 0 && ny < h {
			buf[ny*w+nx] += err * p.num / 16
		}
	}
}

func spreadGray(buf []int, w, h, x, y, err int, d Dither) {
	spread1bpp(buf, w, h, x, y, err, d)
}
