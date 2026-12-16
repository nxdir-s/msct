//go:build (darwin && cgo) || windows

package overlay

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

const (
	// repeatAfter and repeatEvery make a held key repeat: after that many
	// ticks, then every so many.
	repeatAfter int = 12
	repeatEvery int = 2
)

// shell is the ebiten.Game around the ui: it hands the ui what the user
// did, draws its scene, keeps the window the scene's size, docks it on the
// game (or puts the pill where the user left it) and keeps it above the
// game. Update and Draw run off the main thread; the system's window calls
// (ports.OverlayWindow: AppKit on macOS, Win32 on Windows) are only made
// through ebiten.RunOnMainThread.
type shell struct {
	overlay *Overlay
	ctx     context.Context
	u       *ui
	painter *painter

	// started is true once the first Update has set the window up.
	started bool
	drag    drag

	// width and height are the window's size as last set, in points, and
	// scale the display's pixels per point. resized is true in an Update
	// that changed the size.
	width   int
	height  int
	scale   float64
	resized bool

	// pending counts the frames still to draw; nothing is drawn at zero.
	pending int
	// buffer is what a frame is drawn on before it goes to the screen, so
	// that the whole window can be made see-through at once.
	buffer *ebiten.Image

	// docks is the dock as the poller last saw it, nil before its first
	// answer, and settling true while docker waits for the game's window
	// to keep still (the poller then wakes the loop at every look).
	docks    atomic.Pointer[valobj.Dock]
	settling atomic.Bool
	docker   *docker

	// visible is whether the window shows, showing true while it is to
	// show as soon as it has been placed at its size, and replace true
	// when it is to be placed again. pill is true while it is the pill.
	visible bool
	showing bool
	replace bool
	pill    bool

	// pillAt is the pill's top-left corner in global points, known once
	// it was placed, and pillW its width then: a panel opened from the
	// pill hangs from the pill's top-right corner.
	pillAt    valobj.PointF
	pillKnown bool
	pillW     float64

	// layer is the game's window layer the window was last raised above.
	layer int

	// through is whether clicks pass through the window, as last set.
	through bool

	// idle is true while the loop runs only when woken (no input, and a
	// frame every idleFrame), and busy when the user last did something.
	idle   bool
	busy   time.Time
	cursor kit.Point

	// wait counts down to the script's next step.
	wait   int
	closed bool

	chars []rune
	down  []ebiten.Key
}

// size is a scene's size in whole points.
func size(scene *Scene) valobj.Point {
	return valobj.Point{X: int(math.Ceil(scene.W)), Y: int(math.Ceil(scene.H))}
}

func (o *Overlay) run(ctx context.Context) error {
	u := newUI(ctx, o.api, o.fonts, o.theme, o.logger)
	u.onMain = ebiten.RunOnMainThread
	u.st.optionKey = o.optionKey

	game := &shell{overlay: o, ctx: ctx, u: u, painter: newPainter(o.fonts, o.theme), scale: 1, wait: o.settle, docker: newDocker(settleFor)}
	game.width, game.height = size(u.scene).X, size(u.scene).Y

	ebiten.SetWindowTitle(windowTitle)
	ebiten.SetWindowSize(game.width, game.height)
	ebiten.SetWindowDecorated(false)
	ebiten.SetWindowFloating(true)
	// The window shows only once it has been placed where it belongs.
	ebiten.SetWindowVisible(false)
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.SetTPS(ticksPerSecond)
	// Nothing is cleared or drawn unless the picture changes, so an idle
	// overlay presents no frames at all.
	ebiten.SetScreenClearedEveryFrame(false)

	// An overlay nobody uses is woken a few times a second, to show what
	// the engine published and to keep above the game; see pace. The dock
	// is asked for all the while.
	stop := make(chan struct{})
	if o.script == nil {
		go wake(stop)
	}

	go game.watchDock(stop)

	// SkipTaskbar is Windows' only (macOS has SetActivation): it takes the
	// window's taskbar button away once, and SetActivation keeps it away
	// across a hide and a show.
	err := ebiten.RunGameWithOptions(game, &ebiten.RunGameOptions{
		InitUnfocused:     true,
		ScreenTransparent: true,
		SkipTaskbar:       o.accessory,
	})

	close(stop)

	// However the loop ended (the user's Quit, ctx, or the system closing
	// the window), what is left to store is stored.
	game.close(false)

	if errors.Is(err, ebiten.Termination) {
		return nil
	}

	return err
}

// wake asks for a frame every idleFrame until stop is closed. While the loop
// runs at the display's rate (the user is at the window) it costs nothing.
func wake(stop <-chan struct{}) {
	ticker := time.NewTicker(idleFrame)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			ebiten.ScheduleFrame()
		}
	}
}

// watchDock asks the API for the dock every dockEvery until stop is closed,
// keeps the answer for Update, and wakes the loop when it changed, and at
// every look while the machine waits for the game's window to keep still,
// so that the overlay docks again on time even while it idles. An ask that
// fails keeps the last answer: it says nothing about the game.
func (s *shell) watchDock(stop <-chan struct{}) {
	ticker := time.NewTicker(dockEvery)
	defer ticker.Stop()

	var last valobj.Dock

	seen, failing := false, false

	for {
		dock, err := s.overlay.api.Dock(s.ctx)

		switch {
		case err != nil:
			if !failing && s.ctx.Err() == nil {
				s.overlay.logger.WarnContext(s.ctx, "could not ask where to dock", slog.String("err", err.Error()))
			}

			failing = true
		case dock == nil || !seen || *dock != last:
			failing, seen = false, true
			last = valobj.Dock{}

			if dock != nil {
				last = *dock
			}

			kept := last
			s.docks.Store(&kept)
			ebiten.ScheduleFrame()
		default:
			failing = false

			if s.settling.Load() {
				ebiten.ScheduleFrame()
			}
		}

		select {
		case <-stop:
			return
		case <-ticker.C:
		}
	}
}

// pace runs the loop at the display's rate while the user is at the window
// (the cursor moves on it, a button or a key is down, a field has the
// keyboard, the window is being dragged), and only when woken otherwise:
// by an event, or by wake, a few times a second. An idle overlay then costs
// a few frames a second instead of the display's sixty
// (ebiten.FPSModeVsyncOffMinimum, Ebitengine's way of drawing only on
// demand); a new Snapshot is drawn at the next wake. A script always runs
// at the display's rate, so that its pictures do not wait.
func (s *shell) pace(in Input, now time.Time) {
	// The cursor counts while it moves on the window: one that only rests
	// there (over a game the card sits on) is no user at the window.
	inside := !s.through && s.visible && in.Cursor.X >= 0 && in.Cursor.Y >= 0 && in.Cursor.X < float64(s.width) && in.Cursor.Y < float64(s.height) &&
		in.Cursor != s.cursor
	s.cursor = in.Cursor

	if s.overlay.script != nil || inside || in.Pressed || len(in.Keys) != 0 || len(in.Chars) != 0 || len(s.down) != 0 ||
		s.drag.down || s.u.focused() != nil || len(s.u.st.choosing) != 0 {
		s.busy = now
	}

	switch {
	case s.idle && now.Sub(s.busy) < idleAfter:
		s.idle = false
		s.overlay.logger.Debug("overlay active")
		ebiten.SetTPS(ticksPerSecond)
		ebiten.SetFPSMode(ebiten.FPSModeVsyncOn) //nolint:staticcheck // the event-driven mode is still the one that idles
	case !s.idle && now.Sub(s.busy) >= idleAfter:
		s.idle = true
		s.overlay.logger.Debug("overlay idle")
		// One Update per frame: frames come only when woken.
		ebiten.SetTPS(ebiten.SyncWithFPS)
		ebiten.SetFPSMode(ebiten.FPSModeVsyncOffMinimum) //nolint:staticcheck // as above
	}
}

// pillShows is true while the window shows the pill itself (not a panel
// opened from it).
func (s *shell) pillShows() bool {
	return s.pill && s.visible && s.u.st.view == ViewCard
}

// close stores what is left to store, once: what is in the fields, and,
// while the pill shows, where it is. While the loop still runs the window
// is asked where it is, so the spot it closes at is the spot it opens at
// next time; after the loop there is no window to ask, and the spot it was
// last put at has to do. Where the card docks is never stored.
func (s *shell) close(running bool) {
	if s.closed {
		return
	}

	s.closed = true

	known := s.pillShows() && s.pillKnown
	at := s.pillAt

	if known && running {
		if now, ok := s.windowAt(); ok {
			at = now
		}
	}

	s.u.closing(s.ctx, int(math.Round(at.X)), int(math.Round(at.Y)), known)
}

// windowAt asks the window where its top-left corner is, in global points.
func (s *shell) windowAt() (valobj.PointF, bool) {
	var (
		at  valobj.PointF
		err error
	)

	ebiten.RunOnMainThread(func() {
		at, err = s.overlay.window.TopLeft()
	})

	if err != nil {
		s.overlay.logger.WarnContext(s.ctx, "could not ask where the overlay is", slog.String("err", err.Error()))

		return valobj.PointF{}, false
	}

	return at, true
}

// raise keeps the window floating and above the game's layer. Ebitengine's
// SetWindowFloating always puts the level back to floating, so this is the
// only place either is done.
func (s *shell) raise() {
	ebiten.SetWindowFloating(true)

	var err error

	ebiten.RunOnMainThread(func() {
		err = s.overlay.window.Raise(s.layer)
	})

	if err != nil {
		s.overlay.logger.WarnContext(s.ctx, "could not raise the overlay", slog.String("err", err.Error()))
	}
}

// activation sets the activation policy (on Windows, whether the window
// has a taskbar button), once the window exists.
func (s *shell) activation() {
	var err error

	ebiten.RunOnMainThread(func() {
		err = s.overlay.window.SetActivation(s.overlay.accessory)
	})

	if err != nil {
		s.overlay.logger.WarnContext(s.ctx, "could not set the activation policy", slog.String("err", err.Error()))
	}
}

// start sets the window up at the first Update: hidden (and letting clicks
// through) until it has been placed, and the activation policy. It is
// raised above the game as it shows, once the game's layer is known.
func (s *shell) start() {
	s.started = true

	ebiten.SetWindowVisible(false)
	ebiten.SetWindowMousePassthrough(true)
	s.activation()

	s.busy = time.Now()
}

// hide hides the window, and lets clicks through it while it is hidden.
func (s *shell) hide() {
	s.showing = false

	if !s.visible {
		return
	}

	s.visible = false
	ebiten.SetWindowMousePassthrough(true)
	ebiten.SetWindowVisible(false)
}

// show shows the window, with its own click-through again, and raises it
// above the game.
func (s *shell) show() {
	s.showing = false

	if s.visible {
		return
	}

	s.visible = true
	ebiten.SetWindowVisible(true)
	ebiten.SetWindowMousePassthrough(s.through)
	s.pending = firstDraws
	s.raise()
}

// dock steps the docking machine with the dock the poller last saw: the ui
// learns where it stands (and whether it is the pill), and the window is
// hidden, to be placed again or shown as the machine says. Before the
// poller's first answer nothing happens: the window stays hidden.
func (s *shell) dock(now time.Time) {
	dock := s.docks.Load()
	if dock == nil {
		return
	}

	step := s.docker.Step(now, dock)
	s.settling.Store(s.docker.Settling())

	s.pill = step.Pill
	s.u.setDock(dock, step.Pill)

	if step.Hide {
		s.hide()
	}

	s.replace = s.replace || step.Place
	s.showing = s.showing || step.Show

	layer := 0
	if dock.Found {
		layer = dock.Layer
	}

	if layer != s.layer {
		s.layer = layer

		if s.visible {
			s.raise()
		}
	}
}

// settle places the window where it belongs when it is to be placed again,
// it changed size (a fit keeps its top-left corner, not the corner it
// stands on), or it is to show; and shows it once it has been placed at a
// size it kept for an Update, so that it never appears at a size or a
// place it is about to leave.
func (s *shell) settle() {
	if s.showing || (s.visible && (s.replace || s.resized)) {
		s.place()
	}

	if s.showing && !s.resized {
		s.show()
	}

	if s.showing {
		// Placed at a new size: shown at the next Update, which is not to
		// wait for the next wake.
		ebiten.ScheduleFrame()
	}

	s.replace, s.resized = false, false
}

// target is where the window's top-left corner goes, in global points: the
// card docked on the game, a panel on the interface's top line, the pill at
// its spot, or a panel opened from the pill hanging from its top-right
// corner. It is false when there is nowhere to go yet.
func (s *shell) target() (valobj.PointF, bool) {
	w, h := float64(s.width), float64(s.height)
	st := &s.u.st

	if s.pill {
		if !s.pillKnown {
			s.pillAt, s.pillKnown = s.pillSpot(w), true
		}

		if st.view == ViewCard {
			s.pillW = w

			return s.pillAt, true
		}

		right := s.pillAt.X + w
		if s.pillW > 0 {
			right = s.pillAt.X + s.pillW
		}

		return valobj.PointF{X: max(0, right-w), Y: s.pillAt.Y}, true
	}

	if st.view == ViewCard {
		card := dockCard(&st.dock, st.settings.UIScale)

		return topLeft(card.Corner, w, h, st.dock.Client), card.Docked
	}

	corner, ok := panelCorner(&st.dock, st.settings.UIScale)

	return topLeft(corner, w, h, st.dock.Client), ok
}

// pillSpot is where the pill goes when it has not been put anywhere yet in
// this run: the stored spot, when it is still on the main display, or the
// display's top right corner, pillInset in.
func (s *shell) pillSpot(w float64) valobj.PointF {
	monitors := ebiten.AppendMonitors(nil)
	if len(monitors) == 0 {
		return valobj.PointF{X: pillInset, Y: pillInset}
	}

	// The main display is the first, and the one the global points start
	// at, on macOS and on Windows alike.
	mw, mh := monitors[0].Size()

	if at, ok := s.u.place(float64(mw), float64(mh)); ok {
		return valobj.PointF{X: at.X, Y: at.Y}
	}

	return valobj.PointF{X: float64(mw) - pillInset - w, Y: pillInset}
}

// place puts the window at its target.
func (s *shell) place() {
	at, ok := s.target()
	if !ok {
		return
	}

	s.placeAt(at)
}

// placeAt puts the window's top-left corner at at, in global points.
func (s *shell) placeAt(at valobj.PointF) {
	var err error

	ebiten.RunOnMainThread(func() {
		err = s.overlay.window.Place(at)
	})

	if err != nil {
		s.overlay.logger.WarnContext(s.ctx, "could not place the overlay", slog.String("err", err.Error()))
	}
}

// pressedKey is true at the tick a key goes down, and again and again
// while it is held.
func pressedKey(key ebiten.Key) bool {
	d := inpututil.KeyPressDuration(key)

	return d == 1 || (d >= repeatAfter && (d-repeatAfter)%repeatEvery == 0)
}

// keys maps Ebitengine's keys to the kit's.
func keys() [8]ebiten.Key {
	return [8]ebiten.Key{ebiten.KeyBackspace, ebiten.KeyDelete, ebiten.KeyArrowLeft, ebiten.KeyArrowRight,
		ebiten.KeyHome, ebiten.KeyEnd, ebiten.KeyEnter, ebiten.KeyEscape}
}

func kitKeys() [8]kit.Key {
	return [8]kit.Key{kit.KeyBackspace, kit.KeyDelete, kit.KeyLeft, kit.KeyRight, kit.KeyHome, kit.KeyEnd, kit.KeyEnter, kit.KeyEscape}
}

// input gathers what the user did since the last tick.
func (s *shell) input() Input {
	cx, cy := ebiten.CursorPosition()
	_, wheel := ebiten.Wheel()

	in := Input{
		Cursor:  kit.Point{X: float64(cx) / s.scale, Y: float64(cy) / s.scale},
		Pressed: ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft),
		Wheel:   wheel,
	}

	s.chars = ebiten.AppendInputChars(s.chars[:0])
	in.Chars = s.chars

	// The keys that went down, with the modifiers held, for a hotkey
	// being chosen. Command (the Windows key on Windows) is no hotkey's:
	// with it held none is valid. Alt is Option's key on Windows.
	s.down = inpututil.AppendPressedKeys(s.down[:0])
	command := ebiten.IsKeyPressed(ebiten.KeyMeta)

	for i := range s.down {
		if inpututil.IsKeyJustPressed(s.down[i]) && !modifierKey(s.down[i].String()) {
			key := comboKey(s.down[i].String())
			if command {
				key = ""
			}

			in.Combos = append(in.Combos, valobj.Hotkey{
				Ctrl:   ebiten.IsKeyPressed(ebiten.KeyControl),
				Option: ebiten.IsKeyPressed(ebiten.KeyAlt),
				Shift:  ebiten.IsKeyPressed(ebiten.KeyShift),
				Key:    key,
			})
		}
	}

	from, to := keys(), kitKeys()

	for i := range from {
		if pressedKey(from[i]) {
			in.Keys = append(in.Keys, to[i])
		}
	}

	if pressedKey(ebiten.KeyNumpadEnter) {
		in.Keys = append(in.Keys, kit.KeyEnter)
	}

	return in
}

func (s *shell) Update() error {
	if s.ctx.Err() != nil {
		s.close(true)

		return ebiten.Termination
	}

	if !s.started {
		s.start()
	}

	// A script is the only hand on a scripted overlay: the real mouse and
	// keyboard are left out, so its pictures do not depend on where the
	// cursor happens to be.
	var in Input

	if s.overlay.script == nil {
		in = s.input()
		s.u.Step(s.ctx, in)
	} else {
		s.u.Idle(s.ctx)
		s.wait--

		if s.wait <= 0 {
			s.wait = s.overlay.settle

			if !s.overlay.script(s.ctx, &Director{ctx: s.ctx, u: s.u, render: s.render}) {
				s.u.quit = true
			}
		}
	}

	if s.u.quit {
		s.close(true)

		return ebiten.Termination
	}

	now := time.Now()

	s.dock(now)
	s.follow(in)
	s.fit()
	s.settle()

	if through := s.u.st.clickingThrough(); through != s.through {
		s.through = through

		if s.visible {
			ebiten.SetWindowMousePassthrough(through)
		}
	}

	if s.u.takeRedraw() {
		s.pending = firstDraws
	}

	s.pace(in, now)

	return nil
}

// follow moves the pill with the cursor while its background is held, and
// stores the spot it was let go at. Only the pill is dragged: the card
// docks on the game. The window's place is asked of the main thread, so an
// idle overlay does not ask: only a press, a drag or a release needs it.
func (s *shell) follow(in Input) {
	pressed := in.Pressed && s.u.grab && s.pillShows()
	if !pressed && !s.drag.down {
		return
	}

	at, ok := s.windowAt()
	if !ok {
		at = s.pillAt
	}

	position := valobj.Point{X: int(math.Round(at.X)), Y: int(math.Round(at.Y))}

	to, moved := s.drag.step(pressed, valobj.Point{X: int(in.Cursor.X), Y: int(in.Cursor.Y)}, position, s.width, s.height)
	if moved {
		at = valobj.PointF{X: float64(to.X), Y: float64(to.Y)}
		s.placeAt(at)
	}

	s.pillAt, s.pillKnown = at, true

	if !pressed && s.pill {
		// Let go: this is where the pill stays.
		s.u.moved(s.ctx, int(math.Round(at.X)), int(math.Round(at.Y)))
	}
}

// fit makes the window the scene's size.
func (s *shell) fit() {
	want := size(s.u.scene)
	if want.X == s.width && want.Y == s.height {
		return
	}

	s.width, s.height = want.X, want.Y
	ebiten.SetWindowSize(want.X, want.Y)
	s.pending = firstDraws
	s.resized = true
}

// render paints the scene as it is now on a picture of its own and gives
// it back: what the window shows, at the display's pixels per point and
// before the window's transparency, without the window. A script takes its
// pictures this way where the window itself cannot be pictured: the window
// server stops showing a window nobody can see (the display asleep, another
// application in full screen), and a capture of it is then an old picture.
func (s *shell) render() *valobj.Frame {
	scale := s.scale
	if scale <= 0 {
		scale = 1
	}

	w, h := int(math.Ceil(s.u.scene.W*scale)), int(math.Ceil(s.u.scene.H*scale))
	if w <= 0 || h <= 0 {
		return nil
	}

	img := ebiten.NewImage(w, h)
	defer img.Deallocate()

	s.painter.paint(img, scale, s.u.scene)

	// A texture is RGBA with its colours already multiplied by alpha; a
	// Frame is BGRA.
	frame := &valobj.Frame{Pix: make([]uint8, w*h*4), Stride: w * 4, Width: w, Height: h, Scale: scale}
	img.ReadPixels(frame.Pix)

	for i := 0; i < len(frame.Pix); i += 4 {
		frame.Pix[i], frame.Pix[i+2] = frame.Pix[i+2], frame.Pix[i]
	}

	return frame
}

func (s *shell) Draw(screen *ebiten.Image) {
	if s.pending <= 0 {
		return
	}

	s.pending--

	bounds := screen.Bounds()
	if s.buffer == nil || s.buffer.Bounds() != bounds {
		if s.buffer != nil {
			s.buffer.Deallocate()
		}

		s.buffer = ebiten.NewImage(bounds.Dx(), bounds.Dy())
	}

	s.buffer.Clear()
	s.painter.paint(s.buffer, s.scale, s.u.scene)

	op := &ebiten.DrawImageOptions{}
	op.ColorScale.ScaleAlpha(float32(s.u.st.settings.Opacity) / 100)

	screen.Clear()
	screen.DrawImage(s.buffer, op)
}

// Layout gives the screen the display's own pixels, so text is as sharp as
// the display allows. The cursor then comes in those pixels too, and input
// turns it back into points.
func (s *shell) Layout(outsideWidth, outsideHeight int) (int, int) {
	scale := ebiten.Monitor().DeviceScaleFactor()
	if scale <= 0 {
		scale = 1
	}

	w, h := int(math.Ceil(float64(outsideWidth)*scale)), int(math.Ceil(float64(outsideHeight)*scale))

	if scale != s.scale || s.buffer == nil || s.buffer.Bounds().Dx() != w || s.buffer.Bounds().Dy() != h {
		// Another display, or another size: the picture is drawn again.
		s.scale = scale
		s.pending = firstDraws
	}

	return w, h
}
