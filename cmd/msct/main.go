// Command msct is the MapleStory Classic EXP tracker overlay. This file is
// the composition root: it builds the configuration and the logger, then
// wires outbound adapters, domains and inbound adapters, in that order, and
// hands the main thread to the overlay.
//
// Phase 4 of docs/plan.md wires the whole of it: the window list, the
// capture, the database and AppKit; the domain objects that read the EXP bar
// and count, and the stateless ones behind the settings, the desktop and the
// log; the watcher, the look engine and the API; and the overlay on top.
// Phase 5 adds the level badge and the filter probe to the screen, for a bar
// that shows only its percentage. Phase 6 adds the mesos box: the screen
// reads it and notices shop, storage and trade windows, and the session
// counts mesos beside the EXP.
//
//	msct [-headless] [-exit-after DURATION] [-accessory]
//
// Phase 9 adds the global hotkeys (adapters/carbon, beside the overlay)
// and the single-instance lock (adapters/lockfile): one copy of msct per
// data directory. A second copy says so (on standard error, and in an alert
// when it would have opened the overlay) and exits without opening the
// database.
//
// Phase 17 puts what is the system's in one file per system: platform.go
// says what msct takes from it (the six ports, the hotkeys, the rules from
// internal/platformrules and what is closed at the end), and
// platform_mac.go builds it from the macOS adapters, with alert, the
// system's alert for a copy that does not start.
//
// Phase 23 builds msct for Windows: platform_mac.go is the build for every
// system but Windows (on Linux its ports are the stubs), and
// platform_windows.go builds it from the Windows adapters (win32, gdi,
// winocr, winhotkey), with the overlay calling the Option key Alt. A
// Windows msct.exe is a GUI program with no console of its own, so main
// first points standard output and standard error at the console of the
// terminal it was started from, where they go nowhere (console.go,
// console_windows.go); a stream redirected to a file or a pipe is left as
// it is.
//
// The engine runs in both modes. Without -headless it runs on a goroutine
// of its own beside the overlay, which owns the main thread, and the two
// meet only in the API adapter, which the hotkeys drive too. When the
// overlay ends, the hotkeys are let go, the engine is stopped and waited
// for (it flushes what it holds), then the capture and the database are
// closed, and last the lock is let go.
//
// With -headless there is no overlay: the engine runs on the main goroutine,
// the session is started at once, and every look is printed as one line on
// standard output (the log goes to standard error), with a summary at the
// end:
//
//	time=12:00:01.500 status="Tracking · Lv 30" exp=68601 pct=71.68 level=30 gained=0 exp_hr=- exp_hr_5m=- to_level=- elapsed=1.5s detail="Tracking your EXP." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=- potion_cost=0 potions=- net=-
//
// msct's data is in the data directory (MSCT_DATA_DIR, by default msct
// under os.UserConfigDir()), made on first run for the owner alone:
// overlay.db, backups/ for the database's backups, and msct.lock, the
// single-instance lock.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nxdir-s/msct/assets"
	"github.com/nxdir-s/msct/internal/adapters/api"
	"github.com/nxdir-s/msct/internal/adapters/lockfile"
	"github.com/nxdir-s/msct/internal/adapters/sqlite"
	"github.com/nxdir-s/msct/internal/adapters/watcher"
	"github.com/nxdir-s/msct/internal/config"
	"github.com/nxdir-s/msct/internal/core/domain"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/engine"
	"github.com/nxdir-s/msct/internal/headless"
	"github.com/nxdir-s/msct/internal/logs"
	"github.com/nxdir-s/msct/internal/overlay"
	"github.com/nxdir-s/msct/internal/overlay/kit"
	"github.com/nxdir-s/msct/internal/ports"
)

const (
	// expFont is the embedded font the EXP reader draws its digits from,
	// badgeFont the one the level badge's digits are drawn from,
	// mesosFont the one the mesos box's digits are drawn from, countFont
	// the one the potion counts are drawn from, filterBar the status bar
	// picture the filter probe compares with, partyShape the party list's
	// HP bar, potionTable the potion bar's items, and starTable the
	// fingerprints the inventory's throwing stars are told by.
	expFont     string = "exp_font.json"
	badgeFont   string = "fonts_v2/badge.json"
	mesosFont   string = "fonts_v2/mesos.json"
	countFont   string = "fonts_v2/potion_count.json"
	filterBar   string = "filter_bar.bar.png"
	partyShape  string = "party_shapes.json"
	potionTable string = "potion_table.json"
	starTable   string = "star_table.json"

	// databaseFile is the database's name in the data directory, and
	// backupsDir the folder its backups go to, of which backupsKept are
	// kept.
	databaseFile string = "overlay.db"
	backupsDir   string = "backups"
	backupsKept  int    = 7

	// dataDirMode keeps the data directory to its owner.
	dataDirMode os.FileMode = 0o700

	// alertFor is how long the alert that msct is running already stays
	// up when nobody closes it.
	alertFor time.Duration = time.Minute
)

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

// ErrDataDir is a data directory that could not be made.
type ErrDataDir struct {
	Path string
	Err  error
}

func (e *ErrDataDir) Error() string {
	return "data directory " + e.Path + ": " + e.Err.Error()
}

func (e *ErrDataDir) Unwrap() error {
	return e.Err
}

func main() {
	// Before run reads os.Stdout and os.Stderr: on Windows, a stream that
	// goes nowhere is pointed at the terminal's console.
	useConsole()

	os.Exit(run())
}

// run is main with an exit code, so that every deferred close runs before
// the process ends.
func run() int {
	headlessRun := flag.Bool("headless", false, "no overlay: print one line per look")
	exitAfter := flag.Duration("exit-after", 0, "stop by itself after this long (0: run until closed)")
	accessory := flag.Bool("accessory", false, "run as an accessory application: no Dock icon or menu bar on macOS, no taskbar button on Windows")
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// A headless run prints its looks on standard output, so its log goes
	// to standard error.
	var logTo io.Writer = os.Stdout
	if *headlessRun {
		logTo = os.Stderr
	}

	level := &slog.LevelVar{}
	logger := slog.New(logs.NewHandler(slog.NewTextHandler(logTo, &slog.HandlerOptions{Level: level})))
	slog.SetDefault(logger)

	cfg, err := config.New(
		config.WithDataDir(),
		config.WithTick(),
		config.WithLogLevel(),
	)
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	level.Set(cfg.LogLevel)

	logger.InfoContext(ctx, "config resolved",
		slog.String("data_dir", cfg.DataDir),
		slog.Duration("tick", cfg.Tick),
		slog.String("log_level", cfg.LogLevel.String()),
	)

	if *exitAfter > 0 {
		var stop context.CancelFunc

		ctx, stop = context.WithTimeout(ctx, *exitAfter)
		defer stop()
	}

	font, err := loadExpFont()
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	badgeDigits, err := loadBadgeFont()
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	mesosDigits, err := loadMesosFont()
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	statusBar, err := loadFilterBar()
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	shape, err := loadPartyShape()
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	table, err := loadPotionTable()
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	countDigits, err := loadCountFont()
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	stars, err := loadStarTable()
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	if err := os.MkdirAll(cfg.DataDir, dataDirMode); err != nil {
		logger.Error((&ErrDataDir{Path: cfg.DataDir, Err: err}).Error())

		return 1
	}

	loaded := &assetSet{font: font, badge: badgeDigits, mesos: mesosDigits, statusBar: statusBar, shape: shape,
		table: table, count: countDigits, stars: stars}
	mode := &modes{headless: *headlessRun, accessory: *accessory}

	// One copy per data directory: the lock is taken before the database
	// is opened, and let go last.
	return withLock(lockfile.NewAdapter(logger, cfg.DataDir),
		func(err error) { refused(logger, mode, err) },
		func() int { return serve(ctx, logger, cfg, mode, loaded) })
}

// assetSet is what run read from the embedded assets for the domain.
type assetSet struct {
	font      *entity.ExpFont
	badge     *entity.BadgeFont
	mesos     *entity.GlyphFont
	statusBar *entity.FilterBar
	shape     *entity.PartyShape
	table     *entity.PotionTable
	count     *entity.GlyphFont
	stars     *entity.StarTable
}

// modes are the flags that choose how msct runs.
type modes struct {
	headless  bool
	accessory bool
}

// locker is the single-instance lock, as withLock uses it.
type locker interface {
	Acquire() error
	Release() error
}

// withLock runs start while holding lock and returns its exit code. When the
// lock is not to be had, refused is told why and start is not run: nothing
// is opened. The lock is let go after start, whether it worked or not.
func withLock(lock locker, refused func(err error), start func() int) int {
	if err := lock.Acquire(); err != nil {
		refused(err)

		return 1
	}

	code := start()

	if err := lock.Release(); err != nil {
		slog.Default().Error(err.Error())

		code = 1
	}

	return code
}

// refused says why msct does not start: another copy runs, or the lock
// could not be taken. Without -headless it says so in an alert too, as the
// application may have been opened from the Finder, where nobody reads
// standard error.
func refused(logger *slog.Logger, mode *modes, err error) {
	var running *lockfile.ErrRunning

	title := "msct could not start"
	text := err.Error()

	if errors.As(err, &running) {
		title = "msct is already running"
		text = "Another copy of msct is open for this data folder. Use that one, or quit it first." +
			"\n\n" + running.Path
	}

	logger.Error(title, slog.String("err", err.Error()))

	if mode.headless {
		return
	}

	if err := alert(logger, title, text); err != nil {
		logger.Debug("no alert", slog.String("err", err.Error()))
	}
}

// serve wires msct and runs it while the lock is held: the outbound
// adapters, the domains, the inbound adapters, then the runtime. It returns
// the exit code once everything is closed.
func serve(ctx context.Context, logger *slog.Logger, cfg *config.Config, mode *modes, loaded *assetSet) int {
	// outbound adapters: the system's (platform_mac.go, platform_windows.go),
	// then the database
	plat := newPlatform(logger)

	sqliteAdapter, err := sqlite.NewAdapter(ctx, logger,
		sqlite.WithPath(filepath.Join(cfg.DataDir, databaseFile)),
		sqlite.WithBackups(filepath.Join(cfg.DataDir, backupsDir), backupsKept),
	)
	if err != nil {
		logger.Error(err.Error())

		return 1
	}

	var windows ports.Windows = plat.windows
	var capture ports.Capture = plat.capture
	var database ports.Database = sqliteAdapter
	var recognizer ports.TextRecognizer = plat.recognizer
	var overlayWindow ports.OverlayWindow = plat.overlayWindow
	var clipboard ports.Clipboard = plat.clipboard
	var opener ports.Opener = plat.opener

	// domains
	rules := plat.rules(domain.DefaultRules())
	levels := domain.NewLevels(rules, entity.DefaultLevels())
	gameWindow := domain.NewGameWindow(rules, windows, capture)
	exp := domain.NewExpReader(rules, loaded.font)
	levelBadge := domain.NewLevelBadge(rules, loaded.badge)
	filterWatch := domain.NewFilterWatch(rules, loaded.statusBar)
	mesosBox := domain.NewMesosBox(rules, loaded.mesos)
	// The game's map list is empty: msct does not ship a list of the
	// game's maps (assets/NOTICE.md). A map name is then taken as it is read,
	// when every try at it agrees, and no map is known to be a town.
	maps := domain.NewMaps(rules, entity.DefaultMaps())
	textReader := domain.NewTextReader(rules, recognizer)
	mapName := domain.NewMapName(rules, textReader, maps)
	jobName := domain.NewJobName(rules, textReader, entity.DefaultJobs())
	partyBars := domain.NewPartyBars(rules, loaded.shape)
	potionBar := domain.NewPotionBar(rules, loaded.table, loaded.count)
	useTab := domain.NewUseTab(rules, loaded.stars, loaded.count)
	screen := domain.NewScreen(rules, gameWindow, exp, levels,
		domain.WithLevelBadge(levelBadge), domain.WithFilterWatch(filterWatch), domain.WithMesos(mesosBox),
		domain.WithMapName(mapName), domain.WithJobName(jobName),
		domain.WithParty(partyBars), domain.WithPotions(potionBar), domain.WithStars(useTab))
	session := domain.NewSession(rules, levels, domain.WithMaps(maps), domain.WithPotionTable(loaded.table))
	journal := domain.NewJournal(rules, database)
	board := domain.NewBoard()
	settings := domain.NewSettings(rules, database)
	watch := domain.NewWatch(rules, screen, session, journal, board, settings)
	logbook := domain.NewLogbook(rules, database)
	desktop := domain.NewDesktop(rules, windows, clipboard, opener, cfg.DataDir, domain.WithOwnProcess(int32(os.Getpid())))

	// inbound adapters
	var watching ports.Watcher = watcher.NewAdapter(logger, watcher.WithWatch(watch))

	// runtime + delivery
	code := 0

	if mode.headless {
		err = runHeadless(ctx, watching, board, logger, cfg)
	} else {
		// The hotkeys find the game's window by the rule the engine uses:
		// the picked application's, or the game's name.
		rule := func(owner string) valobj.WindowMatch { return domain.GameRule(rules, owner, 0) }

		err = runOverlay(ctx, watching, logger, cfg, overlayWindow, mode.accessory, plat.overlayOptions,
			func(surface ports.API) globalHotkeys { return plat.hotkeys(surface, rule) },
			api.WithBoard(board), api.WithLogbook(logbook), api.WithSettings(settings), api.WithDesktop(desktop),
			api.WithPotionTable(loaded.table))
	}

	if err != nil {
		logger.Error(err.Error())

		code = 1
	}

	// The hotkeys are let go and the engine has stopped and flushed by now:
	// the system's ports first (the capture), the database last.
	if !plat.close(logger) {
		code = 1
	}

	if err := database.Close(); err != nil {
		logger.Error(err.Error())

		code = 1
	}

	return code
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

// runOverlay is msct as its user sees it: the engine on a goroutine of its
// own, the API adapter between it and the overlay, the hotkeys driving the
// same API, and the overlay on the main thread until it closes or ctx ends.
// The engine keeps running until the overlay has gone and the hotkeys are
// let go, so that what either stores on its way out still reaches it, and
// is then stopped and waited for. shown are the overlay's options for this
// system, and hotkeys builds the hotkeys over the API.
func runOverlay(ctx context.Context, watching ports.Watcher, logger *slog.Logger, cfg *config.Config,
	window ports.OverlayWindow, accessory bool, shown []overlay.Option, hotkeys func(surface ports.API) globalHotkeys,
	wiring ...api.Option) error {
	fonts, err := loadFonts()
	if err != nil {
		return err
	}

	ngin := engine.NewLookEngine(watching, logger, engine.WithTick(cfg.Tick))

	var surface ports.API = api.NewAdapter(logger, append([]api.Option{api.WithMailbox(ngin)}, wiring...)...)

	// What was stored (the pause-after seconds, the picked window, the
	// selected area) is in force before the first look.
	if err := ngin.Submit(ctx, valobj.Command{Kind: valobj.CommandApplySettings}); err != nil {
		return err
	}

	engineCtx, stopEngine := context.WithCancel(context.WithoutCancel(ctx))
	defer stopEngine()

	done := make(chan error, 1)

	go func() {
		done <- ngin.Run(engineCtx)
	}()

	// The hotkeys start before the overlay, on this, the main thread:
	// Carbon's handler is installed here, and what they register later
	// runs on it while the overlay's loop turns. On Windows they register
	// on a thread of their own.
	keys := hotkeys(surface)
	if err := keys.Start(ctx); err != nil {
		logger.WarnContext(ctx, "no hotkeys", slog.String("err", err.Error()))
	}

	logger.InfoContext(ctx, "overlay starting", slog.Bool("accessory", accessory), slog.Duration("tick", cfg.Tick))

	looks := append([]overlay.Option{overlay.WithAccessory(accessory)}, shown...)

	err = overlay.NewOverlay(surface, window, fonts, logger, looks...).Run(ctx)

	// The overlay has ended: the hotkeys are let go, then the engine.
	if stopErr := keys.Stop(); stopErr != nil {
		logger.WarnContext(ctx, "could not let the hotkeys go", slog.String("err", stopErr.Error()))
	}

	stopEngine()

	// The overlay's error comes first; the engine's after it is logged.
	if engineErr := <-done; engineErr != nil {
		if err == nil {
			err = engineErr
		} else {
			logger.WarnContext(ctx, "the engine failed too", slog.String("err", engineErr.Error()))
		}
	}

	logger.InfoContext(ctx, "overlay closed")

	return err
}

// loadExpFont reads the EXP font from the embedded assets.
func loadExpFont() (*entity.ExpFont, error) {
	data, err := assets.FS.ReadFile(expFont)
	if err != nil {
		return nil, &ErrAsset{Name: expFont, Err: err}
	}

	return entity.ParseExpFont(data)
}

// loadBadgeFont reads the level badge's digits from the embedded assets.
func loadBadgeFont() (*entity.BadgeFont, error) {
	data, err := assets.FS.ReadFile(badgeFont)
	if err != nil {
		return nil, &ErrAsset{Name: badgeFont, Err: err}
	}

	return entity.ParseBadgeFont(data)
}

// loadMesosFont reads the mesos box's digits from the embedded assets.
func loadMesosFont() (*entity.GlyphFont, error) {
	data, err := assets.FS.ReadFile(mesosFont)
	if err != nil {
		return nil, &ErrAsset{Name: mesosFont, Err: err}
	}

	return entity.ParseGlyphFont(data)
}

// loadCountFont reads the potion counts' digits from the embedded assets.
func loadCountFont() (*entity.GlyphFont, error) {
	data, err := assets.FS.ReadFile(countFont)
	if err != nil {
		return nil, &ErrAsset{Name: countFont, Err: err}
	}

	return entity.ParseGlyphFont(data)
}

// loadPartyShape reads the party list's HP bar from the embedded assets.
func loadPartyShape() (*entity.PartyShape, error) {
	data, err := assets.FS.ReadFile(partyShape)
	if err != nil {
		return nil, &ErrAsset{Name: partyShape, Err: err}
	}

	return entity.ParsePartyShape(data)
}

// loadPotionTable reads the potion bar's items from the embedded assets.
// Their prices are zero: the table's own are not shipped.
func loadPotionTable() (*entity.PotionTable, error) {
	data, err := assets.FS.ReadFile(potionTable)
	if err != nil {
		return nil, &ErrAsset{Name: potionTable, Err: err}
	}

	return entity.ParsePotionTable(data)
}

// loadStarTable reads the throwing stars' fingerprints from the embedded
// assets.
func loadStarTable() (*entity.StarTable, error) {
	data, err := assets.FS.ReadFile(starTable)
	if err != nil {
		return nil, &ErrAsset{Name: starTable, Err: err}
	}

	return entity.ParseStarTable(data)
}

// loadFilterBar reads the status bar picture of the filter probe from the
// embedded assets.
func loadFilterBar() (*entity.FilterBar, error) {
	data, err := assets.FS.ReadFile(filterBar)
	if err != nil {
		return nil, &ErrAsset{Name: filterBar, Err: err}
	}

	return entity.ParseFilterBar(data)
}

// runHeadless is msct without its overlay: the engine runs here, on the
// main goroutine, until ctx ends, with a printer between it and the watcher
// that writes one line per look. The session is started before the first
// look, as nobody is there to press Start. It returns once the engine has
// stopped and flushed.
func runHeadless(ctx context.Context, watching ports.Watcher, board ports.Board, logger *slog.Logger, cfg *config.Config) error {
	printer := headless.NewPrinter(watching, board, os.Stdout)
	ngin := engine.NewLookEngine(printer, logger, engine.WithTick(cfg.Tick))

	logger.InfoContext(ctx, "headless run starting", slog.Duration("tick", cfg.Tick))

	// What was stored is in force before the session starts.
	if err := ngin.Submit(ctx, valobj.Command{Kind: valobj.CommandApplySettings}); err != nil {
		return err
	}

	if err := ngin.Submit(ctx, valobj.Command{Kind: valobj.CommandStart}); err != nil {
		return err
	}

	err := ngin.Run(ctx)

	fmt.Fprintln(os.Stdout, "summary: "+printer.Summary().String())

	return err
}
