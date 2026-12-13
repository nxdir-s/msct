package kit

import "image/color"

// Theme is the overlay's colours.
type Theme struct {
	// Ink is the window's background, Surface a card on it and Raised a
	// control on a card. Line is a hairline between them.
	Ink     color.NRGBA
	Surface color.NRGBA
	Raised  color.NRGBA
	Line    color.NRGBA

	// Text is the main text colour, Soft a quieter one (an icon on a
	// small button, a row of the map log), Dim a caption's and Faint a
	// note's. Ghost is a number that is not there yet.
	Text  color.NRGBA
	Soft  color.NRGBA
	Dim   color.NRGBA
	Faint color.NRGBA
	Ghost color.NRGBA

	// Accent is the gold of the main number and the primary button, and
	// OnAccent the text on it. Eta is the quieter gold of the time to
	// level.
	Accent   color.NRGBA
	OnAccent color.NRGBA
	Eta      color.NRGBA

	Good color.NRGBA
	Down color.NRGBA
	Warn color.NRGBA
	Bad  color.NRGBA

	// Track and Fill are a progress bar's two parts.
	Track color.NRGBA
	Fill  color.NRGBA

	// Waiting and Ready are the status dot's colours for those states;
	// the others use Good, Warn and Bad.
	Waiting color.NRGBA
	Ready   color.NRGBA

	// BoxExp and BoxPct outline the digits on a capture and BoxMesos the
	// mesos box on its own picture (green), and Select is
	// the rectangle being dragged.
	BoxExp   color.NRGBA
	BoxPct   color.NRGBA
	BoxMesos color.NRGBA
	Select   color.NRGBA
}

// rgb is an opaque colour from 0xRRGGBB.
func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

// DefaultTheme is the overlay's dark theme.
func DefaultTheme() Theme {
	return Theme{
		Ink:      rgb(0x0b0c10),
		Surface:  rgb(0x171a21),
		Raised:   rgb(0x232732),
		Line:     rgb(0x242833),
		Text:     rgb(0xf1efe9),
		Soft:     rgb(0xd8d6d0),
		Dim:      rgb(0x9ba1ad),
		Faint:    rgb(0x6c7280),
		Ghost:    rgb(0x4a505d),
		Accent:   rgb(0xffcc33),
		OnAccent: rgb(0x1a1405),
		Eta:      rgb(0xe9c15a),
		Good:     rgb(0x5fe39a),
		Down:     rgb(0xff8a7a),
		Warn:     rgb(0xffb27a),
		Bad:      rgb(0xff7a5c),
		Track:    rgb(0x222733),
		Fill:     rgb(0xffc64a),
		Waiting:  rgb(0x6c7280),
		Ready:    rgb(0xffcf4a),
		BoxExp:   rgb(0xffcc33),
		BoxPct:   rgb(0x33ccff),
		BoxMesos: rgb(0x66dd66),
		Select:   rgb(0xffcc00),
	}
}

// Alpha is c with its opacity multiplied by a (0 to 1).
func Alpha(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(float64(c.A)*min(1, max(0, a)) + 0.5)

	return c
}
