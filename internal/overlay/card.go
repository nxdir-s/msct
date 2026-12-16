package overlay

import (
	"image/color"
	"strconv"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// The docked card, msct's own design (Claude Design, the TrackerE board):
// the card in the strip, the tab of the map log over it, the log's drawer,
// and the pill that stands in for the card while there is no game. Sizes in
// points at the Size the card is laid out at.
const (
	cardPadTop    float64 = 8
	cardPadSide   float64 = 10
	cardPadBottom float64 = 9
	// cardGap is the room between two rows of the card.
	cardGap    float64 = 4
	cardRadius float64 = 10
	// cardInk and drawerInk are how much of the window's ink the card and
	// the drawer cover what is under them with, and pillInk the pill.
	cardInk   float64 = 0.9
	drawerInk float64 = 0.94
	pillInk   float64 = 0.92

	// toolW and toolH are the card's small buttons, toolGap the room
	// between them, toolIcon their icon, and moreH the narrow card's one
	// button.
	toolW    float64 = 22
	toolH    float64 = 18
	toolGap  float64 = 2
	toolIcon float64 = 10
	moreH    float64 = 16
	// dotR is the status dot's radius.
	dotR float64 = 3.5

	// barH is the height of the level bar.
	barH float64 = 3

	// levelH is the height of the row the level is typed into, and
	// messageLines the most lines the card says something in.
	levelH       float64 = 22
	messageLines int     = 3

	tabH      float64 = 18
	tabInset  float64 = 10
	tabRadius float64 = 7
	tabPad    float64 = 8
	tabIcon   float64 = 9

	drawerPadTop    float64 = 8
	drawerPadBottom float64 = 6
	// drawerGap is the room between the drawer's rows, drawerRowPad the
	// room inside one, and drawerMost the most it ever lists.
	drawerGap    float64 = 2
	drawerRowPad float64 = 4
	drawerMost   int     = 12
	// The drawer's columns: their gap and the widths of all but the map.
	colGap  float64 = 6
	colTime float64 = 38
	colExp  float64 = 40
	colMeso float64 = 44

	pillPadY    float64 = 6
	pillPadLeft float64 = 10
	pillPadRite float64 = 6
	pillGap     float64 = 8
	pillDotR    float64 = 4
	pillRowH    float64 = 22
	pillCloseW  float64 = 24
	// pillStatusW is the most room the pill's few words take.
	pillStatusW float64 = 220

	// recentGap is the room between the parts of the card's row of the
	// last five minutes, and textFiveMin the words in front of it.
	recentGap   float64 = 6
	textFiveMin string  = "LAST 5 MIN"

	textPickWindow string = "Pick window"
	// textSaveShort is the drawer's "Save to log" button, textSaveLog the
	// full log's.
	textSaveShort string = "Save"
	textSaveLog   string = "Save to log"
	// subMinW is the least room the drawer's few words beside its title
	// are shown in.
	subMinW     float64 = 36
	textOpenLog string  = "Open full log"
	textNoMaps  string  = "Nothing logged yet today."
	textUse     string  = "Use"
)

// mapsText is "4 maps", or "1 map".
func mapsText(n int) string {
	if n == 1 {
		return "1 map"
	}

	return strconv.Itoa(n) + " maps"
}

// placeName is the card's top line: the map, "Paused · Map" while paused,
// and the status's few words while the map is not known.
func (b *builder) placeName() string {
	card := &b.st.card

	switch {
	case len(card.Map) == 0:
		return card.Status
	case card.State == valobj.StatePaused:
		return "Paused · " + card.Map
	default:
		return card.Map
	}
}

// needsSaying is true when the card says something under its numbers: only
// when something is wrong or not there yet, the player is asked for the
// level, or a "Save to log" just said what came of it.
func (b *builder) needsSaying() bool {
	state := b.st.card.State

	return len(b.st.notice) != 0 || state == valobj.StateAlert || state == valobj.StateWaiting || b.st.card.LevelNeeded ||
		len(b.st.card.LogNote) != 0
}

// card lays out the card docked on the game, d's size, with the tab of the
// map log or the open drawer over it.
func (b *builder) card(d *cardDock) {
	w := d.W
	class := classOf(w)
	through := b.st.clickingThrough()
	open := b.st.settings.LogOpen && class != classNarrow && !through
	tab := !open && class != classNarrow && !through

	b.scene.W = w

	top := 0.0

	switch {
	case open:
		// The card's own height first, for the rows the drawer has room
		// for above it.
		probe := *b
		probe.scene = &Scene{}
		h := probe.cardBody(0, w, class, through, true)

		top = b.drawer(w, d.MaxH-h, d.MaxH > 0, class == classWide)
	case tab:
		b.tab(w, len(b.st.drawer))
		top = tabH
	}

	b.scene.H = b.cardBody(top, w, class, through, open)
}

// paint picks a colour for the card's numbers: what they are in, or the
// quieter colour while the session is paused.
func (b *builder) paint(clr color.NRGBA, quiet color.NRGBA) color.NRGBA {
	if b.st.card.State == valobj.StatePaused {
		return quiet
	}

	return clr
}

// cardBody puts the card itself on the scene with its top at y0, w wide,
// and returns the y under it. squareTop squares its top corners, for the
// drawer standing on it.
func (b *builder) cardBody(y0, w float64, class widthClass, through, squareTop bool) float64 {
	card := &b.st.card
	th := b.theme
	left, right := cardPadSide, w-cardPadSide
	narrow := class == classNarrow

	panelAt := len(b.scene.Panels)

	y := y0 + cardPadTop
	y = b.topRow(y, left, right, narrow, through) + cardGap
	y = b.rateRow(y, left, right, narrow) + cardGap

	if !narrow {
		y = b.recentRow(y, left, right) + cardGap
	}

	b.scene.Bars = append(b.scene.Bars, kit.Progress{Rect: kit.Rect{X: left, Y: y, W: right - left, H: barH}, Fraction: card.Fraction,
		Color: b.paint(th.Fill, th.Ghost)})
	y += barH

	if !narrow {
		y = b.bottomLine(y+cardGap, left, right)
	}

	if b.needsSaying() {
		y = b.message(y+cardGap, left, right)
	}

	if card.LevelNeeded && !through {
		y = b.levelRow(y+cardGap+2, left, right, narrow)
	}

	y += cardPadBottom

	ground := kit.Panel{Rect: kit.Rect{Y: y0, W: w, H: y - y0}, Radius: cardRadius, Fill: kit.Alpha(th.Ink, cardInk), Border: th.Line,
		SquareTop: squareTop}
	b.scene.Panels = append(b.scene.Panels[:panelAt], append([]kit.Panel{ground}, b.scene.Panels[panelAt:]...)...)

	return y
}

// topRow puts the card's top row on the scene with its top at y: the status
// dot, the map, and the buttons (play or pause, reset, settings), the
// narrow card's one button, or, while clicks pass through, the key that
// stops it. It returns the y under the row.
func (b *builder) topRow(y, left, right float64, narrow, through bool) float64 {
	card := &b.st.card
	th := b.theme
	mid := y + toolH/2

	b.scene.Dots = append(b.scene.Dots, kit.Dot{Center: kit.Point{X: left + dotR, Y: mid}, Radius: dotR, Color: b.stateColor()})

	limit := right

	switch {
	case through:
		// The key gets what it needs, leaving the map no less than a
		// few letters (22 points: on the narrowest card that leaves
		// "Shift+6" whole).
		fnt := kit.Font{Weight: kit.SemiBold, Size: 10}
		room := right - left - 2*dotR - 6 - min(22, (right-left)/2)
		l := b.label(0, 0, "", fnt, th.Faint)
		l.Text = b.elide(b.keyText(throughKey(&b.st.settings)), fnt, room)
		l.Rect.W = b.width(l.Text, fnt)
		l = l.RightAligned(right).Centered(mid)
		b.put(l)
		limit = l.Rect.X - 6
	case narrow:
		b.button(kit.Button{Rect: kit.Rect{X: right - toolW, Y: mid - moreH/2, W: toolW, H: moreH}, ID: idMore, Icon: kit.IconMore,
			Kind: kit.ButtonTool, Radius: 6, IconSize: toolIcon})
		limit = right - toolW - 6
	default:
		// Right to left: settings, reset, play or pause.
		ids := [3]string{idSettings, idReset, idStart}
		icons := [3]kit.Icon{kit.IconGear, kit.IconReset, card.ButtonIcon}
		x := right

		for i := range ids {
			x -= toolW
			b.button(kit.Button{Rect: kit.Rect{X: x, Y: y, W: toolW, H: toolH}, ID: ids[i], Icon: icons[i], Kind: kit.ButtonTool,
				Radius: 6, IconSize: toolIcon})
			x -= toolGap
		}

		limit = x + toolGap - 6
	}

	fnt := kit.Font{Weight: kit.Bold, Size: 11}
	x := left + 2*dotR + 6
	b.put(b.label(x, 0, b.elide(b.placeName(), fnt, limit-x), fnt, th.Text).Centered(mid))

	return y + toolH
}

// rateRow puts the EXP per hour on the scene with the top of its digits at
// y, "EXP/h" after it on the same baseline, and the time to the next level
// with what it is to: at the right of the same line where there is room,
// under the rate where there is not (always on a narrow card). It returns
// the y under the row.
func (b *builder) rateRow(y, left, right float64, narrow bool) float64 {
	card := &b.st.card
	th := b.theme
	room := right - left

	sizes := []float64{20, 18, 16, 14, 12}
	if narrow {
		sizes = []float64{16, 14, 12, 10}
	}

	fnt := kit.Font{Weight: kit.ExtraBold, Size: sizes[0]}

	for i := range sizes {
		fnt.Size = sizes[i]

		if b.width(card.RateShort, fnt) <= room {
			break
		}
	}

	rateClr := th.Accent
	if !card.RateKnown {
		rateClr = th.Ghost
	}

	baseline := y + b.capHeight(fnt)
	rate := b.number(left, baseline, b.elide(card.RateShort, fnt, room), fnt, b.paint(rateClr, th.Faint))
	b.put(rate)

	bottom := rate.Rect.Bottom()
	end := rate.Rect.Right()

	unit := b.label(0, 0, "EXP/h", kit.Font{Weight: kit.ExtraBold, Size: 10}, th.Dim)
	if end+6+unit.Rect.W <= right {
		unit = b.based(unit, baseline)
		unit.Rect.X = end + 6
	} else {
		baseline = bottom + b.ascent(unit.Font)
		unit = b.based(unit, baseline)
		unit.Rect.X = left
	}

	b.put(unit)
	bottom, end = max(bottom, unit.Rect.Bottom()), unit.Rect.Right()

	eta := b.label(0, 0, card.ToLevel, kit.Font{Weight: kit.ExtraBold, Size: 13}, b.paint(th.Eta, th.Faint))
	caption := b.label(0, 0, card.ToLevelCaption, kit.Font{Weight: kit.Bold, Size: 10}, th.Dim)
	group := eta.Rect.W + 4 + caption.Rect.W

	if !narrow && end+6+group <= right {
		caption = b.based(caption.RightAligned(right), baseline)
		eta = b.based(eta.RightAligned(caption.Rect.X-4), baseline)
		b.put(eta)
		b.put(caption)

		return max(bottom, eta.Rect.Bottom(), caption.Rect.Bottom())
	}

	// Under the rate: the time and its words on one line where they fit,
	// each on its own where they do not.
	baseline = bottom + b.ascent(eta.Font)
	eta.Text = b.elide(eta.Text, eta.Font, room)
	eta.Rect.W = b.width(eta.Text, eta.Font)
	eta = b.based(eta, baseline)
	eta.Rect.X = left
	b.put(eta)

	if eta.Rect.Right()+4+caption.Rect.W <= right {
		caption = b.based(caption, baseline)
		caption.Rect.X = eta.Rect.Right() + 4
	} else {
		caption.Text = b.elide(caption.Text, caption.Font, room)
		caption.Rect.W = b.width(caption.Text, caption.Font)
		caption = b.based(caption, eta.Rect.Bottom()+b.ascent(caption.Font))
		caption.Rect.X = left
	}

	b.put(caption)

	return max(eta.Rect.Bottom(), caption.Rect.Bottom())
}

// recentPart is one piece of the card's row of the last five minutes.
type recentPart struct {
	text string
	fnt  kit.Font
	clr  color.NRGBA
}

// recentRow puts the EXP per hour of the last five minutes on the scene with
// the top of its line at y, all on one baseline: "LAST 5 MIN", the rate in three
// figures, "EXP/h", and how it compares with the session's rate. While the
// rate is not known it is "LAST 5 MIN" and a dash, with no unit and no trend.
// What does not fit is left out from the end, the trend first, then the
// unit. It returns the y under the row.
func (b *builder) recentRow(y, left, right float64) float64 {
	card := &b.st.card
	th := b.theme
	value := kit.Font{Weight: kit.ExtraBold, Size: 11}
	small := kit.Font{Weight: kit.ExtraBold, Size: 10}

	parts := []recentPart{{text: textFiveMin, fnt: kit.Font{Weight: kit.ExtraBold, Size: 9}, clr: th.Dim}}

	switch {
	case !card.RecentKnown:
		parts = append(parts, recentPart{text: card.RecentShort, fnt: value, clr: th.Ghost})
	default:
		parts = append(parts, recentPart{text: card.RecentShort, fnt: value, clr: b.paint(th.Text, th.Faint)},
			recentPart{text: "EXP/h", fnt: small, clr: th.Dim})

		trend := th.Dim

		switch card.RecentTrend {
		case TrendUp:
			trend = th.Good
		case TrendDown:
			trend = th.Down
		}

		if len(card.RecentTrendText) != 0 {
			parts = append(parts, recentPart{text: card.RecentTrendText, fnt: small, clr: b.paint(trend, th.Faint)})
		}
	}

	// The words and the rate always; what follows them only where it fits.
	// What is left is cut only when the two alone do not fit.
	fits := false

	for !fits {
		total := float64(len(parts)-1) * recentGap

		for i := range parts {
			total += b.width(parts[i].text, parts[i].fnt)
		}

		fits = total <= right-left
		if fits || len(parts) <= 2 {
			break
		}

		parts = parts[:len(parts)-1]
	}

	baseline := y + b.ascent(value)
	x := left
	bottom := y

	for i := range parts {
		text := parts[i].text
		if !fits {
			text = b.elide(text, parts[i].fnt, right-x)
		}

		l := b.label(x, 0, text, parts[i].fnt, parts[i].clr)
		l = b.based(l, baseline)
		b.put(l)

		if len(l.Text) != 0 {
			x, bottom = l.Rect.Right()+recentGap, max(bottom, l.Rect.Bottom())
		}
	}

	return bottom
}

// linePart is one coloured piece of the card's bottom line.
type linePart struct {
	text string
	clr  color.NRGBA
}

// bottomLine puts the card's bottom line on the scene with its top at y:
// "LV 58 · 20.29%", the mesos per hour and the net mesos, or the
// words that ask for the inventory in the place of the mesos. What does
// not fit is left out from the end. It returns the y under the line.
func (b *builder) bottomLine(y, left, right float64) float64 {
	card := &b.st.card
	th := b.theme
	fnt := kit.Font{Weight: kit.Bold, Size: 10}

	parts := []linePart{}

	level := card.Level
	if len(card.Percent) != 0 {
		if len(level) != 0 {
			level += " · "
		}

		level += card.Percent
	}

	if len(level) != 0 {
		parts = append(parts, linePart{text: level, clr: th.Dim})
	}

	switch {
	case card.MesosAsk:
		parts = append(parts, linePart{text: textInventoryShort, clr: th.Dim})
	default:
		parts = append(parts, linePart{text: card.Mesos + " mesos/h", clr: b.paint(th.Text, th.Faint)})

		if len(card.Net) != 0 {
			net := th.Good
			if card.NetLoss {
				net = th.Bad
			}

			parts = append(parts, linePart{text: "net " + card.Net, clr: b.paint(net, th.Faint)})
		}
	}

	const sep string = " · "

	sepW := b.width(sep, fnt)

	for len(parts) > 1 {
		total := float64(len(parts)-1) * sepW

		for i := range parts {
			total += b.width(parts[i].text, fnt)
		}

		if total <= right-left {
			break
		}

		parts = parts[:len(parts)-1]
	}

	x := left
	bottom := y

	for i := range parts {
		if i > 0 {
			l := b.label(x, y, sep, fnt, th.Dim)
			b.put(l)
			x = l.Rect.Right()
		}

		l := b.label(x, y, b.elide(parts[i].text, fnt, right-x), fnt, parts[i].clr)
		b.put(l)
		x, bottom = l.Rect.Right(), max(bottom, l.Rect.Bottom())
	}

	return bottom
}

// message puts what the card has to say on the scene with its top at y,
// wrapped to the card and cut after messageLines lines: the overlay's own
// notice, or the Snapshot's sentence. It returns the y under it.
func (b *builder) message(y, left, right float64) float64 {
	text, clr := b.st.card.Detail, b.theme.Faint

	switch {
	case len(b.st.notice) != 0:
		text, clr = b.st.notice, b.theme.Warn
	case len(b.st.card.LogNote) != 0:
		// What came of a "Save to log", for its few seconds.
		text, clr = b.st.card.LogNote, b.theme.Dim
	}

	fnt := kit.Font{Weight: kit.Regular, Size: 10}
	lines := b.wrap(text, fnt, right-left)

	if len(lines) > messageLines {
		rest := lines[messageLines-1]
		for i := messageLines; i < len(lines); i++ {
			rest += " " + lines[i]
		}

		lines = append(lines[:messageLines-1], rest)
	}

	for i := range lines {
		l := b.label(left, y, b.elide(lines[i], fnt, right-left), fnt, clr)
		b.put(l)
		y = l.Rect.Bottom()
	}

	return y
}

// levelRow puts the row the level is typed into on the scene with its top
// at y: the word (not on a narrow card), the field, and the button that
// takes what is in it. It returns the y under the row.
func (b *builder) levelRow(y, left, right float64, narrow bool) float64 {
	x := left

	if !narrow {
		name := b.label(x, 0, "Level", kit.Font{Weight: kit.SemiBold, Size: 10}, b.theme.Dim).Centered(y + levelH/2)
		b.put(name)
		x = name.Rect.Right() + 6
	}

	fnt := kit.Font{Weight: kit.SemiBold, Size: 10}
	useW := b.width(textUse, fnt) + 16

	field := b.st.levelField
	field.Rect = kit.Rect{X: x, Y: y, W: min(56, right-x-4-useW), H: levelH}
	field.ID = idLevel
	field.Font = kit.Font{Weight: kit.Bold, Size: 11}
	b.scene.Fields = append(b.scene.Fields, field)

	b.button(kit.Button{Rect: kit.Rect{X: field.Rect.Right() + 4, Y: y, W: useW, H: levelH}, ID: idLevelSet, Text: textUse,
		Kind: kit.ButtonSecondary, Font: fnt, Radius: 6})

	return y + levelH
}

// tab puts the map log's tab on the scene, standing on the card's top edge
// at y 0 to tabH: "Log · 4 maps", n today's maps.
func (b *builder) tab(w float64, n int) {
	fnt := kit.Font{Weight: kit.ExtraBold, Size: 10}
	room := w - 2*tabInset - 2*tabPad - 1.5*tabIcon
	text := b.elide("Log · "+mapsText(n), fnt, room)

	r := kit.Rect{X: tabInset, W: 2*tabPad + 1.5*tabIcon + b.width(text, fnt), H: tabH}

	b.scene.Panels = append(b.scene.Panels, kit.Panel{Rect: r, Radius: tabRadius, Fill: kit.Alpha(b.theme.Ink, cardInk), Border: b.theme.Line,
		SquareBottom: true, OpenBottom: true})
	b.button(kit.Button{Rect: r, ID: idDrawer, Text: text, Icon: kit.IconChevronUp, Kind: kit.ButtonTab, Font: fnt, IconSize: tabIcon})
}

// drawer puts the map log's drawer on the scene from y 0 down, w wide, and
// returns its height: its heading with the button that shuts it, the
// columns' titles, today's maps newest first (the current one lit), and the
// way to the full log. With limited, it lists only as many maps as leave it
// no taller than room; the rest are in the full log. wide adds the mesos
// column.
func (b *builder) drawer(w, room float64, limited, wide bool) float64 {
	th := b.theme
	left, right := cardPadSide, w-cardPadSide
	panelAt := len(b.scene.Panels)

	y := drawerPadTop
	mid := y + toolH/2

	b.button(kit.Button{Rect: kit.Rect{X: right - toolW, Y: y, W: toolW, H: toolH}, ID: idDrawerClose, Icon: kit.IconChevronDown,
		Kind: kit.ButtonTool, Radius: 6, IconSize: toolIcon})

	// "Save to log", left of the close button, as tall as it.
	saveFont := kit.Font{Weight: kit.SemiBold, Size: 10}
	saveW := b.width(textSaveShort, saveFont) + 14
	saveX := right - toolW - 4 - saveW
	b.button(kit.Button{Rect: kit.Rect{X: saveX, Y: y, W: saveW, H: toolH}, ID: idSaveLog, Text: textSaveShort,
		Kind: kit.ButtonSecondary, Font: saveFont, Radius: 6})

	title := b.label(left, 0, "Map log", kit.Font{Weight: kit.ExtraBold, Size: 11}, th.Text).Centered(mid)
	b.put(title)

	// The few words beside the title: what a "Save to log" just said, or
	// today's maps. Where too little room is left for them they are left
	// out, not cut to nothing.
	subFont := kit.Font{Weight: kit.SemiBold, Size: 10}
	subText, subInk := "today · "+mapsText(len(b.st.drawer)), th.Faint

	if len(b.st.card.LogNote) != 0 {
		subText, subInk = b.st.card.LogNote, th.Dim
	}

	sub := b.label(title.Rect.Right()+6, 0, "", subFont, subInk)

	if room := saveX - 6 - sub.Rect.X; room >= subMinW {
		sub.Text = b.elide(subText, subFont, room)
		sub.Rect.W = b.width(sub.Text, subFont)
		b.put(sub.Centered(mid))
	}

	y += toolH + 4 + drawerGap

	// The columns, from the right: their left edges and widths.
	type column struct {
		x, w float64
	}

	x := right - drawerRowPad
	cols := []column{}
	widths := []float64{colTime, colExp}

	if wide {
		widths = append(widths, colMeso)
	}

	for i := len(widths) - 1; i >= 0; i-- {
		x -= widths[i]
		cols = append([]column{{x: x, w: widths[i]}}, cols...)
		x -= colGap
	}

	mapCol := column{x: left + drawerRowPad, w: x - left - drawerRowPad}

	headFont := kit.Font{Weight: kit.ExtraBold, Size: 9}
	titles := []string{"TIME", "EXP/H", "MESO/H"}
	head := b.label(mapCol.x, y, b.elide("MAP", headFont, mapCol.w), headFont, th.Faint)
	b.put(head)

	for i := range cols {
		l := b.label(0, y, b.elide(titles[i], headFont, cols[i].w), headFont, th.Faint).RightAligned(cols[i].x + cols[i].w)
		b.put(l)
	}

	y = head.Rect.Bottom() + 2 + drawerGap

	cellFont := kit.Font{Weight: kit.SemiBold, Size: 11}
	rowH := 2*drawerRowPad + b.height(cellFont)
	footFont := kit.Font{Weight: kit.Bold, Size: 10}
	footH := b.height(footFont) + 4

	// What is left for the rows once the rest of the drawer has its room.
	fixed := y + 4 + footH + drawerPadBottom
	shown := min(len(b.st.drawer), drawerMost)

	if limited {
		shown = min(shown, max(0, int((room-fixed+drawerGap)/(rowH+drawerGap))))
	}

	rows := b.st.drawer[:shown]
	current := -1

	for i := range b.st.drawer {
		if len(b.st.card.Map) != 0 && b.st.drawer[i].Map == b.st.card.Map {
			current = i

			break
		}
	}

	if len(b.st.drawer) == 0 {
		l := b.label(mapCol.x, y, b.elide(textNoMaps, subFont, right-left-2*drawerRowPad), subFont, th.Faint)
		b.put(l)
		y = l.Rect.Bottom() + drawerGap
	}

	for i := range rows {
		row := &rows[i]
		mid := y + rowH/2

		ink := th.Soft
		if i == current {
			b.scene.Panels = append(b.scene.Panels, kit.Panel{Rect: kit.Rect{X: left, Y: y, W: right - left, H: rowH}, Radius: 5,
				Fill: kit.Alpha(th.Accent, 0.1)})
			ink = th.Text
		}

		b.put(b.label(mapCol.x, 0, b.elide(row.Map, cellFont, mapCol.w), cellFont, ink).Centered(mid))

		cells := []string{row.Time, row.Exp, row.Mesos}
		colors := []color.NRGBA{th.Dim, th.Accent, th.Text}

		for j := range cols {
			fnt := cellFont
			if j == 1 {
				fnt.Weight = kit.ExtraBold
			}

			b.put(b.label(0, 0, b.elide(cells[j], fnt, cols[j].w), fnt, colors[j]).RightAligned(cols[j].x + cols[j].w).Centered(mid))
		}

		y += rowH + drawerGap
	}

	y += 4
	// The link's room round its words is 4 a side, and no less than the
	// room every button keeps once scaled.
	b.button(kit.Button{Rect: kit.Rect{X: left, Y: y, W: b.width(textOpenLog, footFont) + max(8, 9/b.k), H: footH}, ID: idLog, Text: textOpenLog,
		Kind: kit.ButtonLink, Font: footFont, Radius: 4})
	y += footH + drawerPadBottom

	ground := kit.Panel{Rect: kit.Rect{W: w, H: y}, Radius: cardRadius, Fill: kit.Alpha(th.Ink, drawerInk), Border: th.Line,
		SquareBottom: true, OpenBottom: true}
	b.scene.Panels = append(b.scene.Panels[:panelAt], append([]kit.Panel{ground}, b.scene.Panels[panelAt:]...)...)

	return y
}

// pillView lays out the pill that stands in for the card while there is no
// game to dock on: a dot, the status's few words (or the overlay's own
// notice), Pick window and Quit.
func (b *builder) pillView() {
	th := b.theme
	y := pillPadY
	mid := y + pillRowH/2
	x := pillPadLeft

	b.scene.Dots = append(b.scene.Dots, kit.Dot{Center: kit.Point{X: x + pillDotR, Y: mid}, Radius: pillDotR, Color: th.Faint})
	x += 2*pillDotR + pillGap

	text, clr := b.st.card.Status, th.Text
	if len(b.st.notice) != 0 {
		text, clr = b.st.notice, th.Warn
	}

	fnt := kit.Font{Weight: kit.Bold, Size: 11}
	if text = b.elide(text, fnt, pillStatusW); len(text) != 0 {
		l := b.label(x, 0, text, fnt, clr).Centered(mid)
		b.put(l)
		x = l.Rect.Right() + pillGap
	}

	pickFont := kit.Font{Weight: kit.ExtraBold, Size: 11}
	pickW := b.width(textPickWindow, pickFont) + 18
	b.button(kit.Button{Rect: kit.Rect{X: x, Y: y, W: pickW, H: pillRowH}, ID: idPick, Text: textPickWindow, Kind: kit.ButtonPrimary,
		Font: pickFont, Radius: 7})
	x += pickW + pillGap

	b.button(kit.Button{Rect: kit.Rect{X: x, Y: y, W: pillCloseW, H: pillRowH}, ID: idQuit, Icon: kit.IconClose, Kind: kit.ButtonTool,
		Radius: 7, IconSize: 11})
	x += pillCloseW + pillPadRite

	b.scene.W, b.scene.H = x, pillRowH+2*pillPadY
	b.scene.Panels = append([]kit.Panel{{Rect: kit.Rect{W: b.scene.W, H: b.scene.H}, Radius: cardRadius,
		Fill: kit.Alpha(th.Ink, pillInk), Border: th.Line}}, b.scene.Panels...)
}
