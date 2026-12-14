package overlay

import (
	"strconv"

	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// logMode is what the part of the log panel under the table is for.
type logMode uint8

const (
	// logBrowse: the selected line's note and what can be done with it.
	logBrowse logMode = iota
	// logRename: a field with the map's name, to change it.
	logRename
	// logDelete: the question before the line is deleted.
	logDelete
)

// logState is what the log panel shows: the table's rows, the one that is
// selected and what is being done with it.
type logState struct {
	lines []logLine
	// picked is true while a row is selected, and sel is which.
	picked bool
	sel    int
	mode   logMode

	// noteField holds the selected row's note and noteWas what it held
	// when it was last read or saved. nameField is the map's name while it
	// is being changed.
	noteField kit.TextField
	noteWas   string
	nameField kit.TextField

	// year is this year, which the dates are written without.
	year int

	// said is what the last thing done answered ("Copied the line."); it
	// takes the hint's place. problem is the sentence that says the log
	// could not be read.
	said    string
	problem string
}

// line is the selected row, nil when none is.
func (l *logState) line() *logLine {
	if !l.picked || l.sel < 0 || l.sel >= len(l.lines) {
		return nil
	}

	return &l.lines[l.sel]
}

// logTitles are the titles of the table's columns.
func logTitles() [10]string {
	return [10]string{"Date", "Map", "Lv", "Class", "Party", "Time", "EXP/hr", "Mesos/hr", "Net", "Note"}
}

// logAligns is where each column's cells stand.
func logAligns() [10]kit.Align {
	return [10]kit.Align{kit.AlignLeft, kit.AlignLeft, kit.AlignCenter, kit.AlignLeft, kit.AlignCenter, kit.AlignCenter,
		kit.AlignRight, kit.AlignRight, kit.AlignRight, kit.AlignCenter}
}

// logMapColumn is the column that takes the room the others leave.
const logMapColumn int = 1

// logColumns measures the table's columns for a list of the given width:
// each as wide as its title and its widest cell, with the map's name
// taking what is left. When the others leave it less than its share, they
// are all made narrower, and a cell that no longer fits is cut by the
// canvas.
func (b *builder) logColumns(width float64, cellFont, titleFont kit.Font) []kit.Column {
	const (
		pad     float64 = 12
		between float64 = 10
		// mapMin is the least the map's name gets.
		mapMin float64 = 84
	)

	titles, aligns := logTitles(), logAligns()
	widths := [10]float64{}

	for j := range titles {
		widths[j] = b.width(titles[j], titleFont)
	}

	for i := range b.st.log.lines {
		cells := b.st.log.lines[i].cells.list()

		for j := range cells {
			if j != logMapColumn {
				widths[j] = max(widths[j], b.width(cells[j], cellFont))
			}
		}
	}

	room := width - 2*pad - between*float64(len(titles)-1)
	fixed := 0.0

	for j := range widths {
		if j != logMapColumn {
			fixed += widths[j]
		}
	}

	if most := room - mapMin; fixed > most && fixed > 0 {
		for j := range widths {
			widths[j] *= max(0, most) / fixed
		}

		fixed = max(0, most)
	}

	widths[logMapColumn] = max(0, room-fixed)

	columns := make([]kit.Column, len(titles))
	x := pad

	for j := range columns {
		columns[j] = kit.Column{X: x, W: widths[j], Align: aligns[j]}
		x += widths[j] + between
	}

	return columns
}

// logTable puts the table on the scene with its top at y: the titles of
// its columns, and the rows in a list that scrolls. It returns the y under
// it.
func (b *builder) logTable(y float64) float64 {
	const width float64 = logW - 2*side

	lines := b.st.log.lines
	cellFont := kit.Font{Weight: kit.SemiBold, Size: 11}
	titleFont := kit.Font{Weight: kit.SemiBold, Size: 9}

	columns := b.logColumns(width, cellFont, titleFont)
	titles := logTitles()
	bottom := y

	for j := range columns {
		text := b.elide(titles[j], titleFont, columns[j].W)
		l := b.label(side+columns[j].X, y, text, titleFont, b.theme.Dim)

		switch columns[j].Align {
		case kit.AlignCenter:
			l.Rect.X += (columns[j].W - l.Rect.W) / 2
		case kit.AlignRight:
			l.Rect.X += columns[j].W - l.Rect.W
		}

		b.put(l)
		bottom = max(bottom, l.Rect.Bottom())
	}

	y = max(y+14, bottom+3)

	list := kit.List{
		Rect:      kit.Rect{X: side, Y: y, W: width, H: min(logRows, float64(len(lines))) * logRowH},
		ID:        idEntries,
		Columns:   columns,
		RowHeight: logRowH,
		Font:      cellFont,
		Hover:     -1,
	}

	for i := range lines {
		list.Rows = append(list.Rows, kit.Row{Cells: lines[i].cells.list(), Quiet: lines[i].part, Selected: b.st.log.picked && b.st.log.sel == i})

		if b.st.hover == rowPrefix+strconv.Itoa(i) {
			list.Hover = i
		}
	}

	list.Scroll(b.st.offset)
	b.scene.Lists = append(b.scene.Lists, list)

	return y + list.Rect.H
}

// buttonRow puts buttons side by side from x on, each as wide as its words
// need, and returns the x after the last.
func (b *builder) buttonRow(x, y, h float64, ids, texts []string, kinds []kit.ButtonKind) float64 {
	for i := range ids {
		x += b.textButton(x, y, h, ids[i], texts[i], kinds[i]) + 6
	}

	return x
}

// logPanel lays out the log: where and whether the session is logging, the
// table of what was logged, and under it the selected line's note with what
// can be done with the line, the field its map is renamed in, or the
// question before it is deleted. What can be done with a line is buttons
// under the table, not a right-click menu or dialogs.
func (b *builder) logPanel() {
	const (
		room float64 = logW - 2*side
		h    float64 = 30
	)

	card := &b.st.card
	log := &b.st.log

	b.scene.W = logW
	b.title(logW, "EXP log")

	y := headH

	// The first row: where the log would file this moment, and "Save to
	// log" at its right whether or not that is known.
	const saveH float64 = 26

	saveW := b.width(textSaveLog, kit.Font{Weight: kit.SemiBold, Size: 11.5}) + 22
	b.textButton(side+room-saveW, y, saveH, idSaveLog, textSaveLog, kit.ButtonSecondary)

	whereFont := kit.Font{Weight: kit.SemiBold, Size: 12.5}
	if where := b.elide(card.LogWhere, whereFont, room-6-saveW-8); len(where) != 0 {
		b.put(b.label(side+3, 0, where, whereFont, b.theme.Text).Centered(y + saveH/2))
	}

	y += saveH + 4
	y = b.paragraph(side+3, y, room-6, card.LogStatus, b.theme.Dim)

	if len(card.LogNote) != 0 {
		y = b.paragraph(side+3, y, room-6, card.LogNote, b.theme.Text)
	}

	if len(card.LogProblem) != 0 {
		y = b.paragraph(side+3, y, room-6, card.LogProblem, b.theme.Warn)
	}

	if len(log.problem) != 0 {
		y = b.paragraph(side+3, y, room-6, log.problem, b.theme.Warn)
	}

	y += 8

	if len(log.lines) == 0 {
		b.panel(kit.Rect{X: side, Y: y, W: room, H: 2 * logRowH}, 10)
		b.paragraph(side+16, y+20, room-32, textNoLogs, b.theme.Dim)
		y += 2*logRowH + 10
	} else {
		y = b.logTable(y) + 10
	}

	line := log.line()
	hint := textLogHint

	switch {
	case len(log.lines) == 0:
		hint = ""
	case line == nil:
	case log.mode == logRename:
		name := b.label(side+3, 0, "Map name", kit.Font{Weight: kit.SemiBold, Size: 12}, b.theme.Text).Centered(y + h/2)
		b.put(name)

		fnt := kit.Font{Weight: kit.SemiBold, Size: 11.5}
		buttons := b.width("Rename", fnt) + 22 + 6 + b.width("Cancel", fnt) + 22

		field := log.nameField
		field.Rect = kit.Rect{X: name.Rect.Right() + 10, Y: y, W: side + room - buttons - 8 - name.Rect.Right() - 10, H: h}
		field.ID = idMapName
		field.Font = kit.Font{Weight: kit.SemiBold, Size: 12}
		b.scene.Fields = append(b.scene.Fields, field)

		b.buttonRow(side+room-buttons, y, h, []string{idRenameOK, idCancel}, []string{"Rename", "Cancel"},
			[]kit.ButtonKind{kit.ButtonPrimary, kit.ButtonSecondary})

		y += h + 8
		hint = "Every line of this map in the log gets the new name."
	case log.mode == logDelete:
		y = b.paragraph(side+3, y, room-6, line.deleteQuestion(log.year), b.theme.Warn) + 6
		b.buttonRow(side, y, h, []string{idDeleteOK, idCancel}, []string{"Delete", "Cancel"},
			[]kit.ButtonKind{kit.ButtonPrimary, kit.ButtonSecondary})

		y += h + 8
		hint = ""
	default:
		titleFont := kit.Font{Weight: kit.SemiBold, Size: 10.5}
		title := b.label(side+3, y, b.elide(line.noteTitle(log.year), titleFont, room-6), titleFont, b.theme.Dim)
		b.put(title)
		y = max(y+16, title.Rect.Bottom()+3)

		fnt := kit.Font{Weight: kit.SemiBold, Size: 11.5}
		save := b.width("Save note", fnt) + 22

		field := log.noteField
		field.Rect = kit.Rect{X: side, Y: y, W: room - save - 8, H: h}
		field.ID = idNote
		field.Font = kit.Font{Weight: kit.Regular, Size: 12}
		b.scene.Fields = append(b.scene.Fields, field)

		b.textButton(side+room-save, y, h, idNoteSave, "Save note", kit.ButtonSecondary)
		y += h + 8

		b.buttonRow(side, y, h, []string{idCopy, idRename, idDelete}, []string{"Copy line", "Rename map", line.deleteText()},
			[]kit.ButtonKind{kit.ButtonSecondary, kit.ButtonSecondary, kit.ButtonSecondary})
		y += h + 8

		// What the line's potions were, under its buttons: it wraps, and
		// the panel grows to hold it.
		if potions := line.potions(); len(potions) != 0 {
			y = b.paragraph(side+3, y, room-6, potions, b.theme.Dim)
		}

		// And its throwing stars, when they were counted.
		if stars := line.stars(); len(stars) != 0 {
			y = b.paragraph(side+3, y, room-6, stars, b.theme.Dim)
		}

		hint = line.hint()
	}

	if len(log.said) != 0 {
		hint = log.said
	}

	y = b.paragraph(side+3, y, room-6, hint, b.theme.Faint)

	if len(b.st.notice) != 0 {
		y = b.paragraph(side+3, y, room-6, b.st.notice, b.theme.Warn)
	}

	b.scene.H = y + side - 4
}
