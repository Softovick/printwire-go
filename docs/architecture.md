# Architecture

**English** · [Русский](ru/architecture.md)

`printwire-go` is a printer-driver toolkit. The first driver is `mxw01`; the
module and CLI names are deliberately independent of the printer model and the
transport.

## Layers

| Layer | Packages | Responsibility |
|---|---|---|
| CLI | `cmd/printwire` | subcommands, flags, human-readable output |
| Driver | `mxw01` | discovery, BLE connection, commands, status, print jobs |
| Raster | `mxw01` (`Bitmap`, `Paper`, `RenderText`, `RenderImage`) | media layout, text, image scaling, dithering, 1bpp/4bpp packing |
| Transport | `mxw01` via `tinygo.org/x/bluetooth` | BLE GATT scan/connect/read/write/notify |

The driver package currently owns its transport because BLE is the only
transport that exists. When a second transport or printer family is added, do
not force it through the MXW01 package.

## Repository layout

```text
mxw01/          MXW01 / FunPrint driver and shared raster types
cmd/printwire/  CLI
examples/       minimal text and label programs
docs/           architecture, protocol and printing guide
```

Future drivers should be sibling packages, for example:

```text
mxw01/          MXW01 over BLE
escpos/         ESC/POS over COM or USB
labelife/       another label-printer family
transport/      optional shared COM/USB/BLE helpers
```

## Print pipeline

```text
text/image
   ↓ RenderText / RenderImage
Bitmap (384 dots wide, 1bpp or 4bpp)
   ↓ PrintBitmap / PrintText / PrintImage
status check → intensity → A9 request → AE03 raster → AD flush → AA checksum
   ↓
paper
```

`Bitmap` is always a full 384-dot row; narrower media are represented by white
margins. Rows are packed differently for each mode:

- 1bpp: 48 bytes/row, bit 0 is the leftmost pixel, set bit is ink.
- 4bpp: 192 bytes/row, two pixels per byte, left pixel in the high nibble,
  `0` white and `15` black.

## Adding a printer family

1. Create a package, for example `foo/`.
2. Implement discovery/connection, status, and a `PrintBitmap` equivalent.
3. Reuse `Bitmap` and `Paper` only if the new head is also 384 dots wide.
   A different width needs a new raster type; do not bend `Paper` and silently
   crop.
4. Keep the model-specific wire protocol inside the new package. Shared code
   should contain layout and image processing, not printer quirks.
5. Add an example and tests that do not need hardware. Hardware tests stay
   opt-in.

There is no common `Driver` interface yet. Adding one before the second driver
would guess at the wrong shape; introduce it when the second implementation
shows which methods are genuinely shared.

## Adding a COM/USB transport

A serial or USB transport does not need BLE scanning or notifications. Keep the
transport in its own package and let the printer driver consume an `io.ReadWriter`
or a small command/response interface. The MXW01 driver's notification
dispatcher is BLE-specific and should not be copied into a serial driver.

## Concurrency

`Printer` is **not safe for concurrent print jobs**. Status reads and prints
share one connection and one command/notification stream; run one job at a
time. `KeepAlive` can run in a goroutine, but do not print while it is issuing
status requests on the same connection.

The notification callback runs on the platform BLE thread. It only copies the
frame and sends it to an internal channel; matching and timeouts happen in the
caller's goroutine.

## Errors

- `ErrNoPaper`, `ErrOverheated`, `ErrLowBattery`: printer state.
- `ErrTooHot`: driver refused to start because of head temperature.
- `ErrChecksum`: the printer acknowledged the job but reported a different
  raster CRC.
- `ErrTimeout`: no matching notification.
- `ProtocolError`: the printer refused a command; the payload is included.

Paper is checked before the error flag. An empty roll can leave the error flag
at zero while the printer still accepts and acknowledges the whole image.
