package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/softovick/printwire-go/mxw01"
)

type common struct {
	addr    *string
	timeout *time.Duration
}

func addCommon(fs *flag.FlagSet) common {
	return common{
		addr:    fs.String("addr", "", "BLE name or MAC address (default: first MXW01 found)"),
		timeout: fs.Duration("timeout", 20*time.Second, "scan timeout"),
	}
}

func (c common) open() (*mxw01.Printer, error) {
	return mxw01.Open(*c.addr, *c.timeout)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "scan":
		err = scan(os.Args[2:])
	case "status":
		err = status(os.Args[2:])
	case "battery":
		err = battery(os.Args[2:])
	case "version":
		err = version(os.Args[2:])
	case "calibrate":
		err = calibrate(os.Args[2:])
	case "text":
		err = text(os.Args[2:])
	case "image":
		err = imageCmd(os.Args[2:])
	case "feed":
		err = feed(os.Args[2:])
	case "keepalive":
		err = keepalive(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `printwire - printer driver toolkit (MXW01 driver)

Usage:
  printwire scan      [-all] [-timeout 20s]
  printwire status    [-addr NAME] [-timeout 20s]
  printwire battery   [-addr NAME]
  printwire version   [-addr NAME]
  printwire calibrate [-addr NAME]
  printwire text      [-paper roll58|roll40|label50x30|...] [-size 12] [-bold]
                      [-align left|center|right] [-copies 1] [-feed 80] "text"
  printwire image     [-paper ...] [-dither floyd|atkinson|none] [-threshold 128]
                      [-rotate 0|90|180|270] [-fit contain|cover|stretch|none] [-gray]
                      [-invert] [-copies 1] [-feed 80] file.png
  printwire feed      [-mm 20]
  printwire keepalive [-interval 5m]

Common flags: -addr, -timeout
`)
	os.Exit(2)
}

func calibrate(args []string) error {
	fs := flag.NewFlagSet("calibrate", flag.ExitOnError)
	c := addCommon(fs)
	fs.Parse(args)
	p, err := c.open()
	if err != nil {
		return err
	}
	defer p.Close()
	if err := p.Calibrate(); err != nil {
		return err
	}
	fmt.Println("calibrated")
	return nil
}

func scan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	all := fs.Bool("all", false, "show all BLE devices, not only printers")
	timeout := fs.Duration("timeout", 10*time.Second, "scan timeout")
	fs.Parse(args)
	devices, err := mxw01.Scan(context.Background(), *timeout)
	if err != nil {
		return err
	}
	for _, d := range devices {
		if !*all && !d.IsPrinter() {
			continue
		}
		mark := " "
		if d.IsPrinter() {
			mark = "*"
		}
		fmt.Printf("%s %-20s %-17s %4d dBm  %s\n", mark, d.Name, d.Address, d.RSSI, strings.Join(d.Services, ","))
	}
	return nil
}

func status(args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	c := addCommon(fs)
	fs.Parse(args)
	p, err := c.open()
	if err != nil {
		return err
	}
	defer p.Close()
	st, err := p.Status()
	if err != nil {
		return err
	}
	fmt.Printf("state:       %s\n", st.State)
	fmt.Printf("supply:      %d%% (sags under load)\n", st.Supply)
	fmt.Printf("temperature: %d C\n", st.Temperature)
	fmt.Printf("paper:       %v\n", st.Paper)
	fmt.Printf("error:       %#02x\n", st.ErrorCode)
	if err := st.Err(); err != nil {
		return err
	}
	return nil
}

func battery(args []string) error {
	fs := flag.NewFlagSet("battery", flag.ExitOnError)
	c := addCommon(fs)
	fs.Parse(args)
	p, err := c.open()
	if err != nil {
		return err
	}
	defer p.Close()
	level, err := p.Battery()
	if err != nil {
		return err
	}
	fmt.Printf("%d%%\n", level)
	return nil
}

func version(args []string) error {
	fs := flag.NewFlagSet("version", flag.ExitOnError)
	c := addCommon(fs)
	fs.Parse(args)
	p, err := c.open()
	if err != nil {
		return err
	}
	defer p.Close()
	v, err := p.Version()
	if err != nil {
		return err
	}
	fmt.Println(v)
	return nil
}

func text(args []string) error {
	fs := flag.NewFlagSet("text", flag.ExitOnError)
	c := addCommon(fs)
	paperName := fs.String("paper", "roll58", "paper preset")
	size := fs.Float64("size", 12, "font size in points")
	bold := fs.Bool("bold", false, "synthetic bold")
	align := fs.String("align", "left", "left, center or right")
	copies := fs.Int("copies", 1, "number of copies/labels")
	intensity := fs.Int("intensity", int(mxw01.DefaultIntensity), "print energy 0..192")
	feed := fs.Int("feed", mxw01.DefaultFeed, "dots after continuous printing; -1 = none")
	fs.Parse(args)

	if *intensity < 0 || *intensity > int(mxw01.MaxIntensity) {
		return fmt.Errorf("intensity must be 0..%d", mxw01.MaxIntensity)
	}
	paper, err := mxw01.PaperByName(*paperName)
	if err != nil {
		return err
	}
	body := strings.Join(fs.Args(), " ")
	if body == "" {
		return fmt.Errorf("text is empty")
	}
	opt := mxw01.TextOptions{SizePt: *size, Bold: *bold, Align: parseAlign(*align)}
	job := mxw01.DefaultJob(paper)
	job.Intensity = byte(*intensity)
	job.Feed = *feed

	p, err := c.open()
	if err != nil {
		return err
	}
	defer p.Close()
	if *copies > 1 {
		if !paper.IsLabel() {
			return fmt.Errorf("-copies > 1 requires label paper")
		}
		return p.PrintLabels(*copies, job, func(int) (*mxw01.Bitmap, error) {
			return mxw01.RenderText(body, opt, paper)
		})
	}
	return p.PrintText(body, opt, job)
}

func imageCmd(args []string) error {
	fs := flag.NewFlagSet("image", flag.ExitOnError)
	c := addCommon(fs)
	paperName := fs.String("paper", "roll58", "paper preset")
	ditherName := fs.String("dither", "floyd", "floyd, atkinson or none")
	threshold := fs.Int("threshold", 128, "1bpp threshold 1..255")
	rotate := fs.Int("rotate", 0, "clockwise rotation")
	fitName := fs.String("fit", "contain", "contain, cover, stretch or none")
	gray := fs.Bool("gray", false, "use 16-level 4bpp mode")
	invert := fs.Bool("invert", false, "invert luminance")
	copies := fs.Int("copies", 1, "number of copies/labels")
	intensity := fs.Int("intensity", int(mxw01.DefaultIntensity), "print energy 0..192")
	feed := fs.Int("feed", mxw01.DefaultFeed, "dots after continuous printing; -1 = none")
	fs.Parse(args)

	if fs.NArg() != 1 {
		return fmt.Errorf("usage: mxw01 image [flags] file.png")
	}
	if *intensity < 0 || *intensity > int(mxw01.MaxIntensity) {
		return fmt.Errorf("intensity must be 0..%d", mxw01.MaxIntensity)
	}
	if *threshold < 1 || *threshold > 255 {
		return fmt.Errorf("threshold must be 1..255")
	}
	paper, err := mxw01.PaperByName(*paperName)
	if err != nil {
		return err
	}
	opt, err := imageOptions(*ditherName, uint8(*threshold), *rotate, *fitName, *gray, *invert)
	if err != nil {
		return err
	}
	job := mxw01.DefaultJob(paper)
	job.Intensity = byte(*intensity)
	job.Feed = *feed
	path := fs.Arg(0)

	img, err := openImage(path)
	if err != nil {
		return err
	}
	p, err := c.open()
	if err != nil {
		return err
	}
	defer p.Close()
	if *copies > 1 {
		if !paper.IsLabel() {
			return fmt.Errorf("-copies > 1 requires label paper")
		}
		return p.PrintLabels(*copies, job, func(int) (*mxw01.Bitmap, error) {
			return mxw01.RenderImage(img, opt, paper)
		})
	}
	return p.PrintImage(img, opt, job)
}

func feed(args []string) error {
	fs := flag.NewFlagSet("feed", flag.ExitOnError)
	c := addCommon(fs)
	mm := fs.Float64("mm", 20, "millimetres of paper")
	fs.Parse(args)
	p, err := c.open()
	if err != nil {
		return err
	}
	defer p.Close()
	return p.Feed(*mm)
}

func keepalive(args []string) error {
	fs := flag.NewFlagSet("keepalive", flag.ExitOnError)
	c := addCommon(fs)
	interval := fs.Duration("interval", 5*time.Minute, "status interval")
	fs.Parse(args)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	p, err := c.open()
	if err != nil {
		return err
	}
	defer p.Close()
	fmt.Printf("keepalive every %s; Ctrl-C to stop\n", *interval)
	return p.KeepAlive(ctx, *interval)
}

func parseAlign(s string) mxw01.TextAlign {
	switch s {
	case "center":
		return mxw01.AlignCenter
	case "right":
		return mxw01.AlignRight
	default:
		return mxw01.AlignLeft
	}
}

func imageOptions(dither string, threshold uint8, rotate int, fit string, gray, invert bool) (mxw01.ImageOptions, error) {
	opt := mxw01.ImageOptions{
		Threshold: threshold,
		Rotate:    rotate,
		Gray:      gray,
		Invert:    invert,
	}
	switch dither {
	case "floyd", "floyd-steinberg", "":
		opt.Dither = mxw01.DitherFloydSteinberg
	case "atkinson":
		opt.Dither = mxw01.DitherAtkinson
	case "none":
		opt.Dither = mxw01.DitherNone
	default:
		return opt, fmt.Errorf("unknown dither %q", dither)
	}
	switch fit {
	case "contain", "":
		opt.Fit = mxw01.FitContain
	case "cover":
		opt.Fit = mxw01.FitCover
	case "stretch":
		opt.Fit = mxw01.FitStretch
	case "none", "exact":
		opt.Fit = mxw01.FitNone
	default:
		return opt, fmt.Errorf("unknown fit %q", fit)
	}
	return opt, nil
}

func openImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return mxw01.DecodeImage(f)
}
