package entity

import "encoding/json"

// partyShapeAsset names the file ParsePartyShape reads.
const partyShapeAsset string = "party_shapes.json"

// PartyPanel is where the party list's panel border lies round its column
// of bars, in design pixels.
type PartyPanel struct {
	// Top is the panel's inner top line, from the first bar's top row
	// (negative: above it); Bottom the inner bottom line, from the last
	// bar's top row; Right the inner right line, from the bars' left
	// column.
	Top    float64
	Bottom float64
	Right  float64
	// FromLeftMin and FromLeftMax bound how far right of the panel's left
	// line the bar column lies; Bullet is where a row's bullet starts.
	FromLeftMin float64
	FromLeftMax float64
	Bullet      float64
}

// PartyShape is the HP-bar frame of one member of the game's party list as
// the game draws it on its 1024 x 768 design area: an opaque black frame
// one pixel thick, a white rim one pixel inside it, and a fill that changes
// with HP and is never used (assets/party_shapes.json). The party reader
// draws it at the window's scale and compares it with the picture; it reads
// nothing else of the list, and never a name.
type PartyShape struct {
	// Name is the shape's name, as the asset gives it.
	Name string
	// Width and Height are the bar's size in design pixels.
	Width  int
	Height int
	// Dark and Light are Height rows of Width values, row by row: 1 where
	// the frame is (black) and where the rim is (white); 0 elsewhere, which
	// says nothing (the fill, the corners).
	Dark  []uint8
	Light []uint8
	// Pitch is how many design pixels one row's bar is below the last.
	Pitch float64
	Panel PartyPanel
}

// partyShapeFile mirrors the JSON of assets/party_shapes.json.
type partyShapeFile struct {
	Name  string   `json:"name"`
	Bar   []int    `json:"bar"`
	Frame []string `json:"frame"`
	Pitch float64  `json:"pitch"`
	Panel struct {
		Top         *float64 `json:"top"`
		Bottom      *float64 `json:"bottom"`
		Right       *float64 `json:"right"`
		FromLeftMin float64  `json:"from_left_min"`
		FromLeftMax float64  `json:"from_left_max"`
		Bullet      float64  `json:"bullet"`
	} `json:"panel"`
}

// ParsePartyShape reads the bytes of assets/party_shapes.json. It returns
// *ErrBadAsset when the file does not parse, the frame is not the bar's
// size or holds anything but '#', 'o' and '.', the row pitch is not
// positive, or the panel's border is missing: the reader indexes the frame
// without checking again.
func ParsePartyShape(data []byte) (*PartyShape, error) {
	var file partyShapeFile

	if err := json.Unmarshal(data, &file); err != nil {
		return nil, &ErrBadAsset{Asset: partyShapeAsset, Reason: "not valid JSON", Err: err}
	}

	if len(file.Bar) != 2 || file.Bar[0] <= 2 || file.Bar[1] <= 2 {
		return nil, &ErrBadAsset{Asset: partyShapeAsset, Reason: "the bar's size must be two numbers above 2"}
	}

	w, h := file.Bar[0], file.Bar[1]

	if len(file.Frame) != h {
		return nil, &ErrBadAsset{Asset: partyShapeAsset, Reason: "the frame is not bar-sized"}
	}

	if file.Pitch <= 0 {
		return nil, &ErrBadAsset{Asset: partyShapeAsset, Reason: "the row pitch must be above 0"}
	}

	if file.Panel.Top == nil || file.Panel.Bottom == nil || file.Panel.Right == nil {
		return nil, &ErrBadAsset{Asset: partyShapeAsset, Reason: "the panel needs its top, bottom and right lines"}
	}

	shape := &PartyShape{
		Name:   file.Name,
		Width:  w,
		Height: h,
		Dark:   make([]uint8, w*h),
		Light:  make([]uint8, w*h),
		Pitch:  file.Pitch,
		Panel: PartyPanel{
			Top:         *file.Panel.Top,
			Bottom:      *file.Panel.Bottom,
			Right:       *file.Panel.Right,
			FromLeftMin: file.Panel.FromLeftMin,
			FromLeftMax: file.Panel.FromLeftMax,
			Bullet:      file.Panel.Bullet,
		},
	}

	for y := range file.Frame {
		row := file.Frame[y]
		if len(row) != w {
			return nil, &ErrBadAsset{Asset: partyShapeAsset, Reason: "the frame is not bar-sized"}
		}

		for x := range len(row) {
			switch row[x] {
			case '#':
				shape.Dark[y*w+x] = 1
			case 'o':
				shape.Light[y*w+x] = 1
			case '.':
			default:
				return nil, &ErrBadAsset{Asset: partyShapeAsset, Reason: "the frame holds something other than #, o and ."}
			}
		}
	}

	return shape, nil
}
