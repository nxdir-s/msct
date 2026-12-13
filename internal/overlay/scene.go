package overlay

import (
	"strconv"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// View is what the window shows: the card, in one of its shapes, or one of
// the panels that take its place.
type View uint8

const (
	ViewCard View = iota
	ViewSettings
	ViewCapture
	ViewPick
	ViewLog
	// ViewPrices is the potion prices, opened from the settings.
	ViewPrices
	// ViewHotkeys is the hotkeys and their keys, opened from the
	// settings.
	ViewHotkeys
)

// PictureBox is one rectangle drawn over the capture picture.
type PictureBox struct {
	Rect kit.Rect
	// Kind is what it marks: "exp", "pct", "mesos".
	Kind string
}

// Picture is the capture as the "View capture" panel shows it.
type Picture struct {
	// Rect is where the picture is drawn.
	Rect kit.Rect
	// View is the picture and the part of the frame it shows.
	View *valobj.CaptureView
	// Zoom is how many points one pixel of the picture takes.
	Zoom  float64
	Boxes []PictureBox
	// Selection is the area being dragged; empty when there is none.
	Selection kit.Rect
}

// Scene is one picture of the window: its size and every widget on it, in
// points from its top left corner. A layout builds it and the shell draws
// it; nothing in it needs a window.
type Scene struct {
	W float64
	H float64

	Panels  []kit.Panel
	Lines   []kit.Line
	Bars    []kit.Progress
	Dots    []kit.Dot
	Labels  []kit.Label
	Pills   []kit.Pill
	Buttons []kit.Button
	Toggles []kit.Toggle
	Fields  []kit.TextField
	Lists   []kit.List
	Picture *Picture
	// Mesos is the picture round the mesos box, under the capture picture
	// in the "View capture" panel. It is only looked at: clicks and drags
	// go to Picture alone.
	Mesos *Picture
}

// scaled is the scene at k times its size.
func (s *Scene) scaled(fonts *kit.Fonts, k float64) *Scene {
	out := &Scene{W: s.W * k, H: s.H * k}

	for i := range s.Panels {
		out.Panels = append(out.Panels, s.Panels[i].Scaled(k))
	}

	for i := range s.Lines {
		out.Lines = append(out.Lines, s.Lines[i].Scaled(k))
	}

	for i := range s.Bars {
		out.Bars = append(out.Bars, s.Bars[i].Scaled(k))
	}

	for i := range s.Dots {
		out.Dots = append(out.Dots, s.Dots[i].Scaled(k))
	}

	for i := range s.Labels {
		out.Labels = append(out.Labels, s.Labels[i].Scaled(fonts, k))
	}

	for i := range s.Pills {
		out.Pills = append(out.Pills, s.Pills[i].Scaled(fonts, k))
	}

	for i := range s.Buttons {
		out.Buttons = append(out.Buttons, s.Buttons[i].Scaled(k))
	}

	for i := range s.Toggles {
		out.Toggles = append(out.Toggles, s.Toggles[i].Scaled(k))
	}

	for i := range s.Fields {
		out.Fields = append(out.Fields, s.Fields[i].Scaled(k))
	}

	for i := range s.Lists {
		out.Lists = append(out.Lists, s.Lists[i].Scaled(k))
	}

	out.Picture = s.Picture.scaled(k)
	out.Mesos = s.Mesos.scaled(k)

	return out
}

// scaled is the picture at k times its size, nil for no picture.
func (p *Picture) scaled(k float64) *Picture {
	if p == nil {
		return nil
	}

	pic := &Picture{Rect: p.Rect.Scaled(k), View: p.View, Zoom: p.Zoom * k, Selection: p.Selection.Scaled(k)}

	for i := range p.Boxes {
		pic.Boxes = append(pic.Boxes, PictureBox{Rect: p.Boxes[i].Rect.Scaled(k), Kind: p.Boxes[i].Kind})
	}

	return pic
}

// Part is one widget of a scene by name, for a test or a script.
type Part struct {
	// Name says what it is: "label EXP PER HOUR", "button start".
	Name string
	Rect kit.Rect
}

// Parts lists every widget that shows something of its own (not the
// panels and hairlines under them), with where it is.
func (s *Scene) Parts() []Part {
	parts := []Part{}

	for i := range s.Bars {
		parts = append(parts, Part{Name: "bar " + strconv.Itoa(i), Rect: s.Bars[i].Rect})
	}

	for i := range s.Dots {
		parts = append(parts, Part{Name: "dot " + strconv.Itoa(i), Rect: s.Dots[i].Rect()})
	}

	for i := range s.Labels {
		parts = append(parts, Part{Name: "label " + s.Labels[i].Text, Rect: s.Labels[i].Rect})
	}

	for i := range s.Pills {
		parts = append(parts, Part{Name: "pill " + s.Pills[i].Text, Rect: s.Pills[i].Rect})
	}

	for i := range s.Buttons {
		parts = append(parts, Part{Name: "button " + s.Buttons[i].ID, Rect: s.Buttons[i].Rect})
	}

	for i := range s.Toggles {
		parts = append(parts, Part{Name: "toggle " + s.Toggles[i].ID, Rect: s.Toggles[i].Rect})
	}

	for i := range s.Fields {
		parts = append(parts, Part{Name: "field " + s.Fields[i].ID, Rect: s.Fields[i].Rect})
	}

	for i := range s.Lists {
		parts = append(parts, Part{Name: "list " + s.Lists[i].ID, Rect: s.Lists[i].Rect})
	}

	if s.Picture != nil {
		parts = append(parts, Part{Name: "picture", Rect: s.Picture.Rect})
	}

	if s.Mesos != nil {
		parts = append(parts, Part{Name: "mesos picture", Rect: s.Mesos.Rect})
	}

	return parts
}

// targetKind says what kind of widget a Target is.
type targetKind uint8

const (
	targetNone targetKind = iota
	targetButton
	targetToggle
	targetField
	targetRow
	targetPicture
)

// rowPrefix starts the ID of a list row: "row:3".
const rowPrefix string = "row:"

// Target is the widget at a point, or the one with an ID.
type Target struct {
	kind targetKind
	// ID is the widget's ID; a list row's is "row:" and its number.
	ID   string
	Rect kit.Rect
	// row is the row's number, for a list row.
	row int
}

// At is the widget at p that takes a click. Its kind is targetNone on the
// background, which is where the window is dragged by.
func (s *Scene) At(p kit.Point) Target {
	for i := range s.Lists {
		if row, ok := s.Lists[i].RowAt(p); ok {
			return Target{kind: targetRow, ID: rowPrefix + strconv.Itoa(row), Rect: s.Lists[i].RowRect(row), row: row}
		}

		if s.Lists[i].Rect.Contains(p) {
			// The room under the last row: not a row, and not a
			// place to drag the window by either.
			return Target{kind: targetRow, ID: "", Rect: s.Lists[i].Rect, row: -1}
		}
	}

	for i := range s.Fields {
		if s.Fields[i].Rect.Contains(p) {
			return Target{kind: targetField, ID: s.Fields[i].ID, Rect: s.Fields[i].Rect}
		}
	}

	for i := range s.Toggles {
		if s.Toggles[i].Rect.Contains(p) {
			return Target{kind: targetToggle, ID: s.Toggles[i].ID, Rect: s.Toggles[i].Rect}
		}
	}

	for i := range s.Buttons {
		if s.Buttons[i].Rect.Contains(p) {
			return Target{kind: targetButton, ID: s.Buttons[i].ID, Rect: s.Buttons[i].Rect}
		}
	}

	if s.Picture != nil && s.Picture.Rect.Contains(p) {
		return Target{kind: targetPicture, ID: "picture", Rect: s.Picture.Rect}
	}

	return Target{}
}

// Find is the widget with the given ID. It is false when the scene has
// none.
func (s *Scene) Find(id string) (Target, bool) {
	for i := range s.Buttons {
		if s.Buttons[i].ID == id {
			return Target{kind: targetButton, ID: id, Rect: s.Buttons[i].Rect}, true
		}
	}

	for i := range s.Toggles {
		if s.Toggles[i].ID == id {
			return Target{kind: targetToggle, ID: id, Rect: s.Toggles[i].Rect}, true
		}
	}

	for i := range s.Fields {
		if s.Fields[i].ID == id {
			return Target{kind: targetField, ID: id, Rect: s.Fields[i].Rect}, true
		}
	}

	for i := range s.Lists {
		for row := range s.Lists[i].Rows {
			rect := s.Lists[i].RowRect(row)
			if rowPrefix+strconv.Itoa(row) == id && rect.Within(s.Lists[i].Rect) {
				return Target{kind: targetRow, ID: id, Rect: rect, row: row}, true
			}
		}
	}

	if s.Picture != nil && id == "picture" {
		return Target{kind: targetPicture, ID: id, Rect: s.Picture.Rect}, true
	}

	return Target{}, false
}

// IDs lists what can be clicked in the scene.
func (s *Scene) IDs() []string {
	ids := []string{}

	for i := range s.Buttons {
		ids = append(ids, s.Buttons[i].ID)
	}

	for i := range s.Toggles {
		ids = append(ids, s.Toggles[i].ID)
	}

	for i := range s.Fields {
		ids = append(ids, s.Fields[i].ID)
	}

	for i := range s.Lists {
		for row := range s.Lists[i].Rows {
			ids = append(ids, rowPrefix+strconv.Itoa(row))
		}
	}

	return ids
}
