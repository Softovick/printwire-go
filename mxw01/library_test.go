package mxw01

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestFrame(t *testing.T) {
	got := Frame(CmdStatus, []byte{0})
	want := []byte{0x22, 0x21, 0xA1, 0x00, 0x01, 0x00, 0x00, 0x00, 0xFF}
	if !bytes.Equal(got, want) {
		t.Fatalf("frame = % x, want % x", got, want)
	}
}

func TestFrameTail(t *testing.T) {
	learn := FrameTail(CmdLearn, []byte{0}, 0)
	wantLearn := []byte{0x22, 0x21, 0xB2, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00}
	if !bytes.Equal(learn, wantLearn) {
		t.Fatalf("learn frame = % x, want % x", learn, wantLearn)
	}
	position := FrameTail(CmdFeed, []byte{0, 0}, 0)
	wantPosition := []byte{0x22, 0x21, 0xA3, 0x00, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00}
	if !bytes.Equal(position, wantPosition) {
		t.Fatalf("position frame = % x, want % x", position, wantPosition)
	}
}

func TestPrintMode(t *testing.T) {
	if mode, tail := printMode(false, false); mode != Mode1bpp || tail != 0 {
		t.Fatalf("continuous mode = %#x tail %#x", mode, tail)
	}
	if mode, tail := printMode(false, true); mode != ModeLabelGap || tail != 0 {
		t.Fatalf("label mode = %#x tail %#x", mode, tail)
	}
	if mode, tail := printMode(true, true); mode != ModeLabelGap || tail != 0 {
		t.Fatalf("label gray mode = %#x tail %#x", mode, tail)
	}
}

func TestNotification(t *testing.T) {
	raw := []byte{0x22, 0x21, 0xA1, 0x03, 0x02, 0x00, 0x11, 0x22, 0x00}
	n, ok := ParseNotification(raw)
	if !ok || n.Command != CmdStatus || !bytes.Equal(n.Payload, []byte{0x11, 0x22}) {
		t.Fatalf("parse = %+v, %v", n, ok)
	}
	if _, ok := ParseNotification([]byte{0x22, 0x21, 0xA1, 0, 9, 0}); ok {
		t.Fatal("accepted a truncated frame")
	}
}

func TestCRC(t *testing.T) {
	if got := CRC8([]byte("123456789")); got != 0xF4 {
		t.Fatalf("crc = %#02x", got)
	}
}

func TestStatus(t *testing.T) {
	// idle, supply 100, 21 C, no error, paper loaded
	st, err := parseStatus([]byte{0x00, 0x00, 0x00, 0x64, 0x15, 0, 0, 0, 0x82, 0})
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StateIdle || st.Supply != 100 || st.Temperature != 21 || st.ErrorCode != 0 || !st.Paper {
		t.Fatalf("status = %+v", st)
	}
	if err := st.Err(); err != nil {
		t.Fatal(err)
	}
	empty := st
	empty.Paper = false
	empty.ErrorCode = 0
	if err := empty.Err(); err != ErrNoPaper {
		t.Fatalf("empty roll error = %v", err)
	}
}

func TestBitmapPacking(t *testing.T) {
	b := NewBitmap(2, false)
	b.Set(0, 0)
	b.Set(8, 0)
	b.Set(383, 1)
	if b.Data[0] != 1 || b.Data[1] != 1 {
		t.Fatalf("row 0 = % x", b.Data[:2])
	}
	if b.Data[48+47]&0x80 == 0 {
		t.Fatal("last pixel not set")
	}
	g := NewBitmap(1, true)
	g.SetGray(0, 0, 15)
	g.SetGray(1, 0, 3)
	if g.Data[0] != 0xF3 {
		t.Fatalf("4bpp = %#02x", g.Data[0])
	}
}

func TestRenderTextCyrillic(t *testing.T) {
	bm, err := RenderText("Привет, мир!\nMXW01", TextOptions{SizePt: 12}, Roll58)
	if err != nil {
		t.Fatal(err)
	}
	if bm.Height < 40 || len(bm.Data) != bm.Height*48 {
		t.Fatalf("bitmap %+v", bm)
	}
	black := 0
	for _, v := range bm.Data {
		for v != 0 {
			black += int(v & 1)
			v >>= 1
		}
	}
	if black < 200 {
		t.Fatalf("only %d black pixels; Cyrillic glyphs missing?", black)
	}
}

func TestRenderTextLabel(t *testing.T) {
	bm, err := RenderText("Label", TextOptions{SizePt: 10, Align: AlignCenter}, Label50x30)
	if err != nil {
		t.Fatal(err)
	}
	if bm.Height != Label50x30.LabelHeight {
		t.Fatalf("height = %d", bm.Height)
	}
	_, err = RenderText(strings.Repeat("X\n", 40), TextOptions{SizePt: 20}, Label30x20)
	if err == nil {
		t.Fatal("expected label overflow")
	}
}

func TestRenderImage(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			img.SetGray(x, y, color.Gray{Y: uint8(x * 255 / 199)})
		}
	}
	bm, err := RenderImage(img, ImageOptions{Dither: DitherFloydSteinberg}, Roll58)
	if err != nil {
		t.Fatal(err)
	}
	if bm.Height != 200 || len(bm.Data) != bm.Height*48 {
		t.Fatalf("bitmap %d lines, %d bytes", bm.Height, len(bm.Data))
	}
	again, _ := RenderImage(img, ImageOptions{Dither: DitherFloydSteinberg}, Roll58)
	if !bytes.Equal(bm.Data, again.Data) {
		t.Fatal("dithering is not deterministic")
	}
	gray, err := RenderImage(img, ImageOptions{Gray: true}, Roll58)
	if err != nil {
		t.Fatal(err)
	}
	if !gray.Gray || len(gray.Data) != gray.Height*192 {
		t.Fatalf("gray bitmap %d lines, %d bytes", gray.Height, len(gray.Data))
	}
	rot, err := RenderImage(img, ImageOptions{Rotate: 90}, Roll58)
	if err != nil {
		t.Fatal(err)
	}
	if rot.Height != 752 { // rotated 100x200 scaled to 368 wide + margins
		t.Fatalf("rotated height = %d", rot.Height)
	}
}

func TestPaper(t *testing.T) {
	p, err := PaperByName("label40x30")
	if err != nil || p.PrintableWidth != 320 || p.LabelHeight != 240 {
		t.Fatalf("paper = %+v, %v", p, err)
	}
	if (Paper{WidthMM: 50}).Printable() != Width {
		t.Fatal("narrow paper not clamped to head width")
	}
}

func TestExactImage(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 384, 240))
	for y := 0; y < 240; y++ {
		for x := 0; x < 384; x++ {
			v := uint8(255)
			if x < 192 {
				v = 0
			}
			img.SetGray(x, y, color.Gray{Y: v})
		}
	}
	bm, err := RenderImage(img, ImageOptions{Fit: FitNone, Dither: DitherNone}, Label50x30)
	if err != nil {
		t.Fatal(err)
	}
	if bm.Height != 240 || len(bm.Data) != 240*48 {
		t.Fatalf("exact label = %d lines, %d bytes", bm.Height, len(bm.Data))
	}
	if bm.Data[0]&1 == 0 {
		t.Fatal("left pixel missing")
	}
	if bm.Data[47]&0x80 != 0 {
		t.Fatal("right pixel should be white")
	}
	roll, err := RenderImage(img, ImageOptions{Fit: FitNone, Dither: DitherNone}, Roll58)
	if err != nil {
		t.Fatal(err)
	}
	if roll.Height != 240 {
		t.Fatalf("exact roll height = %d", roll.Height)
	}
	wide := image.NewGray(image.Rect(0, 0, 400, 10))
	if _, err := RenderImage(wide, ImageOptions{Fit: FitNone}, Roll58); err == nil {
		t.Fatal("expected width error")
	}
	narrowPaper := image.NewGray(image.Rect(0, 0, 384, 10))
	if _, err := RenderImage(narrowPaper, ImageOptions{Fit: FitNone}, Label40x30); err == nil {
		t.Fatal("expected paper-width error")
	}
}
