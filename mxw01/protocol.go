package mxw01

import (
	"encoding/binary"
)

// GATT service and characteristic UUIDs. The printer advertises AF30 but
// exposes AE30; both are accepted when discovering services.
const (
	ServiceUUID    = "0000ae30-0000-1000-8000-00805f9b34fb"
	ServiceUUIDAlt = "0000af30-0000-1000-8000-00805f9b34fb"
	ControlUUID    = "0000ae01-0000-1000-8000-00805f9b34fb"
	NotifyUUID     = "0000ae02-0000-1000-8000-00805f9b34fb"
	DataUUID       = "0000ae03-0000-1000-8000-00805f9b34fb"
)

// Command IDs.
const (
	CmdStatus    byte = 0xA1
	CmdIntensity byte = 0xA2
	CmdFeed      byte = 0xA3
	CmdPrint     byte = 0xA9
	CmdComplete  byte = 0xAA
	CmdBattery   byte = 0xAB
	CmdCancel    byte = 0xAC
	CmdFlush     byte = 0xAD
	CmdPrintType byte = 0xB0
	CmdVersion   byte = 0xB1
	CmdLearn     byte = 0xB2
)

// Print modes.
const (
	Mode1bpp      byte = 0x00 // 1 bit/pixel, normal mode used for continuous paper
	Mode1bppEject byte = 0x01 // 1 bit/pixel, longer paper tail on firmware 1.9.3.1.2
	Mode4bpp      byte = 0x02 // 4 bits/pixel, 16 gray levels
	ModeLabelGap  byte = 0x03 // 1 bit/pixel, die-cut label with gap positioning
)

// Notification is a frame sent by the printer on the notify characteristic.
type Notification struct {
	Command byte
	Payload []byte
}

// Frame builds a command frame with the usual 0xFF tail:
// 22 21 | cmd | 00 | len_le | payload | crc8 | ff.
func Frame(command byte, payload []byte) []byte {
	return FrameTail(command, payload, 0xFF)
}

// FrameTail builds a frame with an explicit tail byte. Print commands and
// label calibration use 0x00 instead of 0xFF.
func FrameTail(command byte, payload []byte, tail byte) []byte {
	out := make([]byte, 8+len(payload))
	out[0], out[1] = 0x22, 0x21
	out[2], out[3] = command, 0x00
	binary.LittleEndian.PutUint16(out[4:], uint16(len(payload)))
	copy(out[6:], payload)
	out[len(out)-2] = CRC8(payload)
	out[len(out)-1] = tail
	return out
}

// ParseNotification parses a notification frame. The real frame is a 6-byte
// header, the payload and a single 0x00 tail byte; it has no CRC.
func ParseNotification(data []byte) (Notification, bool) {
	if len(data) < 7 || data[0] != 0x22 || data[1] != 0x21 {
		return Notification{}, false
	}
	n := int(binary.LittleEndian.Uint16(data[4:]))
	if len(data) < 6+n {
		return Notification{}, false
	}
	return Notification{
		Command: data[2],
		Payload: append([]byte(nil), data[6:6+n]...),
	}, true
}

// CRC8 is the polynomial-0x07 CRC used by command frames and by the image
// checksum echoed in the print-complete notification.
func CRC8(data []byte) byte {
	var c byte
	for _, b := range data {
		c = crc8Update(c, b)
	}
	return c
}

func crc8Update(c, b byte) byte {
	c ^= b
	for i := 0; i < 8; i++ {
		if c&0x80 != 0 {
			c = c<<1 ^ 0x07
		} else {
			c <<= 1
		}
	}
	return c
}
