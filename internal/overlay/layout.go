package overlay

import (
	"image/color"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// The panels' sizes, in points at Size 100%. The docked card's are in card.go.
const (
	// side is the room between a panel's edge and what is in it.
	side float64 = 16

	// panelW is the width of the settings and the window list, and inner
	// the width inside their sides.
	panelW float64 = 360
	inner  float64 = panelW - 2*side

	// headH is the height of a panel's heading.
	headH float64 = 54

	// panelRadius is the radius of a panel's corners.
	panelRadius float64 = 16

	// captureW is the width of the capture viewer.
	captureW float64 = 640
	// captureMaxH is the most room the capture picture takes.
	captureMaxH float64 = 320
	// captureZoom is the most a capture is blown up.
	captureZoom float64 = 4
	// mesosMaxH is the most room the picture round the mesos box takes.
	mesosMaxH float64 = 96

	listRowH  float64 = 36
	listRows  float64 = 6
	settingsH float64 = 44
	lineH     float64 = 15

	// logW is the width of the log panel, logRowH the height of one row
	// of its table and logRows how many rows it shows before it scrolls.
	logW    float64 = 680
	logRowH float64 = 28
	logRows float64 = 8
)

// The IDs of what can be clicked.
const (
	idStart        string = "start"
	idReset        string = "reset"
	idSettings     string = "settings"
	idMore         string = "more"
	idQuit         string = "quit"
	idCapture      string = "capture"
	idPick         string = "pick"
	idDone         string = "done"
	idOpacityDown  string = "transparency-"
	idOpacityUp    string = "transparency+"
	idScaleDown    string = "size-"
	idScaleUp      string = "size+"
	idGap          string = "gap"
	idLevel        string = "level"
	idLevelSet     string = "level-set"
	idData         string = "data"
	idSelect       string = "select"
	idCancelSelect string = "cancel-select"
	idFollow       string = "follow"
	idRefresh      string = "refresh"
	idAuto         string = "auto"
	idWindows      string = "windows"
	idLog          string = "log"
	idDrawer       string = "drawer"
	idDrawerClose  string = "drawer-close"
	idSaveLog      string = "save-log"
	idLogRun       string = "log-run"
	idNoReset      string = "no-reset"
	idEntries      string = "entries"
	idNote         string = "note"
	idNoteSave     string = "note-save"
	idCopy         string = "copy"
	idRename       string = "rename"
	idMapName      string = "map-name"
	idRenameOK     string = "rename-ok"
	idDelete       string = "delete"
	idDeleteOK     string = "delete-ok"
	idCancel       string = "cancel"
	idPotions      string = "potions"
	idPrices       string = "prices"
	idStars        string = "stars"
)

// The words of the capture viewer.
const (
	textBoxes     string = "Boxes show where each digit was found."
	textWhole     string = "This is the whole game window: the EXP numbers were not found in it. Select area lets you show where they are."
	textNoCapture string = "Nothing has been read from the game yet. Make sure MapleStory is open and its EXP bar is showing."
	textDragHint  string = "Drag a box around the EXP numbers (Esc to cancel)"
	textUsingArea string = "Using your selected area. Click Follow game to go back to finding it automatically."
	textPickHint  string = "Click the window the game is in. msct reads that window from now on."
	textNoWindows string = "No windows to pick from. Open the game and press Refresh."
)

// state is everything a layout shows.
type state struct {
	view     View
	card     Card
	settings entity.Settings

	// dock is where the overlay docks on the game, as the shell last
	// stepped it, and pill true while there is no game to dock on: the
	// card is then the pill. The zero dock is none yet: the card is laid
	// out at its regular width with no room to keep to.
	dock valobj.Dock
	pill bool

	// drawer is today's maps for the log's drawer, newest first.
	drawer []drawerRow

	// capture is the last capture, selecting true while an area is being
	// chosen on it, and from and to the two corners of the drag, in the
	// picture's pixels (dragged false while there is no drag).
	capture   *valobj.CaptureView
	selecting bool
	dragged   bool
	from      kit.Point
	to        kit.Point

	// windows is the list to pick from and offset how far it is
	// scrolled, in points at Size 100%.
	windows []entity.Window
	offset  float64

	// gapField is the pause-after field, and levelField the one the
	// level is typed into when the card asks for it.
	gapField   kit.TextField
	levelField kit.TextField

	// log is what the log panel shows.
	log logState

	// prices are the rows of the price editor, with the field of each.
	// The editor scrolls by offset too.
	prices []priceRow

	// hotkeys is what the hotkeys are doing, as the API last said, and
	// choosing the action whose new keys are waited for, empty while
	// none is.
	hotkeys  valobj.HotkeyStatus
	choosing entity.HotkeyAction
	// optionKey is what the Option modifier is called on screen ("Alt"
	// on Windows); empty is DefaultOptionKey.
	optionKey string

	// notice is something of the overlay's own to say, such as a
	// setting that could not be saved.
	notice string

	// hover and down are the IDs of the widget under the cursor and of
	// the one being held.
	hover string
	down  string
}

// builder lays a scene out at one Size. Text is measured at the size it
// will really be drawn at, because small text stops shrinking at
// kit.MinTextSize while everything around it goes on.
type builder struct {
	fonts *kit.Fonts
	theme kit.Theme
	// k is the Size the scene is laid out at: 1 at 100%.
	k     float64
	st    *state
	scene *Scene
}

// Layout builds the scene for st: a panel at the Size setting, or the
// card docked on the game (card.go), or the pill while there is no game.
func Layout(fonts *kit.Fonts, theme kit.Theme, st *state) *Scene {
	b := &builder{fonts: fonts, theme: theme, k: sizeOf(st.settings.UIScale), st: st, scene: &Scene{}}

	switch st.view {
	case ViewSettings:
		b.settingsPanel()
	case ViewCapture:
		b.capturePanel()
	case ViewPick:
		b.pickPanel()
	case ViewLog:
		b.logPanel()
	case ViewPrices:
		b.pricesPanel()
	case ViewHotkeys:
		b.hotkeysPanel()
	default:
		if st.pill {
			b.pillView()
		} else {
			dock := dockCard(&st.dock, st.settings.UIScale)
			b.k = dock.K
			b.card(&dock)
		}

		return b.scene.scaled(fonts, b.k)
	}

	b.ground()

	return b.scene.scaled(fonts, b.k)
}

// ground puts a panel's rounded ground under everything on it. The window
// itself is see-through: only what the scene fills shows.
func (b *builder) ground() {
	ground := kit.Panel{Rect: kit.Rect{W: b.scene.W, H: b.scene.H}, Radius: panelRadius, Fill: b.theme.Ink, Border: b.theme.Line}
	b.scene.Panels = append([]kit.Panel{ground}, b.scene.Panels...)
}

func (b *builder) width(text string, fnt kit.Font) float64 {
	return b.fonts.Width(fnt.Scaled(b.k), text) / b.k
}

func (b *builder) height(fnt kit.Font) float64 {
	return b.fonts.Height(fnt.Scaled(b.k)) / b.k
}

func (b *builder) capHeight(fnt kit.Font) float64 {
	return b.fonts.CapHeight(fnt.Scaled(b.k)) / b.k
}

func (b *builder) ascent(fnt kit.Font) float64 {
	return b.fonts.Ascent(fnt.Scaled(b.k)) / b.k
}

func (b *builder) elide(text string, fnt kit.Font, width float64) string {
	return b.fonts.Elide(fnt.Scaled(b.k), text, width*b.k)
}

func (b *builder) wrap(text string, fnt kit.Font, width float64) []string {
	return b.fonts.Wrap(fnt.Scaled(b.k), text, width*b.k)
}

// label is a line of text with its top left corner at (x, y). It is not on
// the scene until put there.
func (b *builder) label(x, y float64, text string, fnt kit.Font, clr color.NRGBA) kit.Label {
	return kit.Label{Rect: kit.Rect{X: x, Y: y, W: b.width(text, fnt), H: b.height(fnt)}, Text: text, Font: fnt, Color: clr}
}

// number is a tight label standing on the baseline y.
func (b *builder) number(x, baseline float64, text string, fnt kit.Font, clr color.NRGBA) kit.Label {
	h := b.capHeight(fnt)

	return kit.Label{Rect: kit.Rect{X: x, Y: baseline - h, W: b.width(text, fnt), H: h}, Text: text, Font: fnt, Color: clr, Tight: true}
}

// based is l moved so that its baseline is at y.
func (b *builder) based(l kit.Label, y float64) kit.Label {
	if l.Tight {
		l.Rect.Y = y - l.Rect.H

		return l
	}

	l.Rect.Y = y - b.ascent(l.Font)

	return l
}

func (b *builder) put(l kit.Label) {
	if len(l.Text) != 0 {
		b.scene.Labels = append(b.scene.Labels, l)
	}
}

func (b *builder) panel(r kit.Rect, radius float64) {
	b.scene.Panels = append(b.scene.Panels, kit.Panel{Rect: r, Radius: radius, Fill: b.theme.Surface, Border: b.theme.Line})
}

func (b *builder) hairline(x0, y0, x1, y1 float64) {
	b.scene.Lines = append(b.scene.Lines, kit.Line{From: kit.Point{X: x0, Y: y0}, To: kit.Point{X: x1, Y: y1}, Width: 1, Color: b.theme.Line})
}

// button puts a button on the scene, lit when the cursor is on it.
func (b *builder) button(btn kit.Button) {
	btn.Hover = b.st.hover == btn.ID
	btn.Down = b.st.down == btn.ID
	b.scene.Buttons = append(b.scene.Buttons, btn)
}

// textButton is a button as wide as its text needs, with its top left
// corner at (x, y). It returns the button's width.
func (b *builder) textButton(x, y, h float64, id, text string, kind kit.ButtonKind) float64 {
	fnt := kit.Font{Weight: kit.SemiBold, Size: 11.5}
	w := b.width(text, fnt) + 22

	b.button(kit.Button{Rect: kit.Rect{X: x, Y: y, W: w, H: h}, ID: id, Text: text, Kind: kind, Font: fnt, Radius: h / 3})

	return w
}

// stateColor is the status dot's colour.
func (b *builder) stateColor() color.NRGBA {
	switch b.st.card.State {
	case valobj.StateReady:
		return b.theme.Ready
	case valobj.StateTracking:
		return b.theme.Good
	case valobj.StatePaused:
		return b.theme.Warn
	case valobj.StateAlert:
		return b.theme.Bad
	default:
		return b.theme.Waiting
	}
}

// paragraph puts text on the scene, wrapped to width, and returns the y
// under its last line.
func (b *builder) paragraph(x, y, width float64, text string, clr color.NRGBA) float64 {
	fnt := kit.Font{Weight: kit.Regular, Size: 11}
	lines := b.wrap(text, fnt, width)
	step := max(lineH, b.height(fnt))

	for i := range lines {
		b.put(b.label(x, y, b.elide(lines[i], fnt, width), fnt, clr))
		y += step
	}

	return y
}
