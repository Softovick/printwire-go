// Package mxw01 is a driver for MXW01 / FunPrint BLE thermal printers.
//
// The printer is a 384-dot (48 mm printable width) thermal printer with a
// Bluetooth Low Energy GATT interface. It has no serial-port profile and no
// operating-system printer driver; this package talks to it directly.
package mxw01

import (
	"errors"
	"fmt"
)

const (
	// Width is the printable width in dots. The head is fixed at 384 dots.
	Width = 384
	// DotsPerMM is the head resolution: 8 dots/mm (203 dpi).
	DotsPerMM = 8
	// DefaultIntensity is the default print-head energy.
	DefaultIntensity byte = 0x5D
	// MaxIntensity is the highest safe energy. Higher values shorten head life.
	MaxIntensity byte = 0xC0
	// DefaultFeed is the paper advanced after a continuous-roll job.
	DefaultFeed = 80
	// DefaultMaxTemperature is the head temperature above which printing stops.
	DefaultMaxTemperature = 45
)

var (
	ErrNoPaper      = errors.New("mxw01: no paper")
	ErrOverheated   = errors.New("mxw01: print head overheated")
	ErrLowBattery   = errors.New("mxw01: low battery")
	ErrTimeout      = errors.New("mxw01: timeout")
	ErrChecksum     = errors.New("mxw01: print checksum mismatch")
	ErrNotConnected = errors.New("mxw01: not connected")
	ErrTooHot       = errors.New("mxw01: print head too hot")
	ErrTooTall      = errors.New("mxw01: content does not fit on the label")
	ErrUnsupported  = errors.New("mxw01: unsupported value")
	ErrPrinter      = errors.New("mxw01: printer error")
)

// ProtocolError reports a command that the printer refused.
type ProtocolError struct {
	Command byte
	Payload []byte
}

func (e *ProtocolError) Error() string {
	return fmt.Sprintf("mxw01: command %#02x refused: % x", e.Command, e.Payload)
}
