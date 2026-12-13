package entity

import (
	"bytes"
	"image"
	"image/png"
)

// filterBarAsset is the file ParseFilterBar reads, for its errors.
const filterBarAsset string = "filter_bar.bar.png"

// The size the status bar picture must have: the probed part of the design
// area at 1x.
const (
	FilterBarWidth  int = 820
	FilterBarHeight int = 46
)

// FilterBar is the game's status bar as it is drawn at 1x (the HP, MP and
// EXP gauges and the buttons, design area x 80 to 900, y 722 to 768), in
// grey. Its art is the same for every player, so a look at the same part of
// the game window tells whether it really is the bar, and from how much of
// it is white whether "Default Ratio (Filter Applied)" is on.
//
// It is the array "bar" of assets/filter_bar.npz.
type FilterBar struct {
	// Pix holds FilterBarHeight rows of FilterBarWidth grey levels.
	Pix []uint8
}

// ParseFilterBar reads the bytes of assets/filter_bar.bar.png. It returns
// *ErrBadAsset when the file is not a PNG, is not grey, or does not have
// the bar's size.
func ParseFilterBar(data []byte) (*FilterBar, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, &ErrBadAsset{Asset: filterBarAsset, Reason: "not a PNG picture", Err: err}
	}

	grey, ok := img.(*image.Gray)
	if !ok {
		return nil, &ErrBadAsset{Asset: filterBarAsset, Reason: "must be an 8-bit grey picture"}
	}

	bounds := grey.Bounds()
	if bounds.Dx() != FilterBarWidth || bounds.Dy() != FilterBarHeight {
		return nil, &ErrBadAsset{Asset: filterBarAsset, Reason: "must be 820 x 46 pixels"}
	}

	bar := &FilterBar{Pix: make([]uint8, 0, FilterBarWidth*FilterBarHeight)}

	for y := range FilterBarHeight {
		from := (y)*grey.Stride + 0
		bar.Pix = append(bar.Pix, grey.Pix[from:from+FilterBarWidth]...)
	}

	return bar, nil
}
