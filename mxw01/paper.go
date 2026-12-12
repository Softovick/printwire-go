package mxw01

import "fmt"

// Paper describes a physical medium. PrintableWidth is the number of head dots
// that land on media; the rest of the 384-dot row stays white.
type Paper struct {
	Name           string
	WidthMM        float64
	PrintableWidth int
	LabelHeight    int // 0 for continuous roll
	Gap            int // white rows between labels
}

// Printable returns the usable width in dots.
func (p Paper) Printable() int {
	if p.PrintableWidth <= 0 {
		return min(Width, int(p.WidthMM*DotsPerMM))
	}
	return min(Width, p.PrintableWidth)
}

// IsLabel reports whether the paper is die-cut labels.
func (p Paper) IsLabel() bool { return p.LabelHeight > 0 }

// Paper presets. The head prints 48 mm; wider rolls simply leave the outer
// margins unprinted.
var (
	Roll58 = Paper{Name: "roll58", WidthMM: 58, PrintableWidth: Width}
	Roll50 = Paper{Name: "roll50", WidthMM: 50, PrintableWidth: Width}
	Roll40 = Paper{Name: "roll40", WidthMM: 40, PrintableWidth: 320}
	Roll30 = Paper{Name: "roll30", WidthMM: 30, PrintableWidth: 240}

	Label50x30 = Paper{Name: "label50x30", WidthMM: 50, PrintableWidth: Width, LabelHeight: 240, Gap: 16}
	Label40x30 = Paper{Name: "label40x30", WidthMM: 40, PrintableWidth: 320, LabelHeight: 240, Gap: 16}
	Label30x20 = Paper{Name: "label30x20", WidthMM: 30, PrintableWidth: 240, LabelHeight: 160, Gap: 16}
)

// PaperByName returns a preset by name.
func PaperByName(name string) (Paper, error) {
	switch name {
	case "roll58", "roll-58", "58":
		return Roll58, nil
	case "roll50", "roll-50", "50":
		return Roll50, nil
	case "roll40", "roll-40", "40":
		return Roll40, nil
	case "roll30", "roll-30", "30":
		return Roll30, nil
	case "label50x30", "50x30":
		return Label50x30, nil
	case "label40x30", "40x30":
		return Label40x30, nil
	case "label30x20", "30x20":
		return Label30x20, nil
	default:
		return Paper{}, fmt.Errorf("mxw01: unknown paper %q", name)
	}
}
