// Command shot takes a picture of every view of the overlay, without the
// game. It is a development tool: after a change to a layout or to how
// something is drawn, run it and look at the pictures.
//
//	GOOS=darwin go run ./tools/shot [-out ./frames/shots] [-settle 40] [-offscreen]
//
// It runs the real overlay (internal/overlay) over a fake ports.API that a
// script fills with fixed Snapshots and a made-up game to dock on: the card
// in the game's strip at every width it is drawn at (narrow, regular, wide,
// lifted over the interface of a game too narrow for a strip), tracking,
// paused, with mesos and potions, an alert, the level asked for; the map
// log's drawer over a made-up log of today; click-through; the pill and
// the window list while there is no game; every panel lifted onto the
// game's interface, also at Size 200% on a 1280 x 720 game, and in the log
// a party row and then a line of its own selected, to show their potion
// counts, and a line that counted throwing stars; the row of the last five minutes not known yet, falling and
// steady; "Save to log" in the drawer and the full log, and the note a save
// leaves. The script
// clicks through the views the way a user would, from inside the overlay
// (no input is sent to the system), and after each step takes a picture of
// msct's own window through the capture adapter and writes it as a PNG.
// When the script ends the window closes and the tool exits. Every step
// waits -settle ticks: the overlay waits 300 ms for a game that moved
// before it docks on it again.
//
// It needs a login session with a display, and the Screen Recording
// permission for the terminal it runs in, as tools/capture does.
//
// The window server stops showing a window nobody can see: with the
// display asleep, or another application in full screen, every picture of
// the window is the one from before. -offscreen is for then: each picture
// is painted by the overlay itself on a picture of its own
// (overlay.Director.Picture), the same scene through the same painter, and
// put where the overlay put its window on a made-up picture of the game
// (stage.go): the game's world, its interface left of the strip and the
// line along its top. Nothing is captured, so it needs no permission.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/nxdir-s/msct/assets"
	"github.com/nxdir-s/msct/internal/adapters/appkit"
	"github.com/nxdir-s/msct/internal/adapters/quartz"
	"github.com/nxdir-s/msct/internal/adapters/screencapturekit"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay"
	"github.com/nxdir-s/msct/internal/overlay/kit"
	"github.com/nxdir-s/msct/internal/ports"
	"github.com/nxdir-s/msct/tools/internal/frames"
)

// most is how long the whole run may take.
const most time.Duration = 3 * time.Minute

// ErrNoOwnWindow is the tool not finding its own window in the window list.
type ErrNoOwnWindow struct{}

func (e *ErrNoOwnWindow) Error() string {
	return "msct's own window is not in the window list"
}

// ErrNoWidget is a scene asking for a click on something that is not on
// screen.
type ErrNoWidget struct {
	Scene string
	ID    string
}

func (e *ErrNoWidget) Error() string {
	return "scene " + e.Scene + ": nothing called '" + e.ID + "' to click"
}

// ErrAsset is an embedded asset that could not be read.
type ErrAsset struct {
	Name string
	Err  error
}

func (e *ErrAsset) Error() string {
	return "asset " + e.Name + ": " + e.Err.Error()
}

func (e *ErrAsset) Unwrap() error {
	return e.Err
}

// scene is one picture: its name, and what puts the overlay in the state
// to take it in, starting from the scene before it.
type scene struct {
	name string
	set  func(api *fakeAPI, d *overlay.Director) string
}

// clicks clicks each of ids in turn. It returns the first that was not on
// screen, or "".
func clicks(d *overlay.Director, ids ...string) string {
	for i := range ids {
		if !d.Click(ids[i]) {
			return ids[i]
		}
	}

	return ""
}

// scenes is the script: the card at every width the game's strip gives
// it, with the Snapshots that matter to it, its drawer, click-through, the
// pill, and every panel lifted onto the game's interface.
func scenes() []scene {
	show := func(snap func() *valobj.Snapshot, ids ...string) func(api *fakeAPI, d *overlay.Director) string {
		return func(api *fakeAPI, d *overlay.Director) string {
			if snap != nil {
				api.snap = snap()
			}

			return clicks(d, ids...)
		}
	}

	// on puts the game somewhere else first.
	on := func(dock valobj.Dock, snap func() *valobj.Snapshot, ids ...string) func(api *fakeAPI, d *overlay.Director) string {
		return func(api *fakeAPI, d *overlay.Director) string {
			api.setDock(dock)

			return show(snap, ids...)(api, d)
		}
	}

	// stored is a change to the settings made elsewhere (a hotkey).
	stored := func(edit func(s *entity.Settings), ids ...string) func(api *fakeAPI, d *overlay.Director) string {
		return func(api *fakeAPI, d *overlay.Director) string {
			api.change(edit)

			return clicks(d, ids...)
		}
	}

	regular, narrow, wider, wide := stripDock(283), stripDock(112), stripDock(372), stripDock(560)

	return []scene{
		{"01-regular-hunting", on(regular, hunting)},
		{"02-regular-potions-net", show(partyOf4)},
		{"03-regular-net-loss", show(losing)},
		{"04-regular-paused", show(pausedHunting)},
		{"05-regular-mesos-not-read", show(tracking)},
		{"06-regular-level-up", show(levelUp)},
		{"07-regular-unknown-values", show(unknown)},
		{"08-regular-alert", show(alert)},
		{"09-regular-level-needed", show(levelNeeded)},
		{"10-regular-level-typing", func(_ *fakeAPI, d *overlay.Director) string {
			if id := clicks(d, "level"); len(id) != 0 {
				return id
			}

			d.Type("58")

			return ""
		}},
		{"11-regular-level-typed", func(api *fakeAPI, d *overlay.Director) string {
			d.Key(kit.KeyEnter)
			api.snap = levelTyped()

			return ""
		}},
		{"12-regular-long-map-name", show(longMap)},
		{"13-narrow-hunting", on(narrow, hunting)},
		{"14-narrow-paused", show(pausedHunting)},
		{"15-narrow-alert", show(alert)},
		{"16-narrow-level-needed", show(levelNeeded)},
		{"17-wider-potions-net", on(wider, partyOf4)},
		{"18-wide-potions-net", on(wide, partyOf4)},
		// The map log's drawer, over today's maps (made up).
		{"19-regular-drawer", func(api *fakeAPI, d *overlay.Director) string {
			api.setDock(regular)
			api.snap = hunting()
			api.entries = todayEntries()
			api.wrote()

			return clicks(d, "drawer")
		}},
		{"20-wide-drawer", on(wide, nil)},
		{"21-short-game-drawer", on(gameDock(942, 360, 360.0/768), nil)},
		{"22-regular-drawer-closed", on(regular, nil, "drawer-close")},
		// The log hotkey on a narrow card, which has no drawer, opens the
		// full log, and goes back to the card.
		{"23-narrow-no-tab", on(narrow, nil)},
		{"24-narrow-log-hotkey", stored(func(s *entity.Settings) { s.LogOpen = !s.LogOpen })},
		{"25-narrow-log-hotkey-again", stored(func(s *entity.Settings) { s.LogOpen = !s.LogOpen })},
		// Click-through: no buttons, the key that ends it.
		{"26-narrow-click-through", show(nil, "more", "click-through")},
		{"27-regular-click-through", on(regular, nil)},
		{"28-wide-click-through", on(wide, nil)},
		// No game: the pill, and the window list opened from it.
		{"29-pill", func(api *fakeAPI, _ *overlay.Director) string {
			api.change(func(s *entity.Settings) { s.ClickThrough = false })
			api.setDock(valobj.Dock{})
			api.snap = missing()

			return ""
		}},
		{"30-pill-pick-window", func(api *fakeAPI, d *overlay.Director) string {
			api.windows = someWindows()

			return clicks(d, "pick")
		}},
		// The panels, lifted onto the interface's top line.
		{"31-back-on-the-game", func(api *fakeAPI, d *overlay.Director) string {
			home(d)
			api.setDock(regular)
			api.snap = hunting()

			return ""
		}},
		{"32-settings-lifted-open", show(nil, "settings")},
		{"33-log-lifted", show(nil, "log")},
		{"34-log-party-row-open", show(nil, "row:1")},
		// A line of its own selected: its own items used under its buttons
		// (potions, pet food and a return scroll).
		{"35-log-solo-line-potions", show(nil, "row:0")},
		// A line that counted throwing stars: how many were thrown, under
		// its potions (none here). The party row is still open from 34, so
		// the solo line under it is the sixth row.
		{"36-log-line-stars", show(nil, "row:5")},
		{"37-capture-lifted", func(api *fakeAPI, d *overlay.Director) string {
			home(d)
			api.capture = cropCapture()

			return clicks(d, "settings", "capture")
		}},
		{"38-hotkeys-lifted", func(_ *fakeAPI, d *overlay.Director) string {
			home(d)

			return clicks(d, "settings", "hotkeys")
		}},
		{"39-prices-lifted", func(_ *fakeAPI, d *overlay.Director) string {
			home(d)

			return clicks(d, "settings", "prices")
		}},
		{"40-pick-lifted", func(_ *fakeAPI, d *overlay.Director) string {
			home(d)

			return clicks(d, "settings", "pick")
		}},
		// A 1280 x 720 game at Size 200%: the settings are taller than the
		// room over the interface and keep to the game's top; the card is
		// shrunk to fit the strip.
		{"41-settings-1280x720-size-200", func(api *fakeAPI, d *overlay.Director) string {
			home(d)
			api.setDock(gameDock(1280, 720, 720.0/768))

			// Clicked before the Size changes, or the click would land
			// where the button was.
			if id := clicks(d, "settings"); len(id) != 0 {
				return id
			}

			api.change(func(s *entity.Settings) { s.UIScale = 200 })

			return ""
		}},
		{"42-card-1280x720-size-200", func(_ *fakeAPI, d *overlay.Director) string {
			home(d)

			return ""
		}},
		{"43-card-size-60", func(api *fakeAPI, _ *overlay.Director) string {
			api.setDock(regular)
			api.change(func(s *entity.Settings) { s.UIScale = 60 })

			return ""
		}},
		// A game too narrow for a strip: the card lifted over the
		// interface, with its drawer, and a panel.
		{"44-lifted-card-800x600", func(api *fakeAPI, _ *overlay.Director) string {
			api.setDock(gameDock(800, 600, 1))
			api.change(func(s *entity.Settings) { s.UIScale = 100 })

			return ""
		}},
		{"45-lifted-drawer-800x600", show(nil, "drawer")},
		{"46-lifted-settings-800x600", show(nil, "drawer-close", "settings")},
		// The row of the last five minutes: not known yet while the
		// session rate is, falling, steady; and left off a narrow card at
		// Size 200% on a short game.
		{"47-regular-recent-not-known", func(api *fakeAPI, d *overlay.Director) string {
			home(d)
			api.setDock(regular)
			api.snap = recentUnknown()

			return ""
		}},
		{"48-regular-recent-falling", show(recentFalling)},
		{"49-regular-recent-steady", show(recentSteady)},
		{"50-wide-recent-falling", on(wide, recentFalling)},
		{"51-narrow-size-200-short-game", func(api *fakeAPI, _ *overlay.Director) string {
			api.setDock(gameDock(942, 360, 360.0/768))
			api.snap = hunting()
			api.change(func(s *entity.Settings) { s.UIScale = 200 })

			return ""
		}},
		// "Save to log": the drawer's button on the narrowest card that
		// has a drawer (170 points) and on the usual one, the note of a
		// save in the drawer's heading, on the card, while tracking, and
		// in the full log a narrow card opens.
		{"52-narrowest-regular-card", func(api *fakeAPI, d *overlay.Director) string {
			home(d)
			api.setDock(stripDock(190))
			api.snap = hunting()
			api.change(func(s *entity.Settings) { s.UIScale = 100 })

			return ""
		}},
		{"53-narrowest-regular-drawer-save", show(nil, "drawer")},
		{"54-narrowest-regular-drawer-save-note", show(savedToLog)},
		{"55-regular-drawer-save-note", on(regular, savedToLog)},
		{"56-regular-card-save-note", show(nil, "drawer-close")},
		{"57-regular-card-tracking-save-refused", show(saveRefused)},
		{"58-narrow-log-save", func(api *fakeAPI, _ *overlay.Director) string {
			api.setDock(narrow)
			api.snap = hunting()

			return ""
		}},
		{"59-narrow-log-save-opened", stored(func(s *entity.Settings) { s.LogOpen = true })},
		{"60-narrow-log-save-note", show(savedToLog)},
	}
}

// home leaves whatever panel is open for the card.
func home(d *overlay.Director) {
	for range 3 {
		d.Key(kit.KeyEscape)
	}
}

// recorder is the overlay's window, noting where it was last put, so that
// a picture painted off screen can be put there on the made-up game.
type recorder struct {
	ports.OverlayWindow

	mu     sync.Mutex
	at     valobj.PointF
	placed bool
}

func (r *recorder) Place(topLeft valobj.PointF) error {
	r.mu.Lock()
	r.at, r.placed = topLeft, true
	r.mu.Unlock()

	return r.OverlayWindow.Place(topLeft)
}

// last is where the window was last put, in global points.
func (r *recorder) last() (valobj.PointF, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.at, r.placed
}

func main() {
	out := flag.String("out", filepath.Join("frames", "shots"), "folder the pictures are written to")
	settle := flag.Int("settle", 40, "ticks to wait after each step before its picture is taken (the overlay waits 300 ms for a game that moved)")
	offscreen := flag.Bool("offscreen", false, "paint each picture in the overlay itself instead of capturing its window")
	flag.Parse()

	if err := run(*out, *settle, *offscreen); err != nil {
		fmt.Fprintln(os.Stderr, "shot: "+err.Error())
		os.Exit(1)
	}
}

// loadFonts reads the overlay's typeface from the embedded assets.
func loadFonts() (*kit.Fonts, error) {
	names := [4]string{"fonts/Manrope.ttf", "fonts/ManropeSemiBold.ttf", "fonts/ManropeBold.ttf", "fonts/ManropeExtraBold.ttf"}

	var files [4][]byte

	for i := range names {
		data, err := assets.FS.ReadFile(names[i])
		if err != nil {
			return nil, &ErrAsset{Name: names[i], Err: err}
		}

		files[i] = data
	}

	return kit.NewFonts(kit.Typeface{Regular: files[0], SemiBold: files[1], Bold: files[2], ExtraBold: files[3]})
}

// potionItems is what the price editor lists: the items of the shipped
// potion table whose uses are counted, as the real API hands them out.
func potionItems() ([]entity.PotionItem, error) {
	data, err := assets.FS.ReadFile("potion_table.json")
	if err != nil {
		return nil, &ErrAsset{Name: "potion_table.json", Err: err}
	}

	table, err := entity.ParsePotionTable(data)
	if err != nil {
		return nil, err
	}

	return table.Counted(), nil
}

// shooter takes pictures of msct's own window.
type shooter struct {
	windows ports.Windows
	capture ports.Capture
	dir     string
}

// ownWindow is the overlay's window: the largest one this process owns.
func (s *shooter) ownWindow(ctx context.Context) (*entity.Window, error) {
	all, err := s.windows.List(ctx)
	if err != nil {
		return nil, err
	}

	var own *entity.Window

	pid := int32(os.Getpid())

	for i := range all {
		w := &all[i]
		if w.PID != pid || !w.OnScreen {
			continue
		}

		if own == nil || w.Width*w.Height > own.Width*own.Height {
			own = w
		}
	}

	if own == nil {
		return nil, &ErrNoOwnWindow{}
	}

	return own, nil
}

// shoot writes a picture of the window as name.png and says what it wrote.
func (s *shooter) shoot(ctx context.Context, name string) error {
	own, err := s.ownWindow(ctx)
	if err != nil {
		return err
	}

	frame, err := s.capture.Window(ctx, own.ID)
	if err != nil {
		return err
	}

	path := filepath.Join(s.dir, name+".png")
	if err := frames.SavePNG(path, frame); err != nil {
		return err
	}

	fmt.Println(path + "  " + strconv.Itoa(frame.Width) + "x" + strconv.Itoa(frame.Height) +
		"  window " + strconv.Itoa(int(own.Width)) + "x" + strconv.Itoa(int(own.Height)) + " pt")

	return nil
}

// ErrNoPicture is the overlay giving no picture of itself.
type ErrNoPicture struct {
	Scene string
}

func (e *ErrNoPicture) Error() string {
	return "the overlay painted no picture of '" + e.Scene + "'"
}

// paint writes the overlay's own picture of what it shows, put where the
// overlay put its window on a made-up picture of the game (or on a plain
// desktop while there is no game).
func (s *shooter) paint(d *overlay.Director, name string, api *fakeAPI, window *recorder) error {
	frame := d.Picture()
	if frame == nil {
		return &ErrNoPicture{Scene: name}
	}

	at, _ := window.last()
	frame = staged(frame, at, api.dock.Load())

	path := filepath.Join(s.dir, name+".png")
	if err := frames.SavePNG(path, frame); err != nil {
		return err
	}

	fmt.Println(path + "  " + strconv.Itoa(frame.Width) + "x" + strconv.Itoa(frame.Height) + "  painted off screen")

	return nil
}

func run(dir string, settle int, offscreen bool) (err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return &frames.ErrWrite{Path: dir, Err: err}
	}

	fonts, err := loadFonts()
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	captureAdapter := screencapturekit.NewAdapter(logger)

	// A close that fails is the error when nothing else failed. When
	// something did, it goes to standard error as the tool's errors do:
	// the logger here says nothing.
	defer func() {
		closeErr := captureAdapter.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			err = closeErr

			return
		}

		fmt.Fprintln(os.Stderr, "shot: "+closeErr.Error())
	}()

	items, err := potionItems()
	if err != nil {
		return err
	}

	shots := &shooter{windows: quartz.NewAdapter(logger), capture: captureAdapter, dir: dir}
	api := newFakeAPI(items)
	window := &recorder{OverlayWindow: appkit.NewAdapter(logger)}
	script := scenes()

	// The script is called each time the window has shown the last step:
	// it takes that step's picture, then sets the next one up.
	at := 0

	var failed error

	step := func(ctx context.Context, d *overlay.Director) bool {
		if at > 0 {
			var err error

			if offscreen {
				err = shots.paint(d, script[at-1].name, api, window)
			} else {
				err = shots.shoot(ctx, script[at-1].name)
			}

			if err != nil {
				failed = err

				return false
			}
		}

		if at >= len(script) {
			return false
		}

		if id := script[at].set(api, d); len(id) != 0 {
			failed = &ErrNoWidget{Scene: script[at].name, ID: id}

			return false
		}

		at++

		return true
	}

	ctx, cancel := context.WithTimeout(context.Background(), most)
	defer cancel()

	err = overlay.NewOverlay(api, window, fonts, logger, overlay.WithScript(step, settle)).Run(ctx)
	if err != nil {
		return err
	}

	if failed != nil {
		return failed
	}

	return ctx.Err()
}
