# Printing guide

**English** · [Русский](ru/printing.md)

## Text

```go
bm, err := mxw01.RenderText("Привет, MXW01!\nHello", mxw01.TextOptions{
    SizePt: 12,
    Align:  mxw01.AlignCenter,
}, mxw01.Roll58)
```

Options:

- `SizePt` — points at 203 dpi; zero selects 12.
- `Bold` — synthetic bold, does not require another font.
- `Align` — `AlignLeft`, `AlignCenter`, `AlignRight`.
- `LineSpacing` — multiplier, zero selects 1.2.
- `Margin` — dots, zero selects 8.
- `Threshold` — antialiasing cutoff, zero selects 128.

The embedded Go font covers Latin, Greek and Cyrillic. Text is wrapped at word
boundaries; overlong words are split by rune. Explicit `\n` starts a new line.

For a label, the resulting bitmap is exactly one label tall and the text block
is centered vertically. For continuous paper, the bitmap contains margins;
`PrintText` appends the configured feed.

## Images

```go
opt := mxw01.ImageOptions{
    Dither:    mxw01.DitherFloydSteinberg,
    Fit:       mxw01.FitContain,
    Rotate:    0,
    Threshold: 128,
}
err := p.PrintImageFile("photo.png", opt, mxw01.DefaultJob(mxw01.Roll58))
```

- Input: PNG, JPEG or GIF.
- `Dither`: `DitherFloydSteinberg` (default), `DitherAtkinson`, `DitherNone`.
- `Fit`: `FitContain` (default), `FitCover`, `FitStretch`.
- `Rotate`: clockwise `0`, `90`, `180`, `270`.
- `Invert`: swap black and white.
- `Gray`: use the printer's 4bpp 16-level mode instead of 1bpp dithering.
- `Margin`: dots inside the printable area.

For logos and QR codes use `DitherNone` with a fixed threshold; for photos use
Floyd–Steinberg or the native gray mode. `FitCover` crops the center; `contain`
keeps the whole image; `stretch` does not preserve aspect ratio.

### Pre-rendered labels and QR codes

If the image is already the final label bitmap, use `FitNone`:

```go
err := p.PrintImageFile("label.png", mxw01.ImageOptions{
    Fit:       mxw01.FitNone,
    Dither:    mxw01.DitherNone,
    Threshold: 128,
}, mxw01.DefaultJob(mxw01.Label50x30))
```

CLI:

```powershell
printwire image -paper label50x30 -fit none -dither none label.png
printwire image -paper label50x30 -fit none -dither none -copies 3 label.png
```

`FitNone` does no resampling and adds no margins. The image must be at most
384 dots wide and, for a label, at most one label tall. Narrower images are
centered; shorter label images are centered vertically. The label gap is added
by `PrintLabel`/`PrintImage`, so do not include it in the source image.

### Exact canvas sizes

At 8 dots/mm, the canvas for a pre-rendered image is:

| Paper | Canvas, px | Notes |
|---|---:|---|
| `Label50x30` | 384 × 240 | 48 mm printable × 30 mm; do not add the 2 mm gap |
| `Label40x30` | 320 × 240 | 40 mm × 30 mm |
| `Label30x20` | 240 × 160 | 30 mm × 20 mm |
| `Roll58` / `Roll50` | ≤384 × any | height is free; `Job.Feed` adds paper after the image |
| `Roll40` | ≤320 × any | narrower head area, centered |
| `Roll30` | ≤240 × any | narrower head area, centered |

`Label50x30` is a 50 mm-wide label, but the head prints 384 dots = 48 mm;
the remaining width is outside the head. Compose the image at 384 × 240, not
400 × 240. An image wider than the printable width is an error in exact mode,
not an implicit crop.

Generate QR codes at their final pixel size with quiet zones and pure
black/white pixels. Any resampling ruins module widths; do not use `contain`
or `stretch` for QR.

## Paper presets

| Preset | Media | Printable width | Label height | Gap | Exact canvas |
|---|---|---:|---:|---:|---|
| `Roll58` | 58 mm roll | 384 | — | — | ≤384 × any |
| `Roll50` | 50 mm roll | 384 | — | — | ≤384 × any |
| `Roll40` | 40 mm roll | 320 | — | — | ≤320 × any |
| `Roll30` | 30 mm roll | 240 | — | — | ≤240 × any |
| `Label50x30` | 50×30 mm | 384 | 240 | 16 | 384 × 240 |
| `Label40x30` | 40×30 mm | 320 | 240 | 16 | 320 × 240 |
| `Label30x20` | 30×20 mm | 240 | 160 | 16 | 240 × 160 |

The head is fixed at 384 dots. Narrower media are centered with white margins;
do not scale the whole page to 384 dots.

Custom media:

```go
paper := mxw01.Paper{
    Name:           "label60x40",
    WidthMM:        60,
    PrintableWidth: 384,
    LabelHeight:    320, // 40 mm × 8 dots/mm
    Gap:            16,  // 2 mm
}
```

`Paper.Printable()` clamps to the 384-dot head.

## Labels

```go
paper := mxw01.Label50x30
err := p.PrintLabels(3, mxw01.DefaultJob(paper), func(i int) (*mxw01.Bitmap, error) {
    return mxw01.RenderText(fmt.Sprintf("Label %d", i+1),
        mxw01.TextOptions{SizePt: 12, Align: mxw01.AlignCenter}, paper)
})
```

There is **no gap sensor**. Align the first label under the head before
printing; the driver emits `LabelHeight + Gap` rows per label. The gap is
appended after every label, including the last, so the next label starts at the
head.

`PrintLabel` handles one label; `PrintLabels` renders and prints a batch.
`PrintBitmap` with label paper routes to the same path.

## Job settings

```go
job := mxw01.DefaultJob(mxw01.Roll58)
job.Intensity = 0x5D
job.Feed = 80
job.Pacing = 12 * time.Millisecond
job.MaxTemperature = 45
```

- `Feed`: extra dots after continuous printing; `0` selects 80, negative
  disables it. Ignored for labels.
- `Pacing`: per-row delay; zero selects 12 ms (1bpp) or 15 ms (4bpp).
- `MaxTemperature`: refuse to start above this head temperature.

`Feed(mm)` prints blank rows to advance paper by an exact number of
millimetres.

## Failure behavior

- No paper, error flag, or hot head: refused before any raster is sent.
- Transfer write failure: retried, then cancelled; no false success.
- `AA` checksum mismatch: `ErrChecksum`; the paper may contain a truncated or
  corrupted job.
- `AD` without `AA`: timeout; the printer may still be printing. Do not
  immediately resend.
