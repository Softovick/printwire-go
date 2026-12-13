# printwire-go

**English** · [Русский](README.ru.md)

Go toolkit for printer drivers. The first driver is for **MXW01 / FunPrint** mini Bluetooth thermal printers (also sold
as C9, X1, X2, C17 and other V5X-family rebrands).

That printer has **no serial port and no OS driver**: it exposes a BLE GATT
service. The `mxw01` package talks to it directly and provides autodiscovery, status,
battery, firmware version, reliable checksum-verified printing, UTF-8 text,
images with dithering, 16-level grayscale and label layouts.

[![Go Reference](https://pkg.go.dev/badge/github.com/softovick/printwire-go/mxw01.svg)](https://pkg.go.dev/github.com/softovick/printwire-go/mxw01)
[![CI](https://github.com/softovick/printwire-go/actions/workflows/ci.yml/badge.svg)](https://github.com/softovick/printwire-go/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

## Hardware

<p align="center">
  <img src="assets/mxw01-en.svg" alt="Stylized MXW01 BLE thermal printer" width="640">
</p>

The tested unit is an **MXW01 / FunPrint** BLE thermal printer. These are
unbranded rebrands, so there is no single manufacturer page. The unit used for
testing was bought from [this Ozon listing](https://www.ozon.ru/product/mini-printer-5086709327-termotransfernyy-monohromnyy-5538669832/)
(Russian marketplace). The illustration is generic, not a vendor photo.

## Documentation

- [Architecture and adding drivers/transports](docs/architecture.md)
- [MXW01 wire protocol](docs/protocol-mxw01.md)
- [Printing guide: text, images, paper, labels](docs/printing.md)
- API reference: <https://pkg.go.dev/github.com/softovick/printwire-go/mxw01>

## Repository layout

```text
mxw01/          first driver: MXW01 / FunPrint over BLE
cmd/printwire/  CLI
examples/       text and label examples
```

Future printer models and COM/USB transports are added as sibling packages;
the module and CLI names do not change.

## Features

- Autodiscovery by name, MAC address, advertised `AF30` service or known
  MXW01-family names.
- Status: state, supply, head temperature, error code, paper presence.
- Battery percentage (`AB`, separate from the sagging status supply value).
- Firmware version and printer type.
- Print intensity (capped at `0xC0`), cancel, feed, keepalive.
- Print completion is verified against the CRC-8 that the printer echoes in
  the `AA` notification; truncated transfers are reported instead of silently
  accepted.
- UTF-8 text with an embedded Go font (Latin, Greek, Cyrillic), wrapping,
  alignment, synthetic bold and label-aware vertical centering.
- PNG, JPEG and GIF images, fit/crop/stretch, rotation, inversion, threshold,
  Floyd–Steinberg or Atkinson dithering, optional 4bpp 16-level grayscale.
- Continuous-roll and die-cut label presets, including narrower 40/30 mm
  media.
- Windows, Linux and macOS via [`tinygo.org/x/bluetooth`](https://github.com/tinygo-org/bluetooth).

Tested on an MXW01 with firmware `1.9.3.1.2`.

## Install

```bash
go get github.com/softovick/printwire-go/mxw01@latest
```

Requires Go 1.25+.

## Quick start

```go
package main

import (
    "fmt"
    "log"
    "time"

    "github.com/softovick/printwire-go/mxw01"
)

func main() {
    p, err := mxw01.Open("", 20*time.Second) // first MXW01 found
    if err != nil {
        log.Fatal(err)
    }
    defer p.Close()

    st, err := p.Status()
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("%s, %d C, paper=%v\n", st.State, st.Temperature, st.Paper)
    if err := st.Err(); err != nil {
        log.Fatal(err)
    }

    job := mxw01.DefaultJob(mxw01.Roll58)
    err = p.PrintText("Hello from Go!\nПривет, MXW01!",
        mxw01.TextOptions{SizePt: 14, Align: mxw01.AlignCenter}, job)
    if err != nil {
        log.Fatal(err)
    }
}
```

### Images

```go
opt := mxw01.ImageOptions{
    Dither: mxw01.DitherFloydSteinberg,
    Fit:    mxw01.FitContain,
    Rotate: 0,
}
err := p.PrintImageFile("photo.png", opt, mxw01.DefaultJob(mxw01.Roll58))
```

Use `ImageOptions{Gray: true}` for the printer's native 16-level 4bpp mode.
`DitherNone` with `Threshold` is better for logos and QR codes.

### Labels

```go
paper := mxw01.Label50x30
job := mxw01.DefaultJob(paper)
if err := p.Calibrate(); err != nil { // once per gap-label roll
    return err
}
err := p.PrintLabels(3, job, func(i int) (*mxw01.Bitmap, error) {
    return mxw01.RenderText(fmt.Sprintf("Label %d", i+1),
        mxw01.TextOptions{SizePt: 12, Align: mxw01.AlignCenter}, paper)
})
```

Gap labels use the printer's sensor. Run `Calibrate` once per roll: it sends
`B2` to learn the label pitch and `A3` to position to the first gap. Printing
then uses mode `0x03`; the printer stops at each gap. For a single label use
`PrintLabel`.

## CLI

```bash
go install github.com/softovick/printwire-go/cmd/printwire@latest

printwire scan
printwire status
printwire battery
printwire version
printwire calibrate
printwire text -paper label50x30 -size 12 -align center "Привет!"
printwire image -paper roll58 -dither floyd photo.png
printwire image -gray -fit cover poster.jpg
printwire feed -mm 20
printwire keepalive -interval 5m
```

Common flags: `-addr` (name or MAC) and `-timeout` (scan timeout).
Run `printwire help` for the full list.

## Paper presets

| Preset | Media | Printable width | Label height | Gap |
|---|---|---:|---:|---:|
| `Roll58` | 58 mm continuous | 384 dots (48 mm) | — | — |
| `Roll50` | 50 mm continuous | 384 dots (48 mm) | — | — |
| `Roll40` | 40 mm continuous | 320 dots | — | — |
| `Roll30` | 30 mm continuous | 240 dots | — | — |
| `Label50x30` | 50 × 30 mm labels | 384 dots | 240 | 16 |
| `Label40x30` | 40 × 30 mm labels | 320 dots | 240 | 16 |
| `Label30x20` | 30 × 20 mm labels | 240 dots | 160 | 16 |

The head is fixed at 384 dots (8 dots/mm, 203 dpi). Narrower media are rendered
centered with white margins. Custom media can be described with `Paper`.

## Protocol

| Item | Value |
|---|---|
| Advertised service | `AF30` |
| GATT service | `AE30` |
| Control | `AE01`, write without response |
| Notifications | `AE02`, notify |
| Image data | `AE03`, write without response |
| Frame | `22 21 cmd 00 len_le payload crc8 tail` (`ff` control, `00` print) |
| CRC | poly `0x07`, init `0`, no reflection |
| Raster | 1bpp 48 bytes/row, LSB first; 4bpp 192 bytes/row, high nibble first |
| Resolution | 8 dots/mm |

Printing sequence: `A9` request (lines, `0x30`, mode) → raster on
`AE03` → `AD` flush → `AA` completion. Mode `0x00` is the normal 1bpp mode
(used here); `0x01` leaves a longer paper tail on firmware `1.9.3.1.2`; `0x02`
is 4bpp grayscale; `0x03` is gap-label mode. Print commands use tail `00`. The
`AA` payload is
`00 <crc8(raster)> <crc8(raster)>`; the driver compares it to what it sent.

The status frame is indexed on the frame, not the payload: state `[6]`, supply
`[9]`, temperature `[10]`, error flag `[12]`, paper `[15]` (payload indices
`0,3,4,6,9`). An empty roll can leave the error flag at zero while the printer
accepts and acknowledges the whole image, so paper is checked first.

## Hardware notes

- Close **FunPrint** on the phone first; the printer accepts one connection and
  is invisible while the phone is connected.
- Do not pair or add it as a Windows printer. There is no COM port; connect
  through BLE as this package does.
- The printer sleeps after about ten minutes **without a connection**. Scanning
  does not wake it; only the button does. `KeepAlive` resets the timer.
- The status supply value is not a charge percentage; it sags under load. Use
  `Battery()` for `AB`.
- Intensity above `0xC0` is refused to protect the head. The driver also stops
  at 45 °C.
- Feeding is implemented as blank raster rows (8 dots/mm), which is exact and
  avoids the printer's coarse `A3` feed unit.

## Development

```bash
gofmt -l .
go vet ./...
go test ./...
```

Unit tests cover framing, CRC, status parsing, bitmap packing, UTF-8/Cyrillic
text layout, dithering, 4bpp packing and paper presets. Hardware integration
tests are intentionally not part of CI because they consume paper.

## License

MIT. The embedded Go font is distributed under its own BSD-style license; see
the `golang.org/x/image/font/gofont` package and
<https://blog.golang.org/go-fonts>.
