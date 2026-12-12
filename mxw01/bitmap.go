package mxw01

import "fmt"

// Bitmap is a packed page ready for the printer. Width is always 384 dots;
// narrower paper is represented by white margins.
//
// In 1bpp mode each row is 48 bytes and the leftmost pixel is bit 0. A set bit
// is an ink dot. In 4bpp mode each row is 192 bytes, two pixels per byte with
// the left pixel in the high nibble; 0 is white and 15 is black.
type Bitmap struct {
	Height int
	Gray   bool
	Data   []byte
}

// NewBitmap returns a white bitmap.
func NewBitmap(height int, gray bool) *Bitmap {
	rowBytes := Width / 8
	if gray {
		rowBytes = Width / 2
	}
	return &Bitmap{Height: height, Gray: gray, Data: make([]byte, height*rowBytes)}
}

// RowBytes returns the number of bytes in one raster row.
func (b *Bitmap) RowBytes() int {
	if b.Gray {
		return Width / 2
	}
	return Width / 8
}

// Set marks a black pixel in a 1bpp bitmap.
func (b *Bitmap) Set(x, y int) {
	if x < 0 || x >= Width || y < 0 || y >= b.Height || b.Gray {
		return
	}
	b.Data[y*b.RowBytes()+x/8] |= 1 << (x % 8)
}

// SetGray sets a 4bpp pixel. ink is 0 (white) to 15 (black).
func (b *Bitmap) SetGray(x, y, ink int) {
	if x < 0 || x >= Width || y < 0 || y >= b.Height || !b.Gray {
		return
	}
	if ink < 0 {
		ink = 0
	} else if ink > 15 {
		ink = 15
	}
	i := y*b.RowBytes() + x/2
	if x%2 == 0 {
		b.Data[i] |= byte(ink) << 4
	} else {
		b.Data[i] |= byte(ink)
	}
}

// Clone returns a deep copy.
func (b *Bitmap) Clone() *Bitmap {
	return &Bitmap{Height: b.Height, Gray: b.Gray, Data: append([]byte(nil), b.Data...)}
}

// AppendBlank adds n white rows.
func (b *Bitmap) AppendBlank(n int) {
	if n <= 0 {
		return
	}
	b.Data = append(b.Data, make([]byte, n*b.RowBytes())...)
	b.Height += n
}

// CenterLabel returns the bitmap centered vertically on a label of the given
// height. It is an error if the bitmap is taller than the label.
func (b *Bitmap) CenterLabel(labelHeight int) (*Bitmap, error) {
	if b.Height > labelHeight {
		return nil, fmtTooTall(b.Height, labelHeight)
	}
	out := NewBitmap(labelHeight, b.Gray)
	y0 := (labelHeight - b.Height) / 2
	copy(out.Data[y0*out.RowBytes():], b.Data)
	return out, nil
}

func fmtTooTall(content, label int) error {
	return fmt.Errorf("%w: %d dots on a %d-dot label", ErrTooTall, content, label)
}
