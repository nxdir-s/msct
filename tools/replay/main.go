// Command replay looks at a folder of captured frames the way msct looks at
// the live game, as fast as the machine goes, and prints one line per look
// and a summary:
//
//	GOOS=darwin go run ./tools/replay DIR [-inset-top N] [-scale S] [-limit N] [-text FILE] [-record-text] [-price ITEM=MESOS ...] [-potion-table FILE] [-save-at SECONDS]
//
// DIR holds the whole-window pictures tools/capture writes
// ("frame-20060102-150405.000.png"). Each look is stamped with the time in
// its picture's name, so the session comes out the same every time: the
// same gains, the same pauses, the same rates. The session is started
// before the first picture.
//
// It wires what cmd/msct -headless wires, with adapters/replay in the place
// of the window list, the capture and the clock, so it needs no game, no
// permission and no macOS.
//
// The map name and the class are text, which the program has Vision read.
// A replay does not ask Vision: it answers from text.json in DIR (or
// -text FILE), which holds what the recognizer said about each picture it
// was shown when the answers were recorded (adapters/textfile). Without
// that file the map and the class are not read at all. -record-text asks
// Vision about every picture the file does not know yet and writes the
// file; it needs macOS, and is how the file of a new folder is made.
//
// The log is kept as the program keeps it, in a database that lives in a
// temporary folder for the length of the replay; the lines it ends with are
// printed after the summary, one "entry:" line each, the oldest first.
//
// A PNG does not say how many pixels a point of its window was, which the
// title bar is measured from. -scale says it (2 for a Retina display); left
// out, 1, 2 and 3 are tried and the first at which the picture is a game
// resolution under a title bar is taken. -inset-top N skips the measuring
// and cuts exactly N pixel rows off the top (0: the pictures are the client
// area already).
//
// A replay has no stored settings: potions are counted (the settings'
// default) with no prices, which -price ITEM=MESOS sets, once per item
// ("-price 'Red Potion=7'"). The potion table's own prices are not shipped.
// -potion-table FILE reads the potion bar's items from FILE instead of the
// shipped assets/potion_table.json: drawn sessions use made-up icons, which
// testdata/synth/potions/table.json describes.
//
// -save-at SECONDS presses "Save to log" at the first look that many seconds
// into the frames and, when the save stopped the session, Start right after
// it, as the player would to track again; a "save:" line says what came of
// it.
//
// Pictures of the owner's game show names; this tool prints numbers only.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nxdir-s/msct/assets"
	"github.com/nxdir-s/msct/internal/adapters/replay"
	"github.com/nxdir-s/msct/internal/adapters/sqlite"
	"github.com/nxdir-s/msct/internal/adapters/textfile"
	"github.com/nxdir-s/msct/internal/adapters/vision"
	"github.com/nxdir-s/msct/internal/adapters/watcher"
	"github.com/nxdir-s/msct/internal/core/domain"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/engine"
	"github.com/nxdir-s/msct/internal/headless"
	"github.com/nxdir-s/msct/internal/logs"
	"github.com/nxdir-s/msct/internal/ports"
)

const (
	// insetMeasured is the -inset-top value that means "measure the title
	// bar".
	insetMeasured int = -1

	// textFile is the recorded answers of the text recognizer, beside the
	// frames, and databaseFile the replay's own log in its temporary
	// folder.
	textFile     string = "text.json"
	databaseFile string = "replay.db"
	backupsDir   string = "backups"
	backupsKept  int    = 7
)

// ErrUsage is a command line the tool cannot run.
type ErrUsage struct {
	Reason string
}

func (e *ErrUsage) Error() string {
	return e.Reason + "\nusage: replay DIR [-inset-top N] [-scale S] [-limit N] [-text FILE] [-record-text] [-price ITEM=MESOS ...] [-potion-table FILE] [-save-at SECONDS]"
}

// ErrScratch is the temporary folder of the replay's log that could not be
// made or removed.
type ErrScratch struct {
	Err error
}

func (e *ErrScratch) Error() string {
	return "a temporary folder for the replay's log: " + e.Err.Error()
}

func (e *ErrScratch) Unwrap() error {
	return e.Err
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

// options is the command line.
type options struct {
	dir      string
	insetTop int
	scale    float64
	limit    int
	// text is the file of recorded text answers ("" is text.json in dir,
	// when it is there), and recordText asks Vision for the answers the
	// file lacks and writes it.
	text       string
	recordText bool
	// prices is the potion prices of -price, by item name, and
	// potionTable the file of -potion-table ("": the shipped table).
	prices      map[string]int64
	potionTable string
	// save is true with -save-at, and saveAt its seconds into the frames.
	save   bool
	saveAt float64
}

// textCount is how the recorded text answers served a replay: the pictures
// shown, the ones the file had no answer for, and the answers Vision added.
type textCount struct {
	Wired  bool
	Asked  int
	Missed int
	Added  int
}

// result is a replay that ran to its end.
type result struct {
	Summary headless.Summary
	// Frames is how many pictures the folder had to replay, Scale the
	// pixels per point they were taken for and InsetTop the rows of title
	// bar cut off each.
	Frames   int
	Scale    float64
	InsetTop int
	// Entries is the log the replay ended with, the oldest line first,
	// and Text how its text answers were served.
	Entries []entity.Entry
	Text    textCount
}

func main() {
	opts, err := parse(os.Args[1:])
	if err == nil {
		_, err = run(context.Background(), opts, os.Stdout, os.Stderr)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "replay: "+err.Error())
		os.Exit(1)
	}
}

// parse reads the command line. Flags may stand before or after the folder.
func parse(args []string) (options, error) {
	opts := options{}

	flags := flag.NewFlagSet("replay", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&opts.insetTop, "inset-top", insetMeasured, "pixel rows of title bar to cut off each picture (default: measured)")
	flags.Float64Var(&opts.scale, "scale", 0, "pixels per point of the captured window (default: found by trying 1, 2 and 3)")
	flags.IntVar(&opts.limit, "limit", 0, "replay only the first N pictures (default: all)")
	flags.StringVar(&opts.text, "text", "", "the recorded answers of the text recognizer (default: text.json in DIR, when it is there)")
	flags.BoolVar(&opts.recordText, "record-text", false, "ask Vision about the pictures the answers file does not know and write the file (macOS)")
	flags.StringVar(&opts.potionTable, "potion-table", "", "the potion bar's items (default: the shipped assets/potion_table.json)")
	flags.Func("save-at", "press Save to log, then Start, at the first look this many seconds into the frames", func(v string) error {
		seconds, err := strconv.ParseFloat(v, 64)
		if err != nil || !(seconds >= 0) {
			return &ErrUsage{Reason: "-save-at wants seconds, 0 or more"}
		}

		opts.save, opts.saveAt = true, seconds

		return nil
	})
	flags.Func("price", "a potion's price as ITEM=MESOS (repeat for more items)", func(v string) error {
		at := strings.LastIndexByte(v, '=')
		if at <= 0 {
			return &ErrUsage{Reason: "-price wants ITEM=MESOS"}
		}

		price, err := strconv.ParseInt(v[at+1:], 10, 64)
		if err != nil || price < 0 {
			return &ErrUsage{Reason: "-price wants a whole number of mesos, 0 or more"}
		}

		if opts.prices == nil {
			opts.prices = map[string]int64{}
		}

		opts.prices[v[:at]] = price

		return nil
	})

	var dirs []string

	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return options{}, &ErrUsage{Reason: err.Error()}
		}

		args = flags.Args()
		if len(args) == 0 {
			break
		}

		dirs = append(dirs, args[0])
		args = args[1:]
	}

	switch {
	case len(dirs) != 1:
		return options{}, &ErrUsage{Reason: "give one folder of frames"}
	case opts.insetTop < insetMeasured:
		return options{}, &ErrUsage{Reason: "-inset-top must not be negative"}
	case opts.scale < 0 || opts.limit < 0:
		return options{}, &ErrUsage{Reason: "-scale and -limit must not be negative"}
	}

	opts.dir = dirs[0]

	return opts, nil
}

// run replays the folder: one line per look and then the summary on out,
// the log on logTo.
func run(ctx context.Context, opts options, out, logTo io.Writer) (res result, err error) {
	logger := slog.New(logs.NewHandler(slog.NewTextHandler(logTo, &slog.HandlerOptions{Level: slog.LevelWarn})))

	data, err := asset("exp_font.json")
	if err != nil {
		return result{}, err
	}

	font, err := entity.ParseExpFont(data)
	if err != nil {
		return result{}, err
	}

	data, err = asset("fonts_v2/badge.json")
	if err != nil {
		return result{}, err
	}

	badgeDigits, err := entity.ParseBadgeFont(data)
	if err != nil {
		return result{}, err
	}

	data, err = asset("fonts_v2/mesos.json")
	if err != nil {
		return result{}, err
	}

	mesosDigits, err := entity.ParseGlyphFont(data)
	if err != nil {
		return result{}, err
	}

	data, err = asset("filter_bar.bar.png")
	if err != nil {
		return result{}, err
	}

	statusBar, err := entity.ParseFilterBar(data)
	if err != nil {
		return result{}, err
	}

	data, err = asset("party_shapes.json")
	if err != nil {
		return result{}, err
	}

	shape, err := entity.ParsePartyShape(data)
	if err != nil {
		return result{}, err
	}

	if len(opts.potionTable) != 0 {
		data, err = os.ReadFile(opts.potionTable)
		if err != nil {
			return result{}, &ErrAsset{Name: opts.potionTable, Err: err}
		}
	} else {
		data, err = asset("potion_table.json")
		if err != nil {
			return result{}, err
		}
	}

	table, err := entity.ParsePotionTable(data)
	if err != nil {
		return result{}, err
	}

	data, err = asset("fonts_v2/potion_count.json")
	if err != nil {
		return result{}, err
	}

	countDigits, err := entity.ParseGlyphFont(data)
	if err != nil {
		return result{}, err
	}

	data, err = asset("star_table.json")
	if err != nil {
		return result{}, err
	}

	stars, err := entity.ParseStarTable(data)
	if err != nil {
		return result{}, err
	}

	rules := domain.DefaultRules()
	rules.Window.InsetTop = opts.insetTop

	// outbound adapters
	scale := opts.scale
	if !(scale > 0) {
		scale, err = guessScale(rules, logger, opts.dir)
		if err != nil {
			return result{}, err
		}
	}

	frames, err := replay.NewAdapter(logger, opts.dir, replay.WithScale(scale), replay.WithLimit(opts.limit))
	if err != nil {
		return result{}, err
	}

	scratch, err := os.MkdirTemp("", "msct-replay-")
	if err != nil {
		return result{}, &ErrScratch{Err: err}
	}

	// A cleanup that fails is the error when nothing else failed, and is
	// logged when something did.
	defer func() {
		rmErr := os.RemoveAll(scratch)
		if rmErr == nil {
			return
		}

		if err == nil {
			res, err = result{}, &ErrScratch{Err: rmErr}

			return
		}

		logger.Warn("removing the replay's temporary folder failed", slog.String("error", rmErr.Error()))
	}()

	// The journal copies the log before the first change of a day: the
	// copies go the way of the database.
	sqliteAdapter, err := sqlite.NewAdapter(ctx, logger,
		sqlite.WithPath(filepath.Join(scratch, databaseFile)),
		sqlite.WithBackups(filepath.Join(scratch, backupsDir), backupsKept),
	)
	if err != nil {
		return result{}, err
	}

	defer func() {
		closeErr := sqliteAdapter.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			res, err = result{}, closeErr

			return
		}

		logger.Warn("closing the replay's database failed", slog.String("error", closeErr.Error()))
	}()

	answers, err := recorded(logger, opts)
	if err != nil {
		return result{}, err
	}

	var (
		windows  ports.Windows  = frames
		capture  ports.Capture  = frames
		clock    ports.Clock    = frames
		database ports.Database = sqliteAdapter
	)

	// domains
	levels := domain.NewLevels(rules, entity.DefaultLevels())
	gameWindow := domain.NewGameWindow(rules, windows, capture)
	exp := domain.NewExpReader(rules, font)
	levelBadge := domain.NewLevelBadge(rules, badgeDigits)
	filterWatch := domain.NewFilterWatch(rules, statusBar)
	mesosBox := domain.NewMesosBox(rules, mesosDigits)
	maps := domain.NewMaps(rules, entity.DefaultMaps())

	parts := []domain.ScreenOption{
		domain.WithLevelBadge(levelBadge), domain.WithFilterWatch(filterWatch), domain.WithMesos(mesosBox),
		domain.WithParty(domain.NewPartyBars(rules, shape)), domain.WithPotions(domain.NewPotionBar(rules, table, countDigits)),
		domain.WithStars(domain.NewUseTab(rules, stars, countDigits)),
	}

	if answers != nil {
		var recognizer ports.TextRecognizer = answers

		textReader := domain.NewTextReader(rules, recognizer)

		parts = append(parts,
			domain.WithMapName(domain.NewMapName(rules, textReader, maps)),
			domain.WithJobName(domain.NewJobName(rules, textReader, entity.DefaultJobs())))
	}

	screen := domain.NewScreen(rules, gameWindow, exp, levels, parts...)
	session := domain.NewSession(rules, levels, domain.WithMaps(maps), domain.WithPotionTable(table))
	session.SetPotions(true, opts.prices)
	// Counted, as the program's default settings count them.
	session.SetStars(true)
	journal := domain.NewJournal(rules, database)
	logbook := domain.NewLogbook(rules, database)
	board := domain.NewBoard()
	watch := domain.NewWatch(rules, screen, session, journal, board, nil) // a replay has no stored settings

	// inbound adapters
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var watching ports.Watcher = watcher.NewAdapter(logger, watcher.WithWatch(watch))

	if opts.save {
		watching = &saver{next: watching, board: board, out: out, logger: logger, after: opts.saveAt}
	}

	printer := headless.NewPrinter(watching, board, out, headless.WithEnd(frames.Ended, cancel))
	ngin := engine.NewLookEngine(printer, logger, engine.WithClock(clock), engine.WithoutPacing())

	// runtime
	if err := ngin.Submit(ctx, valobj.Command{Kind: valobj.CommandStart}); err != nil {
		return result{}, err
	}

	if err := ngin.Run(ctx); err != nil {
		return result{}, err
	}

	res = result{
		Summary:  printer.Summary(),
		Frames:   len(frames.Frames()),
		Scale:    scale,
		InsetTop: insetOf(rules, frames, scale),
	}

	fmt.Fprintf(out, "summary: frames=%d scale=%g inset_top=%d %s\n", res.Frames, res.Scale, res.InsetTop, res.Summary.String())

	// The engine has stopped and the journal has written what was open.
	// The context of the run is done by now, so the log is read under
	// one of its own.
	entries, err := logbook.Entries(context.WithoutCancel(ctx))
	if err != nil {
		return result{}, err
	}

	sort.SliceStable(entries, func(a, b int) bool { return entries[a].ID < entries[b].ID })

	res.Entries = entries

	for i := range entries {
		fmt.Fprintln(out, entryLine(&entries[i]))
	}

	if answers != nil {
		res.Text = textCount{Wired: true, Asked: answers.Asked(), Missed: answers.Missed(), Added: answers.Added()}

		fmt.Fprintf(out, "text: asked=%d missed=%d added=%d\n", res.Text.Asked, res.Text.Missed, res.Text.Added)

		if opts.recordText {
			if err := answers.Save(); err != nil {
				return result{}, err
			}
		}
	}

	return res, nil
}

// saver is a ports.Watcher that presses "Save to log" at the first look
// after seconds into the frames, then Start when the save stopped the
// session, and writes a "save:" line with what the log said about it.
// Everything else goes to next as it is.
type saver struct {
	next   ports.Watcher
	board  ports.Board
	out    io.Writer
	logger *slog.Logger
	after  float64

	// first is the first look's time, seen once a look was; done once the
	// save was pressed.
	first time.Time
	seen  bool
	done  bool
}

func (s *saver) ProcessLook(ctx context.Context, now time.Time) error {
	if !s.seen {
		s.first, s.seen = now, true
	}

	if !s.done && now.Sub(s.first).Seconds() >= s.after {
		s.done = true
		s.press(ctx, now)
	}

	return s.next.ProcessLook(ctx, now)
}

func (s *saver) ProcessCommand(ctx context.Context, cmd valobj.Command, now time.Time) error {
	return s.next.ProcessCommand(ctx, cmd, now)
}

func (s *saver) ProcessStop(ctx context.Context, now time.Time) error {
	return s.next.ProcessStop(ctx, now)
}

// press is the save and the Start after it. A command that fails is logged,
// as the engine logs one; the replay goes on.
func (s *saver) press(ctx context.Context, now time.Time) {
	started := false
	if snap := s.board.Snapshot(); snap != nil {
		started = snap.Started
	}

	err := s.next.ProcessCommand(ctx, valobj.Command{Kind: valobj.CommandSaveLog}, now)
	if err != nil {
		s.logger.WarnContext(ctx, "the save failed", slog.String("error", err.Error()))
	}

	note, stopped := "", false
	if snap := s.board.Snapshot(); snap != nil {
		note, stopped = snap.Journal.Note, started && !snap.Started
	}

	fmt.Fprintf(s.out, "save: at=%.1fs note=%s\n", now.Sub(s.first).Seconds(), strconv.Quote(note))

	if !stopped {
		return
	}

	if err := s.next.ProcessCommand(ctx, valobj.Command{Kind: valobj.CommandStart}, now); err != nil {
		s.logger.WarnContext(ctx, "the start after the save failed", slog.String("error", err.Error()))
	}
}

// recorded opens the recorded answers of the text recognizer: the file the
// command line names, or text.json beside the frames when it is there. It
// is nil when there is none and none is to be recorded: the replay then
// reads no text.
func recorded(logger *slog.Logger, opts options) (*textfile.Adapter, error) {
	path := opts.text
	if len(path) == 0 {
		path = filepath.Join(opts.dir, textFile)

		if _, err := os.Stat(path); err != nil && !opts.recordText {
			return nil, nil
		}
	}

	if !opts.recordText {
		return textfile.NewAdapter(logger, path)
	}

	var real ports.TextRecognizer = vision.NewAdapter(logger)

	return textfile.NewAdapter(logger, path, textfile.WithRecorder(real))
}

// entryLine is one line of the log as the replay prints it.
func entryLine(e *entity.Entry) string {
	estimated := ""
	if e.Estimated {
		estimated = "~"
	}

	return "entry: date=" + e.Date +
		" map=" + strconv.Quote(e.Map) +
		" level=" + strconv.Itoa(e.Level) +
		" job=" + strconv.Quote(e.Job) +
		" party=" + strconv.Itoa(e.Party) +
		" exp=" + estimated + strconv.FormatInt(e.Exp, 10) +
		" seconds=" + strconv.FormatFloat(e.Seconds, 'f', 1, 64) +
		" mesos=" + strconv.FormatInt(e.Mesos, 10)
}

// asset reads one embedded asset.
func asset(name string) ([]byte, error) {
	data, err := assets.FS.ReadFile(name)
	if err != nil {
		return nil, &ErrAsset{Name: name, Err: err}
	}

	return data, nil
}

// guessScale finds how many pixels a point of the captured window was: the
// first of 1, 2 and 3 at which the first picture is as large as a game
// resolution under a title bar. When none is, the pictures are taken as they
// are, at 1.
func guessScale(rules domain.Rules, logger *slog.Logger, dir string) (float64, error) {
	frames, err := replay.NewAdapter(logger, dir)
	if err != nil {
		return 0, err
	}

	size := frames.Size()
	area := domain.NewClientArea(rules)

	for s := 1; s <= 3; s++ {
		if _, ok := area.Measure(float64(size.X)/float64(s), float64(size.Y)/float64(s)); ok {
			return float64(s), nil
		}
	}

	return 1, nil
}

// insetOf is the rows of title bar the replay cut off each picture of the
// first picture's size.
func insetOf(rules domain.Rules, frames *replay.Adapter, scale float64) int {
	size := frames.Size()

	return domain.NewClientArea(rules).InsetTop(&valobj.Frame{Width: size.X, Height: size.Y, Scale: scale})
}
