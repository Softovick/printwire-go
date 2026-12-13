package mxw01

import (
	"fmt"
	"image"
	"math"
	"time"
)

// Job groups per-print settings. Use DefaultJob to get useful defaults.
type Job struct {
	Paper          Paper
	Intensity      byte
	Feed           int           // extra dots after continuous printing; 0 = DefaultFeed, negative = none
	Pacing         time.Duration // per raster row; 0 = 12 ms (1bpp) or 15 ms (4bpp)
	MaxTemperature int           // Celsius; 0 = DefaultMaxTemperature
}

// DefaultJob returns a job for the given paper with standard settings.
func DefaultJob(paper Paper) Job {
	return Job{
		Paper:          paper,
		Intensity:      DefaultIntensity,
		Feed:           DefaultFeed,
		MaxTemperature: DefaultMaxTemperature,
	}
}

func (j Job) defaults() Job {
	if j.Paper.WidthMM == 0 && j.Paper.PrintableWidth == 0 {
		j.Paper = Roll58
	}
	if j.Intensity == 0 {
		j.Intensity = DefaultIntensity
	}
	if j.MaxTemperature == 0 {
		j.MaxTemperature = DefaultMaxTemperature
	}
	return j
}

// PrintText renders UTF-8 text and prints it.
func (p *Printer) PrintText(text string, opt TextOptions, job Job) error {
	job = job.defaults()
	bm, err := RenderText(text, opt, job.Paper)
	if err != nil {
		return err
	}
	return p.PrintBitmap(bm, job)
}

// PrintImage renders an image and prints it.
func (p *Printer) PrintImage(img image.Image, opt ImageOptions, job Job) error {
	job = job.defaults()
	bm, err := RenderImage(img, opt, job.Paper)
	if err != nil {
		return err
	}
	return p.PrintBitmap(bm, job)
}

// PrintImageFile decodes and prints an image file.
func (p *Printer) PrintImageFile(path string, opt ImageOptions, job Job) error {
	job = job.defaults()
	bm, err := RenderImageFile(path, opt, job.Paper)
	if err != nil {
		return err
	}
	return p.PrintBitmap(bm, job)
}

// PrintBitmap prints a prepared bitmap. With label paper the bitmap is
// centered on one label and the printer positions to the next gap.
func (p *Printer) PrintBitmap(bm *Bitmap, job Job) error {
	if bm == nil || bm.Height <= 0 {
		return fmt.Errorf("mxw01: empty bitmap")
	}
	job = job.defaults()
	if job.Paper.IsLabel() {
		return p.PrintLabel(bm, job)
	}
	feed := job.Feed
	if feed == 0 {
		feed = DefaultFeed
	}
	if feed > 0 {
		bm = bm.Clone()
		bm.AppendBlank(feed)
	}
	return p.print(bm, job)
}

// PrintLabel prints one label. The bitmap is centered vertically on the label;
// the printer stops at the next gap using the pitch learned by Calibrate.
func (p *Printer) PrintLabel(bm *Bitmap, job Job) error {
	job = job.defaults()
	if !job.Paper.IsLabel() {
		return fmt.Errorf("mxw01: paper %q is not a label medium", job.Paper.Name)
	}
	out, err := bm.CenterLabel(job.Paper.LabelHeight)
	if err != nil {
		return err
	}
	job.Feed = -1
	return p.print(out, job)
}

// Calibrate learns the label pitch and positions to the first gap. Use gap
// label paper; on continuous paper the printer cannot complete calibration.
func (p *Printer) Calibrate() error {
	ack, err := p.requestTail(CmdLearn, []byte{0}, 0x00, 30*time.Second)
	if err != nil {
		return err
	}
	if len(ack) > 0 && ack[0] != 0 {
		return &ProtocolError{Command: CmdLearn, Payload: ack}
	}
	time.Sleep(700 * time.Millisecond)
	return p.sendControlTail(CmdFeed, []byte{0, 0}, 0x00)
}

// PrintLabels prints count labels using render to produce each one.
func (p *Printer) PrintLabels(count int, job Job, render func(index int) (*Bitmap, error)) error {
	if count <= 0 {
		return fmt.Errorf("mxw01: label count must be positive")
	}
	job = job.defaults()
	if !job.Paper.IsLabel() {
		return fmt.Errorf("mxw01: paper %q is not a label medium", job.Paper.Name)
	}
	for i := 0; i < count; i++ {
		bm, err := render(i)
		if err != nil {
			return fmt.Errorf("mxw01: render label %d: %w", i+1, err)
		}
		if err := p.PrintLabel(bm, job); err != nil {
			return fmt.Errorf("mxw01: print label %d: %w", i+1, err)
		}
	}
	return nil
}

// Feed advances continuous paper by mm.
func (p *Printer) Feed(mm float64) error {
	if mm <= 0 {
		return fmt.Errorf("%w: feed %v mm", ErrUnsupported, mm)
	}
	return p.FeedLines(int(math.Ceil(mm * DotsPerMM)))
}

// FeedLines advances paper by the given number of dot rows (8 per mm).
func (p *Printer) FeedLines(lines int) error {
	if lines <= 0 {
		return fmt.Errorf("%w: feed %d lines", ErrUnsupported, lines)
	}
	return p.print(NewBitmap(lines, false), Job{
		Paper:          Roll58,
		Intensity:      DefaultIntensity,
		Feed:           -1,
		MaxTemperature: DefaultMaxTemperature,
	})
}

func (p *Printer) print(bm *Bitmap, job Job) error {
	if bm.Height > 0xFFFF {
		return fmt.Errorf("%w: %d lines exceeds the protocol limit", ErrUnsupported, bm.Height)
	}
	if len(bm.Data) != bm.Height*bm.RowBytes() {
		return fmt.Errorf("mxw01: bitmap data has %d bytes, want %d", len(bm.Data), bm.Height*bm.RowBytes())
	}

	status, err := p.Status()
	if err != nil {
		return err
	}
	if err := status.Err(); err != nil {
		return err
	}
	if status.Temperature > job.MaxTemperature {
		return fmt.Errorf("%w: %d C (limit %d C)", ErrTooHot, status.Temperature, job.MaxTemperature)
	}
	if err := p.SetIntensity(job.Intensity); err != nil {
		return err
	}

	mode, tail := printMode(bm.Gray, job.Paper.IsLabel())
	lines := bm.Height
	ack, err := p.requestTail(CmdPrint, []byte{
		byte(lines), byte(lines >> 8), byte(Width / 8), mode,
	}, tail, 3*time.Second)
	if err != nil {
		return err
	}
	if len(ack) == 0 || ack[0] != 0 {
		return &ProtocolError{Command: CmdPrint, Payload: ack}
	}

	pace := job.Pacing
	if pace <= 0 {
		pace = 12 * time.Millisecond
		if bm.Gray {
			pace = 15 * time.Millisecond
		}
	}
	checksum, err := p.stream(bm.Data, bm.RowBytes(), pace)
	if err != nil {
		_ = p.Cancel()
		return err
	}

	w := p.addWaiter()
	defer p.removeWaiter(w)
	if err := p.sendControlTail(CmdFlush, []byte{0}, tail); err != nil {
		return err
	}
	perLine := 15 * time.Millisecond
	if bm.Gray {
		perLine = 40 * time.Millisecond
	}
	timeout := 10*time.Second + time.Duration(lines)*perLine
	done, err := p.wait(w, CmdComplete, timeout)
	if err != nil {
		return err
	}
	if len(done) < 2 || done[0] != 0 {
		return &ProtocolError{Command: CmdComplete, Payload: done}
	}
	if done[1] != checksum {
		return fmt.Errorf("%w: sent %#02x, printer received %#02x", ErrChecksum, checksum, done[1])
	}
	return nil
}

func (p *Printer) stream(data []byte, rowBytes int, pace time.Duration) (byte, error) {
	var checksum byte
	for off := 0; off < len(data); off += rowBytes {
		row := data[off : off+rowBytes]
		for c := 0; c < len(row); c += 48 {
			end := min(c+48, len(row))
			if err := p.writeData(row[c:end]); err != nil {
				return 0, err
			}
			for _, b := range row[c:end] {
				checksum = crc8Update(checksum, b)
			}
		}
		time.Sleep(pace)
	}
	return checksum, nil
}

func printMode(gray, label bool) (mode, tail byte) {
	if label {
		return ModeLabelGap, 0x00
	}
	if gray {
		return Mode4bpp, 0x00
	}
	return Mode1bpp, 0x00
}

func (p *Printer) writeData(chunk []byte) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if _, err = p.data.WriteWithoutResponse(chunk); err == nil {
			return nil
		}
		time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
	}
	return fmt.Errorf("mxw01: send raster: %w", err)
}
