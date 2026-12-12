package mxw01

import "fmt"

// State is the printer's operating state.
type State byte

const (
	StateIdle     State = 0
	StatePrinting State = 1
	StateFeeding  State = 2
	StateEjecting State = 3
)

func (s State) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StatePrinting:
		return "printing"
	case StateFeeding:
		return "feeding"
	case StateEjecting:
		return "ejecting"
	default:
		return fmt.Sprintf("unknown(%d)", byte(s))
	}
}

// Status is the printer state reported by command A1.
type Status struct {
	State       State
	Supply      int  // supply reading, 0..100 at rest; sags under load
	Temperature int  // head temperature, Celsius
	ErrorCode   byte // 0 = ok
	Paper       bool // false when the roll is empty
	Raw         []byte
}

// Err returns the first error indicated by the status, or nil.
// Paper is checked before the error flag: an empty roll can leave the flag at
// zero, and the printer still accepts and acknowledges the whole image buffer.
func (s Status) Err() error {
	if !s.Paper {
		return ErrNoPaper
	}
	switch s.ErrorCode {
	case 0:
		return nil
	case 0x01, 0x09:
		return ErrNoPaper
	case 0x04:
		return ErrOverheated
	case 0x08:
		return ErrLowBattery
	default:
		return fmt.Errorf("%w: status code 0x%02x", ErrPrinter, s.ErrorCode)
	}
}

func parseStatus(payload []byte) (Status, error) {
	if len(payload) < 9 {
		return Status{}, fmt.Errorf("mxw01: short status payload (%d bytes)", len(payload))
	}
	return Status{
		State:       State(payload[0]),
		Supply:      int(payload[3]),
		Temperature: int(payload[4]),
		ErrorCode:   payload[6],
		Paper:       len(payload) < 10 || payload[9] == 0,
		Raw:         append([]byte(nil), payload...),
	}, nil
}
