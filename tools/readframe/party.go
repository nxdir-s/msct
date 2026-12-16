package main

import (
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/tools/internal/frames"
)

// partyOut is what the party reader makes of the picture: the party size
// (1 alone), or why there is none. It counts HP bars; it never reads a
// name, and the output has none.
type partyOut struct {
	Count  *int    `json:"count"`
	Status string  `json:"status"`
	Scale  float64 `json:"scale,omitempty"`
	Box    rectOut `json:"box"`
	// Fallback is true when the count is the colour count's: the shape
	// reader found the list unclear at a scale too thin for it.
	Fallback bool `json:"fallback,omitempty"`
	// Colours is the colour count (find_party_bars) beside it, for
	// comparison; zero when no EXP line said the digit height.
	Colours      int     `json:"colour_count"`
	Milliseconds float64 `json:"ms"`
}

// slotOut is one slot of the potion bar as read.
type slotOut struct {
	Index int    `json:"index"`
	Item  string `json:"item,omitempty"`
	Kind  string `json:"kind"`
	Count *int   `json:"count"`
	// Dropped is a count read but not kept: the icon was not clearly the
	// item's. Dist is how far the icon is from the nearest item's
	// fingerprint (0: the same).
	Dropped bool    `json:"dropped,omitempty"`
	Dist    float64 `json:"dist"`
}

// potionsOut is what the potion reader makes of the picture.
type potionsOut struct {
	Seen   bool      `json:"seen"`
	Layout string    `json:"layout,omitempty"`
	Mode   string    `json:"mode,omitempty"`
	Scale  float64   `json:"scale,omitempty"`
	Grab   rectOut   `json:"grab"`
	Slots  []slotOut `json:"slots"`
	Debug  string    `json:"debug,omitempty"`
	// Milliseconds is the time of the first look, without a hint.
	Milliseconds float64 `json:"ms"`
}

// readParty counts the party list as domain.Screen's party part does: the
// shape reader decides; while the filter is not known a list it reads as
// none is looked for the filtered way too; at a weak scale an unclear list
// is counted by its colours.
func (rd reader) readParty(frame *valobj.Frame, glyph float64, filtered, filterKnown bool) *partyOut {
	started := time.Now()

	hint := valobj.UIScale{}
	if glyph > 0 {
		if known, ok := rd.layout.ModeFromGlyphHeight(glyph, frame.Height); ok {
			hint = known
		}
	}

	look := rd.party.Read(frame, hint, valobj.PartyLook{}, filtered)

	if !filterKnown && look.Status == valobj.LookOK && look.Count == 1 {
		again := rd.party.Read(frame, hint, valobj.PartyLook{}, true)
		if again.Status == valobj.LookUnclear || (again.Status == valobj.LookOK && again.Count >= 2) {
			look = valobj.PartyLook{Status: valobj.LookUnclear, Scale: again.Scale, Box: again.Box}
		}
	}

	out := &partyOut{Status: look.Status.String(), Scale: look.Scale, Box: rectOut{look.Box.X, look.Box.Y, look.Box.W, look.Box.H}}

	if glyph > 0 {
		out.Colours = rd.party.ColourCount(frame, glyph)
	}

	if look.Status == valobj.LookUnclear && look.Scale > 0 && rd.party.Weak(look.Scale) {
		count := max(1, out.Colours)
		out.Count, out.Status, out.Fallback = &count, valobj.LookOK.String(), true
	} else if look.Status == valobj.LookOK {
		count := look.Count
		out.Count = &count
	}

	out.Milliseconds = since(started)

	return out
}

// readPotions reads the potion bar as domain.Screen's potion part does, on
// the part of the picture the bar can be in. debug, when set, is where a
// picture of the slots alone (their bounding box, nothing round it) goes.
func (rd reader) readPotions(frame *valobj.Frame, glyph float64, filtered bool, debug string) *potionsOut {
	started := time.Now()

	box := pixel.Clip(rd.potions.GrabBox(frame.Width, frame.Height, valobj.BarLook{}), frame.Width, frame.Height)
	out := &potionsOut{Grab: rectOut{box.X, box.Y, box.W, box.H}, Slots: []slotOut{}}

	part, ok := pixel.View(frame, box)
	if !ok {
		return out
	}

	hint := valobj.PotionHint{}
	if glyph > 0 {
		if known, ok := rd.layout.ModeFromGlyphHeight(glyph, frame.Height); ok {
			hint.Mode = known
		}
	}

	look := rd.potions.Read(valobj.PotionPicture{Frame: part, At: valobj.Point{X: box.X, Y: box.Y}, Width: frame.Width, Height: frame.Height}, hint, filtered)
	out.Milliseconds = since(started)
	out.Seen = look.Seen

	if !look.Seen {
		return out
	}

	out.Layout, out.Mode, out.Scale = look.Bar.Layout, modeName(look.Bar.Mode), look.Bar.Scale

	slots := append([]valobj.SlotRead(nil), look.Slots...)
	sort.SliceStable(slots, func(a, b int) bool { return slots[a].Index < slots[b].Index })

	for i := range slots {
		s := &slots[i]
		one := slotOut{Index: s.Index, Item: s.Item, Kind: s.Kind.String(), Dropped: s.Dropped, Dist: round3(s.Dist)}

		if s.CountRead {
			count := s.Count
			one.Count = &count
		}

		out.Slots = append(out.Slots, one)
	}

	if len(debug) != 0 && len(slots) != 0 {
		bound := slots[0].Rect
		for i := range slots {
			bound = union(bound, slots[i].Rect)
		}

		if crop, ok := pixel.View(frame, bound); ok {
			// A picture that could not be written is said on standard
			// error, as the tool's errors are; the reading goes on.
			if err := frames.SavePNG(debug, pixel.Copy(crop)); err != nil {
				fmt.Fprintln(os.Stderr, "readframe: "+err.Error())
			} else {
				out.Debug = debug
			}
		}
	}

	return out
}

// modeName is a UI size in a word.
func modeName(mode valobj.UIMode) string {
	switch mode {
	case valobj.UIModeDefault:
		return "default"
	case valobj.UIModeIdeal:
		return "ideal"
	default:
		return ""
	}
}

// union is the smallest rectangle holding a and b.
func union(a, b valobj.Rect) valobj.Rect {
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.W, b.X+b.W), max(a.Y+a.H, b.Y+b.H)

	return valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}
