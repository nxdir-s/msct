package overlay

import (
	"strconv"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// title puts a panel's heading and its Done button on the scene.
func (b *builder) title(w float64, text string) {
	b.heading(w, text, "Done")
}

// heading puts a panel's heading on the scene with the button that leaves
// the panel, which says button.
func (b *builder) heading(w float64, text, button string) {
	b.put(b.label(side, 0, text, kit.Font{Weight: kit.Bold, Size: 15}, b.theme.Text).Centered(27))
	b.button(kit.Button{Rect: kit.Rect{X: w - side - 64, Y: 12, W: 64, H: 30}, ID: idDone, Text: button, Kind: kit.ButtonSecondary,
		Font: kit.Font{Weight: kit.SemiBold, Size: 12}, Radius: 10})
}

// settingRow puts the name of one settings row on the scene and returns
// the y of the row's middle.
func (b *builder) settingRow(y float64, name string) float64 {
	// A switch is the narrowest thing at a row's right end: the name
	// stops short of it.
	return b.settingRowTo(y, name, side+inner-12-44-8)
}

// settingRowTo is settingRow with the name cut to end by right.
func (b *builder) settingRowTo(y float64, name string, right float64) float64 {
	mid := y + settingsH/2
	fnt := kit.Font{Weight: kit.Regular, Size: 12.5}

	b.put(b.label(side+16, 0, b.elide(name, fnt, right-side-16), fnt, b.theme.Text).Centered(mid))

	return mid
}

// stepper puts a minus button, a value and a plus button at the right of a
// settings row.
func (b *builder) stepper(mid float64, down, up, value string) {
	const (
		btn    float64 = 30
		valueW float64 = 56
	)

	right := side + inner - 12
	b.button(kit.Button{Rect: kit.Rect{X: right - btn, Y: mid - btn/2, W: btn, H: btn}, ID: up, Icon: kit.IconPlus, Radius: 9})
	b.button(kit.Button{Rect: kit.Rect{X: right - 2*btn - valueW, Y: mid - btn/2, W: btn, H: btn}, ID: down, Icon: kit.IconMinus, Radius: 9})

	fnt := kit.Font{Weight: kit.Bold, Size: 12.5}
	l := b.label(0, 0, value, fnt, b.theme.Text).Centered(mid)
	l.Rect.X = right - btn - valueW/2 - l.Rect.W/2
	b.put(l)
}

// settingsPanel lays out the settings: the transparency, the size, the
// pause-after seconds, No Reset, Log this run, click-through, the potions
// (the switch that counts them and the door to their prices), the hotkeys
// (their switch and the door to their keys), the doors to the other panels,
// the data folder and the way out, and how the game's window is found. The
// overlay is always above the game, so there is no switch for that.
func (b *builder) settingsPanel() {
	s := &b.st.settings
	b.scene.W = panelW
	b.title(panelW, "Settings")

	y := headH

	const rows float64 = 6

	b.panel(kit.Rect{X: side, Y: y, W: inner, H: rows * settingsH}, 14)

	for i := 1; i < int(rows); i++ {
		b.hairline(side+16, y+float64(i)*settingsH, side+inner-16, y+float64(i)*settingsH)
	}

	mid := b.settingRow(y, "Transparency")
	b.stepper(mid, idOpacityDown, idOpacityUp, strconv.Itoa(entity.MaxOpacity-s.Opacity)+"%")

	mid = b.settingRow(y+settingsH, "Size")
	b.stepper(mid, idScaleDown, idScaleUp, strconv.Itoa(s.UIScale)+"%")

	mid = b.settingRow(y+2*settingsH, "Pause after no EXP for")
	unit := b.label(0, 0, "s", kit.Font{Weight: kit.Regular, Size: 12.5}, b.theme.Dim).RightAligned(side + inner - 14).Centered(mid)
	b.put(unit)

	field := b.st.gapField
	field.Rect = kit.Rect{X: unit.Rect.X - 6 - 64, Y: mid - 15, W: 64, H: 30}
	field.ID = idGap
	field.Font = kit.Font{Weight: kit.Bold, Size: 12.5}
	b.scene.Fields = append(b.scene.Fields, field)

	// "No Reset: keep the numbers across maps" and "Log this run". They
	// are the session's switches, not stored settings: they show what the
	// Snapshot says.
	mid = b.settingRow(y+3*settingsH, "No Reset: keep numbers across maps")
	b.scene.Toggles = append(b.scene.Toggles, kit.Toggle{Rect: kit.Rect{X: side + inner - 12 - 44, Y: mid - 12, W: 44, H: 24}, ID: idNoReset, On: b.st.card.NoReset})

	mid = b.settingRow(y+4*settingsH, "Log this run")
	b.scene.Toggles = append(b.scene.Toggles, kit.Toggle{Rect: kit.Rect{X: side + inner - 12 - 44, Y: mid - 12, W: 44, H: 24}, ID: idLogRun, On: b.st.card.LogRun})

	b.throughRow(y + 5*settingsH)

	y += rows*settingsH + 12
	y = b.potionsSection(y)
	y = b.starsSection(y)
	y = b.hotkeysSection(y)

	half := (inner - 8) / 2
	fnt := kit.Font{Weight: kit.SemiBold, Size: 12}
	b.button(kit.Button{Rect: kit.Rect{X: side, Y: y, W: inner, H: 36}, ID: idLog, Text: "EXP log", Font: fnt, Radius: 11})
	y += 36 + 8
	b.button(kit.Button{Rect: kit.Rect{X: side, Y: y, W: half, H: 36}, ID: idCapture, Text: "View capture", Font: fnt, Radius: 11})
	b.button(kit.Button{Rect: kit.Rect{X: side + half + 8, Y: y, W: half, H: 36}, ID: idPick, Text: "Pick window", Font: fnt, Radius: 11})
	y += 36 + 8
	b.button(kit.Button{Rect: kit.Rect{X: side, Y: y, W: half, H: 36}, ID: idData, Text: "Data folder", Font: fnt, Radius: 11})
	b.button(kit.Button{Rect: kit.Rect{X: side + half + 8, Y: y, W: half, H: 36}, ID: idQuit, Text: "Quit msct", Font: fnt, Radius: 11})
	y += 36

	y = b.paragraph(side+3, y+8, inner-6, gameWindowText(s), b.theme.Faint) - 4

	if len(b.st.notice) != 0 {
		y = b.paragraph(side+3, y+8, inner-6, b.st.notice, b.theme.Warn) - 4
	}

	b.scene.H = y + side
}

// gameWindowText says how the game's window is found: by the usual rule, or
// as the window of the application the user picked.
func gameWindowText(s *entity.Settings) string {
	if len(s.GameOwner) == 0 {
		return "The game's window is found by its name. Pick window chooses another."
	}

	return "The game is the window of " + s.GameOwner + ", as you picked. Pick window, then Find automatically, goes back."
}

// potionsSection puts the settings' quick-slot rows on the scene with
// their heading at y, the "Quick slot items" section: the switch that
// counts the items used from the quick slots (potions, foods, pet food,
// scrolls) and what they cost, and the way to the prices. It returns the y
// under them.
func (b *builder) potionsSection(y float64) float64 {
	head := b.label(side+2, y, "QUICK SLOT ITEMS", kit.Font{Weight: kit.SemiBold, Size: 9}, b.theme.Dim)
	b.put(head)
	y = max(y+16, head.Rect.Bottom()+3)

	b.panel(kit.Rect{X: side, Y: y, W: inner, H: 2 * settingsH}, 14)
	b.hairline(side+16, y+settingsH, side+inner-16, y+settingsH)

	mid := b.settingRow(y, "Count items used and what they cost")
	b.scene.Toggles = append(b.scene.Toggles, kit.Toggle{Rect: kit.Rect{X: side + inner - 12 - 44, Y: mid - 12, W: 44, H: 24}, ID: idPotions,
		On: b.st.settings.PotionsOn})

	fnt := kit.Font{Weight: kit.SemiBold, Size: 12}
	w := b.width("Prices", fnt) + 28
	x := side + inner - 12 - w
	mid = b.settingRowTo(y+settingsH, "What each item costs you", x-8)
	b.button(kit.Button{Rect: kit.Rect{X: x, Y: mid - 15, W: w, H: 30}, ID: idPrices, Text: "Prices", Font: fnt, Radius: 10})

	return y + 2*settingsH + 12
}

// starsSection puts the settings' throwing stars row on the scene with its
// heading at y, the "Throwing stars" section: the switch that counts the
// stars thrown, read from the inventory's Use tab. It returns the y under
// it.
func (b *builder) starsSection(y float64) float64 {
	head := b.label(side+2, y, "THROWING STARS", kit.Font{Weight: kit.SemiBold, Size: 9}, b.theme.Dim)
	b.put(head)
	y = max(y+16, head.Rect.Bottom()+3)

	b.panel(kit.Rect{X: side, Y: y, W: inner, H: settingsH}, 14)

	mid := b.settingRow(y, "Count throwing stars used")
	b.scene.Toggles = append(b.scene.Toggles, kit.Toggle{Rect: kit.Rect{X: side + inner - 12 - 44, Y: mid - 12, W: 44, H: 24}, ID: idStars,
		On: b.st.settings.StarsOn})

	return y + settingsH + 12
}

// boxMesos is the mark of the mesos box on its own picture.
const boxMesos string = "mesos"

// boxKinds are the marks the capture viewer draws on the capture picture:
// the digits of the EXP number and of the percentage.
func boxKinds() []string {
	return []string{"exp", "pct"}
}

// mesosPicture puts the picture round the mesos box under the capture
// picture, with the box the number was read in marked, and returns the y
// under it. Without one (the inventory was never open) nothing is put.
func (b *builder) mesosPicture(y float64, view *valobj.CaptureView) float64 {
	if view == nil || view.Image == nil || view.Image.Width <= 0 || view.Image.Height <= 0 {
		return y
	}

	const room float64 = captureW - 2*side

	capFont := kit.Font{Weight: kit.SemiBold, Size: 9}
	head := b.label(side+3, y, "MESOS", capFont, b.theme.Dim)
	b.put(head)
	y = head.Rect.Bottom() + 6

	w, h := float64(view.Image.Width), float64(view.Image.Height)
	zoom := min(captureZoom, room/w, mesosMaxH/h)

	pic := &Picture{View: view, Zoom: zoom, Rect: kit.Rect{X: side + (room-w*zoom)/2, Y: y, W: w * zoom, H: h * zoom}}

	for i := range view.Boxes {
		box := &view.Boxes[i]
		if box.Kind != boxMesos {
			continue
		}

		r := kit.Rect{X: float64(box.Rect.X), Y: float64(box.Rect.Y), W: float64(box.Rect.W), H: float64(box.Rect.H)}
		pic.Boxes = append(pic.Boxes, PictureBox{Rect: r.Scaled(zoom).Moved(pic.Rect.X, pic.Rect.Y).Clamped(pic.Rect), Kind: box.Kind})
	}

	b.scene.Mesos = pic

	return y + pic.Rect.H + 10
}

// capturePanel lays out the capture viewer: the last picture the engine
// read, blown up, with a box around each digit, and under it the picture
// round the mesos box; or, while an area is being selected, the first
// picture alone to drag on.
func (b *builder) capturePanel() {
	b.scene.W = captureW
	b.title(captureW, "View capture")

	const room float64 = captureW - 2*side

	y := headH
	view := b.st.capture

	if view == nil || view.Image == nil || view.Image.Width <= 0 || view.Image.Height <= 0 {
		b.panel(kit.Rect{X: side, Y: y, W: room, H: 72}, 14)
		b.paragraph(side+18, y+28, room-36, textNoCapture, b.theme.Dim)
		b.scene.H = y + 72 + side

		return
	}

	w, h := float64(view.Image.Width), float64(view.Image.Height)
	zoom := min(captureZoom, room/w, captureMaxH/h)

	pic := &Picture{View: view, Zoom: zoom, Rect: kit.Rect{X: side + (room-w*zoom)/2, Y: y, W: w * zoom, H: h * zoom}}

	if !b.st.selecting {
		kinds := boxKinds()

		for i := range view.Boxes {
			box := &view.Boxes[i]

			for j := range kinds {
				if box.Kind != kinds[j] {
					continue
				}

				r := kit.Rect{X: float64(box.Rect.X), Y: float64(box.Rect.Y), W: float64(box.Rect.W), H: float64(box.Rect.H)}
				pic.Boxes = append(pic.Boxes, PictureBox{Rect: r.Scaled(zoom).Moved(pic.Rect.X, pic.Rect.Y).Clamped(pic.Rect), Kind: box.Kind})
			}
		}
	}

	if b.st.selecting && b.st.dragged {
		pic.Selection = kit.Spanning(b.st.from, b.st.to).Scaled(zoom).Moved(pic.Rect.X, pic.Rect.Y).Clamped(pic.Rect)
	}

	b.scene.Picture = pic
	y += pic.Rect.H + 10

	if !b.st.selecting {
		y = b.mesosPicture(y, view.Mesos)
	}

	switch {
	case b.st.selecting:
		y = b.paragraph(side+3, y, room-6, textDragHint, b.theme.Accent)
	case view.Whole:
		y = b.paragraph(side+3, y, room-6, textWhole, b.theme.Faint)
	default:
		y = b.paragraph(side+3, y, room-6, textBoxes, b.theme.Faint)
	}

	if b.st.settings.HasArea() && !b.st.selecting {
		y = b.paragraph(side+3, y, room-6, textUsingArea, b.theme.Faint)
	}

	if len(b.st.notice) != 0 {
		y = b.paragraph(side+3, y, room-6, b.st.notice, b.theme.Warn)
	}

	y += 6
	fnt := kit.Font{Weight: kit.SemiBold, Size: 12}

	if b.st.selecting {
		b.button(kit.Button{Rect: kit.Rect{X: side, Y: y, W: 120, H: 36}, ID: idCancelSelect, Text: "Cancel", Font: fnt, Radius: 11})
	} else {
		kind := kit.ButtonSecondary
		if view.Whole {
			kind = kit.ButtonPrimary
		}

		b.button(kit.Button{Rect: kit.Rect{X: side, Y: y, W: 120, H: 36}, ID: idSelect, Text: "Select area", Kind: kind, Font: fnt, Radius: 11})

		if b.st.settings.HasArea() {
			b.button(kit.Button{Rect: kit.Rect{X: side + 128, Y: y, W: 120, H: 36}, ID: idFollow, Text: "Follow game", Font: fnt, Radius: 11})
		}
	}

	b.scene.H = y + 36 + side
}

// windowRow is how one window is listed: the application and the window's
// title, and its size.
func windowRow(w *entity.Window) kit.Row {
	title := w.Owner
	if len(w.Title) != 0 && w.Title != w.Owner {
		title += " · " + w.Title
	}

	return kit.Row{Title: title, Note: strconv.Itoa(int(w.Width)) + " × " + strconv.Itoa(int(w.Height))}
}

// pickPanel lays out the window list: every window that could be the game,
// to click on, with Refresh and the way back to finding it automatically.
func (b *builder) pickPanel() {
	b.scene.W = panelW
	b.title(panelW, "Pick window")

	y := b.paragraph(side+3, headH, inner-6, textPickHint, b.theme.Faint) + 6

	if len(b.st.windows) == 0 {
		b.panel(kit.Rect{X: side, Y: y, W: inner, H: 2 * listRowH}, 10)
		b.paragraph(side+16, y+20, inner-32, textNoWindows, b.theme.Dim)
		y += 2 * listRowH
	} else {
		list := kit.List{
			Rect:      kit.Rect{X: side, Y: y, W: inner, H: min(listRows, float64(len(b.st.windows))) * listRowH},
			ID:        idWindows,
			RowHeight: listRowH,
			Font:      kit.Font{Weight: kit.SemiBold, Size: 12},
			Hover:     -1,
		}

		for i := range b.st.windows {
			list.Rows = append(list.Rows, windowRow(&b.st.windows[i]))

			if b.st.hover == rowPrefix+strconv.Itoa(i) {
				list.Hover = i
			}
		}

		list.Scroll(b.st.offset)
		b.scene.Lists = append(b.scene.Lists, list)
		y += list.Rect.H
	}

	if len(b.st.notice) != 0 {
		y = b.paragraph(side+3, y+8, inner-6, b.st.notice, b.theme.Warn) - 8
	}

	y += 12
	half := (inner - 8) / 2
	fnt := kit.Font{Weight: kit.SemiBold, Size: 12}
	b.button(kit.Button{Rect: kit.Rect{X: side, Y: y, W: half, H: 36}, ID: idRefresh, Text: "Refresh", Font: fnt, Radius: 11})
	b.button(kit.Button{Rect: kit.Rect{X: side + half + 8, Y: y, W: half, H: 36}, ID: idAuto, Text: "Find automatically", Font: fnt, Radius: 11})

	b.scene.H = y + 36 + side
}
