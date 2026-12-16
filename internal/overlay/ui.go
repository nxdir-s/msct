package overlay

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
	"github.com/nxdir-s/msct/internal/ports"
)

const (
	// transparencyStep is how much one press of the stepper changes the
	// transparency, in percent.
	transparencyStep int = 5

	// wheelStep is how far one notch of the wheel scrolls a list, in
	// points at Size 100%.
	wheelStep float64 = 24

	// minAreaW and minAreaH are the smallest area that can be selected,
	// in frame pixels: a smaller drag was a slip.
	minAreaW int = 10
	minAreaH int = 5

	// reach is how much of the window must stay on the monitor for a
	// stored position to be used again, in points.
	reach float64 = 40

	// gapDigits is the most digits the pause-after field takes, and
	// levelDigits the most the level field takes.
	gapDigits   int = 4
	levelDigits int = 3
)

// Input is what the user did since the last step: where the cursor is, in
// points from the window's top left corner, whether the left button is
// down, how far the wheel turned, and what was typed. Combos are the keys
// that went down, each with the modifiers held at the time, for choosing a
// hotkey; one that is not a valid hotkey (a plain letter) is there too.
type Input struct {
	Cursor  kit.Point
	Pressed bool
	Wheel   float64
	Chars   []rune
	Keys    []kit.Key
	Combos  []valobj.Hotkey
}

// ui is the overlay without its window: what is shown, and what a click or
// a key does. Every write goes to ports.API and every number comes from it.
// It is used from one goroutine, the game loop's.
type ui struct {
	api    ports.API
	logger *slog.Logger
	fonts  *kit.Fonts
	theme  kit.Theme
	// onMain runs a call that reaches AppKit; the shell sets it to
	// ebiten.RunOnMainThread.
	onMain func(f func())

	st    state
	scene *Scene

	// stale is true when the scene must be laid out again, and redraw
	// when the shell has not yet drawn the scene.
	stale  bool
	redraw bool

	// snap and view are what the API last handed out, to tell when there
	// is something new.
	snap *valobj.Snapshot
	view *valobj.CaptureView

	// version is the settings' version the overlay's copy was read at,
	// and held whether the hotkeys were last held off through the API.
	version uint64
	held    bool

	// entries is the log as it was last read, newest first, logVersion
	// the Journal's version it was read at (logRead is false until it was
	// read once), and open the party rows of its table that are open. now
	// is the clock the table's dates are written by.
	entries    []entity.Entry
	logVersion uint64
	logRead    bool
	open       map[logKey]bool
	now        func() time.Time

	// was is the button's state at the last step, press the ID of the
	// widget it went down on, grab true when it went down on the
	// background (the window is being dragged), and selecting true when
	// it went down on the capture picture.
	was       bool
	press     string
	grab      bool
	selecting bool

	quit bool
}

// newUI returns the ui with the stored settings loaded. Settings that
// cannot be read are the defaults.
func newUI(ctx context.Context, api ports.API, fonts *kit.Fonts, theme kit.Theme, logger *slog.Logger) *ui {
	u := &ui{api: api, logger: logger, fonts: fonts, theme: theme, onMain: func(f func()) { f() }, open: map[logKey]bool{}, now: time.Now}

	u.st.settings = entity.DefaultSettings()

	// A version that cannot be read stays 0.
	version, err := api.SettingsVersion(ctx)
	if err != nil {
		u.logger.WarnContext(ctx, "could not read the settings' version", slog.String("err", err.Error()))
	}

	u.version = version

	stored, err := api.Settings(ctx)
	if err != nil {
		u.complain(ctx, "Could not read your settings; using the usual ones.", err)
	} else if stored != nil {
		u.st.settings = *stored
	}

	if status, err := api.Hotkeys(ctx); err == nil && status != nil {
		u.st.hotkeys = *status
	}

	u.st.gapField = kit.TextField{Max: gapDigits, Digits: true}
	u.st.gapField.SetText(strconv.Itoa(u.st.settings.GapSeconds))
	u.st.levelField = kit.TextField{Max: levelDigits, Digits: true}
	u.st.log.noteField = kit.TextField{Max: noteMax}
	u.st.log.nameField = kit.TextField{Max: nameMax}
	u.st.card = NewCard(nil)

	// Click-through is only ever on with a way back: a hotkey that is on
	// and has its key. Without one it is off at the start.
	if u.st.settings.ClickThrough && len(throughKey(&u.st.settings)) == 0 {
		u.save(ctx, func(s *entity.Settings) { s.ClickThrough = false })
	}

	u.poll(ctx)
	u.layout()

	return u
}

// setDock takes the dock the shell last stepped, and whether the overlay
// shows the pill (no game to dock on). The scene is laid out again only
// when either changed.
func (u *ui) setDock(dock *valobj.Dock, pill bool) {
	if dock == nil {
		dock = &valobj.Dock{}
	}

	if *dock == u.st.dock && pill == u.st.pill {
		return
	}

	through := u.st.clickingThrough()
	u.st.dock, u.st.pill = *dock, pill
	u.stale = true

	if u.st.clickingThrough() && !through && u.st.view != ViewCard {
		u.st.view = ViewCard
	}

	u.layout()
}

// narrow is true while the card is narrow: docked in a strip with room for
// no drawer.
func (u *ui) narrow() bool {
	if u.st.pill {
		return false
	}

	dock := dockCard(&u.st.dock, u.st.settings.UIScale)

	return classOf(dock.W) == classNarrow
}

// complain shows the user what went wrong and logs why.
func (u *ui) complain(ctx context.Context, notice string, err error) {
	u.st.notice = notice
	u.stale = true

	u.logger.WarnContext(ctx, notice, slog.String("err", err.Error()))
}

// did clears the notice after something worked.
func (u *ui) did() {
	if len(u.st.notice) != 0 {
		u.st.notice = ""
	}

	u.stale = true
}

func (u *ui) layout() {
	u.scene = Layout(u.fonts, u.theme, &u.st)
	u.stale = false
	u.redraw = true
}

// takeRedraw reports whether the scene changed since it was last asked.
func (u *ui) takeRedraw() bool {
	out := u.redraw
	u.redraw = false

	return out
}

// Step takes one tick: what the engine published, then what the user did.
// While a hotkey's new keys are waited for, the keys pressed are for it.
func (u *ui) Step(ctx context.Context, in Input) {
	u.poll(ctx)

	if !u.chosen(ctx, in) {
		u.keys(ctx, in)
	}

	u.mouse(ctx, in)
	u.hold(ctx)

	if u.stale {
		u.layout()
	}
}

// hold holds the hotkeys off while a field has the keyboard or a hotkey's
// keys are waited for, so that "!" can be typed and the keys reach the
// overlay, and lets them go again afterwards.
func (u *ui) hold(ctx context.Context) {
	want := u.focused() != nil || len(u.st.choosing) != 0
	if want == u.held {
		return
	}

	if err := u.api.HoldHotkeys(ctx, want); err != nil {
		u.logger.WarnContext(ctx, "could not hold the hotkeys", slog.String("err", err.Error()))

		return
	}

	u.held = want
}

// Idle takes one tick in which the user did nothing that is to count: only
// what the engine published is looked at. A scripted overlay runs on it, so
// that the real mouse and keyboard do not take part in the script.
func (u *ui) Idle(ctx context.Context) {
	u.poll(ctx)
	u.hold(ctx)

	if u.stale {
		u.layout()
	}
}

// poll looks at what the engine last published, at the settings when
// something else stored them (a hotkey), and at what the hotkeys are doing.
// A Snapshot that reads the same as the last one changes nothing.
func (u *ui) poll(ctx context.Context) {
	u.pollSettings(ctx)
	u.pollHotkeys(ctx)

	snap, err := u.api.Snapshot(ctx)
	if err == nil && snap != u.snap {
		u.snap = snap

		if card := NewCard(snap); card != u.st.card {
			if u.st.card.LevelNeeded && !card.LevelNeeded {
				// The level is known now: what was typed has done its
				// work, or is no longer wanted.
				u.st.levelField.Blur()
				u.st.levelField.SetText("")
			}

			u.st.card = card
			u.stale = true
		}
	}

	if (u.st.view == ViewLog || u.st.view == ViewCard) && (!u.logRead || version(u.snap) != u.logVersion) {
		// The log's lines changed: the table, or the card's tab and
		// drawer, read it again.
		u.loadEntries(ctx)
	}

	if u.st.view != ViewCapture || u.selecting {
		// While an area is dragged the picture under it stays put.
		return
	}

	view, err := u.api.LastCapture(ctx)
	if err == nil && view != u.view {
		u.view = view
		u.st.capture = view
		u.stale = true
	}
}

// pollSettings reads the settings again when they were stored since the
// overlay's copy was read: by a hotkey (the log's drawer, click-through) or
// by the overlay itself. A field being typed into keeps its text. The log
// hotkey switches the drawer; a narrow card has no drawer, and there each
// press opens the full log or goes back to the card.
func (u *ui) pollSettings(ctx context.Context) {
	version, err := u.api.SettingsVersion(ctx)
	if err != nil || version == u.version {
		return
	}

	stored, err := u.api.Settings(ctx)
	if err != nil || stored == nil {
		return
	}

	u.version = version
	through := u.st.clickingThrough()
	logged := stored.LogOpen != u.st.settings.LogOpen && u.narrow()
	u.st.settings = *stored

	if logged {
		switch u.st.view {
		case ViewLog:
			u.show(ctx, ViewCard)
		case ViewCard:
			u.show(ctx, ViewLog)
		}
	}

	if !u.st.gapField.Focused() {
		u.st.gapField.SetText(strconv.Itoa(stored.GapSeconds))
	}

	if !stored.HotkeysOn {
		u.st.choosing = ""
	}

	u.stale = true

	if !through && u.st.clickingThrough() {
		u.throughOn(ctx)
	}
}

// pollHotkeys takes what the hotkeys are doing. Click-through whose hotkey
// another application has taken has no way back, and is switched off.
func (u *ui) pollHotkeys(ctx context.Context) {
	status, err := u.api.Hotkeys(ctx)
	if err != nil || status == nil || sameHotkeys(status, &u.st.hotkeys) {
		return
	}

	through := u.st.clickingThrough()
	u.st.hotkeys = *status
	u.stale = true

	if u.st.settings.ClickThrough && status.Supported && status.HasFailed(string(entity.HotkeyClickThrough)) {
		u.save(ctx, func(s *entity.Settings) { s.ClickThrough = false })
		u.st.notice = "Click-through is off: another app has its hotkey. Choose another key under Settings > Hotkeys."

		return
	}

	if !through && u.st.clickingThrough() {
		u.throughOn(ctx)
	}
}

// throughOn is click-through coming on: the overlay takes no clicks now, so
// it goes back to the card, which shows the key that ends it.
func (u *ui) throughOn(ctx context.Context) {
	if u.st.view != ViewCard {
		u.show(ctx, ViewCard)
	}
}

// sameHotkeys is true when two statuses say the same.
func sameHotkeys(x, y *valobj.HotkeyStatus) bool {
	return x.Supported == y.Supported && x.Active == y.Active && x.Held == y.Held && slices.Equal(x.Failed, y.Failed)
}

// show changes what the window shows.
func (u *ui) show(ctx context.Context, view View) {
	u.leave(ctx)
	u.st.choosing = ""

	if u.st.notice == textBadPrice && u.st.view != ViewPrices {
		// It was about the price editor, left before. A price not taken
		// as the editor is left is still said, in the settings.
		u.st.notice = ""
	}

	u.st.view = view
	u.st.selecting, u.st.dragged, u.selecting = false, false, false
	u.st.offset = 0
	u.st.log.said = ""
	u.unpick()

	switch view {
	case ViewCapture:
		u.view = nil
		u.poll(ctx)
	case ViewPick:
		u.loadWindows(ctx)
	case ViewLog:
		u.loadEntries(ctx)
	case ViewPrices:
		u.loadPrices(ctx)
	}
}

func (u *ui) loadWindows(ctx context.Context) {
	windows, err := u.api.Windows(ctx)
	if err != nil {
		u.st.windows = nil
		u.complain(ctx, "Could not list the windows.", err)

		return
	}

	u.st.windows = windows
	u.st.offset = 0
	u.stale = true
}

// save changes the stored settings: the ones of now are read, changed and
// written, so that what the engine side stored in the meantime (the picked
// window, the selected area) is kept.
func (u *ui) save(ctx context.Context, change func(s *entity.Settings)) {
	change(&u.st.settings)
	u.stale = true

	stored, err := u.api.Settings(ctx)
	if err != nil {
		u.complain(ctx, "Could not save your settings.", err)

		return
	}

	change(stored)

	if err := u.api.SaveSettings(ctx, stored); err != nil {
		u.complain(ctx, "Could not save your settings.", err)

		return
	}

	u.st.settings.GameOwner = stored.GameOwner
	u.st.settings.AreaX, u.st.settings.AreaY, u.st.settings.AreaW, u.st.settings.AreaH = stored.AreaX, stored.AreaY, stored.AreaW, stored.AreaH
}

// refresh reads the part of the settings the API writes by itself: the
// picked window and the selected area.
func (u *ui) refresh(ctx context.Context) {
	stored, err := u.api.Settings(ctx)
	if err != nil {
		return
	}

	u.st.settings.GameOwner = stored.GameOwner
	u.st.settings.AreaX, u.st.settings.AreaY, u.st.settings.AreaW, u.st.settings.AreaH = stored.AreaX, stored.AreaY, stored.AreaW, stored.AreaH
}

// commitGap takes the pause-after field's text for the setting. Text that
// is no number puts the old value back; a number out of range is brought
// into it.
func (u *ui) commitGap(ctx context.Context) {
	field := &u.st.gapField
	field.Blur()

	seconds, err := strconv.Atoi(strings.TrimSpace(field.Text()))
	if err != nil {
		field.SetText(strconv.Itoa(u.st.settings.GapSeconds))
		u.stale = true

		return
	}

	seconds = min(entity.MaxGapSeconds, max(entity.MinGapSeconds, seconds))
	field.SetText(strconv.Itoa(seconds))
	u.stale = true

	if seconds != u.st.settings.GapSeconds {
		u.save(ctx, func(s *entity.Settings) { s.GapSeconds = seconds })
	}
}

// field is the text field called id, nil when there is none.
func (u *ui) field(id string) *kit.TextField {
	switch id {
	case idGap:
		return &u.st.gapField
	case idLevel:
		return &u.st.levelField
	case idNote:
		return &u.st.log.noteField
	case idMapName:
		return &u.st.log.nameField
	default:
		if i := u.priceIndex(id); i >= 0 {
			return &u.st.prices[i].field
		}

		return nil
	}
}

// focused is the field that has the keyboard, nil when none has.
func (u *ui) focused() *kit.TextField {
	switch {
	case u.st.gapField.Focused():
		return &u.st.gapField
	case u.st.levelField.Focused():
		return &u.st.levelField
	case u.st.log.noteField.Focused():
		return &u.st.log.noteField
	case u.st.log.nameField.Focused():
		return &u.st.log.nameField
	default:
		if i := u.focusedPrice(); i >= 0 {
			return &u.st.prices[i].field
		}

		return nil
	}
}

// leave takes the keyboard from the field that has it. The pause-after
// field's text is taken for the setting, a price for the potion's price
// and a note is saved; the level field and a map's name keep their text,
// which is only used on Enter or with their buttons.
func (u *ui) leave(ctx context.Context) {
	u.commitGap(ctx)
	u.leavePrices(ctx)
	u.leaveLog(ctx)

	if u.st.levelField.Focused() {
		u.st.levelField.Blur()
		u.stale = true
	}
}

// commitLevel hands the level in the level field to the session. An empty
// field is nothing to hand over. The session answers through its status:
// with the level in use the field goes, and a level it has no EXP table for
// it says.
func (u *ui) commitLevel(ctx context.Context) {
	field := &u.st.levelField
	field.Blur()
	u.stale = true

	level, err := strconv.Atoi(strings.TrimSpace(field.Text()))
	if err != nil || level <= 0 {
		field.SetText("")

		return
	}

	u.call(ctx, "Could not set the level.", u.api.SetLevel(ctx, level))
}

// keys takes what was typed: into the field that has the keyboard, or
// Escape as the way out of a selection or a panel.
func (u *ui) keys(ctx context.Context, in Input) {
	for i := range in.Chars {
		if field := u.focused(); field != nil && field.Type(string(in.Chars[i])) {
			u.stale = true
		}
	}

	for i := range in.Keys {
		if field := u.focused(); field != nil {
			switch field.Key(in.Keys[i]) {
			case kit.FieldCommitted:
				switch field {
				case &u.st.levelField:
					u.commitLevel(ctx)
				case &u.st.log.noteField:
					u.commitNote(ctx)
				case &u.st.log.nameField:
					u.commitRename(ctx)
				default:
					if i := u.priceOf(field); i >= 0 {
						u.commitPrice(ctx, i)
					} else {
						u.commitGap(ctx)
					}
				}
			case kit.FieldCancelled:
				if field == &u.st.log.nameField {
					// Escape in the name: the map keeps the one it has.
					u.st.log.mode = logBrowse
				}

				u.stale = true
			case kit.FieldEdited:
				u.stale = true
			}

			continue
		}

		if in.Keys[i] != kit.KeyEscape {
			continue
		}

		switch {
		case u.st.selecting:
			u.st.selecting, u.st.dragged, u.selecting = false, false, false
			u.stale = true
		case u.st.view == ViewLog && u.st.log.mode != logBrowse:
			// Out of the rename or the question, not out of the log.
			u.st.log.mode = logBrowse
			u.stale = true
		case u.st.view == ViewPrices || u.st.view == ViewHotkeys:
			// The prices and the hotkeys were opened from the settings.
			u.show(ctx, ViewSettings)
		case u.st.view != ViewCard:
			u.show(ctx, ViewCard)
		}
	}
}

// pictureAt is p as a point of the capture picture, in its pixels, kept
// inside it.
func (u *ui) pictureAt(p kit.Point) kit.Point {
	pic := u.scene.Picture
	if pic == nil || pic.Zoom <= 0 {
		return kit.Point{}
	}

	x := min(pic.Rect.W, max(0, p.X-pic.Rect.X)) / pic.Zoom
	y := min(pic.Rect.H, max(0, p.Y-pic.Rect.Y)) / pic.Zoom

	return kit.Point{X: x, Y: y}
}

// mouse takes the cursor and the button: what is under the cursor lights
// up, a press and a release on the same widget is a click, a press on the
// background takes hold of the window, and a drag on the capture picture
// selects an area.
func (u *ui) mouse(ctx context.Context, in Input) {
	began := in.Pressed && !u.was
	ended := !in.Pressed && u.was
	u.was = in.Pressed

	at := u.scene.At(in.Cursor)

	hover := ""
	if at.kind == targetButton || at.kind == targetRow {
		hover = at.ID
	}

	if hover != u.st.hover {
		u.st.hover = hover
		u.stale = true
	}

	if in.Wheel != 0 && u.st.view == ViewPrices {
		u.scrollPrices(ctx, in.Wheel)
	}

	if in.Wheel != 0 && (u.st.view == ViewPick || u.st.view == ViewLog) && len(u.scene.Lists) != 0 {
		// The layout keeps the offset in range.
		most := u.scene.Lists[0].MaxOffset() * 100 / float64(max(1, u.st.settings.UIScale))
		u.st.offset = min(most, max(0, u.st.offset-in.Wheel*wheelStep))
		u.stale = true
	}

	if began {
		u.pressed(ctx, in.Cursor, at)
	}

	if in.Pressed && u.selecting {
		if to := u.pictureAt(in.Cursor); to != u.st.to {
			u.st.to = to
			u.st.dragged = true
			u.stale = true
		}
	}

	if ended {
		u.released(ctx, in.Cursor)
	}
}

// pressed is the button going down at p.
func (u *ui) pressed(ctx context.Context, p kit.Point, at Target) {
	if field := u.focused(); field != nil && (at.kind != targetField || u.field(at.ID) != field) {
		u.leave(ctx)
	}

	switch at.kind {
	case targetButton, targetToggle, targetRow:
		u.press = at.ID
		u.st.down = at.ID
		u.stale = true
	case targetField:
		field := u.field(at.ID)
		if field == nil {
			break
		}

		if !field.Focused() {
			// A field without the keyboard shows its text from the
			// start, and that is the text the click was aimed at.
			field.Focus()
			field.Key(kit.KeyHome)
		}

		// The scene's copy knows where the field is.
		for i := range u.scene.Fields {
			if u.scene.Fields[i].ID == at.ID {
				field.Rect, field.Font = u.scene.Fields[i].Rect, u.scene.Fields[i].Font
				field.Click(u.fonts, p.X)
			}
		}

		u.stale = true
	case targetPicture:
		if !u.st.selecting {
			u.grab = true

			return
		}

		u.selecting = true
		u.st.from = u.pictureAt(p)
		u.st.to = u.st.from
		u.st.dragged = false
		u.stale = true
	default:
		u.grab = true
	}
}

// released is the button coming up at p.
func (u *ui) released(ctx context.Context, p kit.Point) {
	u.grab = false

	if u.selecting {
		u.selecting = false
		u.selected(ctx)

		return
	}

	id := u.press
	u.press = ""

	if len(u.st.down) != 0 {
		u.st.down = ""
		u.stale = true
	}

	if len(id) == 0 || u.scene.At(p).ID != id {
		// Let go somewhere else: not a click.
		return
	}

	u.act(ctx, id)
}

// selected ends a drag on the capture picture: the area becomes the place
// the EXP bar is read from, unless it is too small to have been meant.
func (u *ui) selected(ctx context.Context) {
	view := u.st.capture
	box := kit.Spanning(u.st.from, u.st.to)
	u.st.dragged = false
	u.stale = true

	if view == nil {
		return
	}

	x0, y0 := int(box.X), int(box.Y)
	x1, y1 := int(box.Right()+0.5), int(box.Bottom()+0.5)
	area := view.FrameRect(valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})

	if area.W < minAreaW || area.H < minAreaH {
		u.st.notice = "That box is too small. Drag from one corner of the EXP numbers to the other."

		return
	}

	if err := u.api.SelectArea(ctx, area); err != nil {
		u.complain(ctx, "Could not use that area.", err)

		return
	}

	u.st.selecting = false
	u.refresh(ctx)
	u.did()
}

// scaleStep is the Size one step down (dir -1) or up (dir 1) from now.
func scaleStep(now, dir int) int {
	scales := entity.UIScales()
	at := 0

	for i := range scales {
		if scales[i] <= now {
			at = i
		}
	}

	return scales[min(len(scales)-1, max(0, at+dir))]
}

// act does what the widget called id is for.
func (u *ui) act(ctx context.Context, id string) {
	if action, ok := hotkeyAction(id); ok {
		u.choose(action)

		return
	}

	if rest, ok := strings.CutPrefix(id, rowPrefix); ok {
		row, err := strconv.Atoi(rest)
		if err != nil {
			return
		}

		if u.st.view == ViewLog {
			u.pickLine(ctx, row)

			return
		}

		if row < 0 || row >= len(u.st.windows) {
			return
		}

		u.pick(ctx, u.st.windows[row])

		return
	}

	switch id {
	case idStart:
		u.toggle(ctx)
	case idReset:
		u.call(ctx, "Could not reset.", u.api.Reset(ctx))
	case idSaveLog:
		u.call(ctx, "Could not save to the log.", u.api.SaveLog(ctx))
	case idSettings, idMore:
		u.show(ctx, ViewSettings)
	case idDrawer:
		u.save(ctx, func(s *entity.Settings) { s.LogOpen = true })
	case idDrawerClose:
		u.save(ctx, func(s *entity.Settings) { s.LogOpen = false })
	case idCapture:
		u.show(ctx, ViewCapture)
	case idPick:
		u.show(ctx, ViewPick)
	case idDone:
		if u.st.view == ViewPrices || u.st.view == ViewHotkeys {
			// Back to the settings they were opened from.
			u.show(ctx, ViewSettings)

			return
		}

		u.show(ctx, ViewCard)
	case idQuit:
		u.commitGap(ctx)
		u.quit = true
	case idLevelSet:
		u.commitLevel(ctx)
	case idOpacityUp, idOpacityDown:
		step := transparencyStep
		if id == idOpacityDown {
			step = -transparencyStep
		}

		u.save(ctx, func(s *entity.Settings) {
			s.Opacity = min(entity.MaxOpacity, max(entity.MinOpacity, s.Opacity-step))
		})
	case idScaleUp:
		u.save(ctx, func(s *entity.Settings) { s.UIScale = scaleStep(s.UIScale, 1) })
	case idScaleDown:
		u.save(ctx, func(s *entity.Settings) { s.UIScale = scaleStep(s.UIScale, -1) })
	case idPotions:
		u.save(ctx, func(s *entity.Settings) { s.PotionsOn = !s.PotionsOn })
	case idStars:
		u.save(ctx, func(s *entity.Settings) { s.StarsOn = !s.StarsOn })
	case idPrices:
		u.show(ctx, ViewPrices)
	case idHotkeys:
		u.show(ctx, ViewHotkeys)
	case idHotkeysOn:
		u.st.choosing = ""
		u.save(ctx, func(s *entity.Settings) { s.HotkeysOn = !s.HotkeysOn })

		if !u.st.settings.HotkeysOn && u.st.settings.ClickThrough {
			// No hotkey, no way back.
			u.save(ctx, func(s *entity.Settings) { s.ClickThrough = false })
		}
	case idClickThrough:
		u.save(ctx, func(s *entity.Settings) { s.ClickThrough = !s.ClickThrough })

		if u.st.clickingThrough() {
			u.throughOn(ctx)
		}
	case idData:
		var err error

		u.onMain(func() { err = u.api.OpenDataFolder(ctx) })
		u.call(ctx, "Could not open the data folder.", err)
	case idSelect:
		u.st.selecting, u.st.dragged = true, false
		u.did()
	case idCancelSelect:
		u.st.selecting, u.st.dragged = false, false
		u.did()
	case idFollow:
		u.call(ctx, "Could not go back to following the game.", u.api.SelectArea(ctx, valobj.Rect{}))
		u.refresh(ctx)
	case idRefresh:
		u.loadWindows(ctx)
	case idAuto:
		u.pick(ctx, entity.Window{})
	case idLog:
		u.show(ctx, ViewLog)
	case idNoReset:
		u.call(ctx, "Could not switch No Reset.", u.api.SetNoReset(ctx, !u.st.card.NoReset))
	case idLogRun:
		u.call(ctx, "Could not switch the logging of this run.", u.api.SetLogRun(ctx, !u.st.card.LogRun))
	case idNoteSave:
		u.commitNote(ctx)
	case idCopy:
		u.copyLine(ctx)
	case idRename:
		u.startRename()
	case idRenameOK:
		u.commitRename(ctx)
	case idDelete:
		u.st.log.mode, u.st.log.said = logDelete, ""
		u.stale = true
	case idDeleteOK:
		u.deleteLines(ctx)
	case idCancel:
		u.st.log.mode = logBrowse
		u.stale = true
	}
}

// call shows notice when err is one, and clears the last notice when it is
// not.
func (u *ui) call(ctx context.Context, notice string, err error) {
	if err != nil {
		u.complain(ctx, notice, err)

		return
	}

	u.did()
}

// toggle is the start button: Pause while the session runs, Start or
// Resume while it does not.
func (u *ui) toggle(ctx context.Context) {
	if u.st.card.Button == textPause {
		u.call(ctx, "Could not pause.", u.api.Pause(ctx))

		return
	}

	u.call(ctx, "Could not start.", u.api.Start(ctx))
}

// pick takes window for the game (the zero Window: whatever the usual rule
// finds) and goes back to the card.
func (u *ui) pick(ctx context.Context, window entity.Window) {
	if err := u.api.PickWindow(ctx, window); err != nil {
		u.complain(ctx, "Could not take that window.", err)

		return
	}

	u.refresh(ctx)
	u.did()
	u.show(ctx, ViewCard)
}

// place is where the pill goes: the stored spot, when at least a corner of
// it would be on the main display, of the given size, in global points. It
// is false when it should go to its default spot.
func (u *ui) place(monitorW, monitorH float64) (kit.Point, bool) {
	s := &u.st.settings
	if !s.Placed {
		return kit.Point{}, false
	}

	x, y := float64(s.X), float64(s.Y)
	if x+u.scene.W < reach || x > monitorW-reach || y < 0 || y > monitorH-reach {
		return kit.Point{}, false
	}

	return kit.Point{X: x, Y: y}, true
}

// moved stores the pill's spot, when it is not the stored one. The card
// docks on the game and is never stored.
func (u *ui) moved(ctx context.Context, x, y int) {
	s := &u.st.settings
	if s.Placed && s.X == x && s.Y == y {
		return
	}

	if x < -entity.MaxCoordinate || x > entity.MaxCoordinate || y < -entity.MaxCoordinate || y > entity.MaxCoordinate {
		return
	}

	u.save(ctx, func(s *entity.Settings) { s.X, s.Y, s.Placed = x, y, true })
}

// closing is the last thing before the window goes: what is in the field
// is taken, and the pill's spot stored when known says the pill shows.
func (u *ui) closing(ctx context.Context, x, y int, known bool) {
	// The window may be closing because ctx was cancelled; what is left
	// to store is stored all the same.
	ctx = context.WithoutCancel(ctx)

	u.commitGap(ctx)
	u.leavePrices(ctx)
	u.leaveLog(ctx)

	if known {
		u.moved(ctx, x, y)
	}
}
