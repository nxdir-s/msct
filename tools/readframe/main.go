// Command readframe runs the readers on pictures of the game and prints
// what they read: one JSON object per file.
//
//	GOOS=darwin go run ./tools/readframe FILE... [-debug OUT.png] [-inset-top N] [-bands] [-no-thin] [-runs N] [-filtered] [-vision] [-text-debug DIR]
//
// It wires only the domain (the fonts and the status bar picture come from
// assets.FS), so it needs no game, no permission and no macOS. A picture is
// taken for the game's client area. For a capture of the whole window,
// -inset-top says how many rows at the top are title bar (56 for the
// owner's game in a window) and cuts them off. For a capture of the game in
// full screen on a taller display, -bands cuts off the black bands above
// and below the game's picture, as the program does (ClientArea.Bands);
// "bands" then says how many rows went, top and bottom.
//
// The EXP line is looked for as the look loop does. By its colours: the
// bottom strip first and the whole picture when the line is not there. When
// that gives no number that fits the EXP table, by its shape: the spots
// where the game draws the bar, then the bottom strip, then the whole
// picture. "finder" says which of the two found the line that was read.
//
// "filter" is what the filter probe makes of the status bar: the state a
// game standing still on this picture would settle on, and the probe's two
// measures. -filtered takes the filter for on whatever the probe says, for
// a picture that is only a part of the window. "level" is what the level
// badge left of the line reads, or why it reads nothing, and whether the
// name row under the class shows anything (never what).
//
// "mesos" is what the mesos reader makes of the whole picture, at the UI
// scales its height allows (the one the EXP digits say first): the number,
// or "not found" (no mesos box), or "unclear" (a box that does not read, or
// more than one); the boxes it found; and which shop, storage or trade
// window is open, if one is. A number comes with its scores: the scale the
// box was found at, whether its digits matched drawn block for block, the
// error of the worst digit and the lead of the least certain one, how many
// design pixels a comma took, and how many times every pixel of the picture
// was repeated when it was read at its own size for that (0: read as it is).
//
// "map" is the minimap's info box, found in the top left of the picture by
// its colour, the line of it that holds the map name, and the name; "job" is
// the class left of the EXP line. Both are text, which the program has
// macOS's Vision read: -vision asks it here too. Without the flag no text is
// read, and the objects say where the box and the lines are and why there
// is no text. "votes" of "tries" versions of the line gave the text.
// -text-debug DIR writes the two parts that are shown to Vision, and only
// those, as NAME.map.png (the info box) and NAME.job.png (the class word).
//
// "party" is the party size the party reader counts from the HP bars of
// the party list (1: alone), or "unclear"; "fallback" says the count is the
// bars' colours' at a UI scale too thin for the shape reader, and
// "colour_count" is that count beside it. It counts bars and never reads a
// name. "potions" is the potion bar: whether it was seen, its layout, UI
// size and scale, and each slot's item, kind and count (null: no count
// certain). With -debug a picture of the bar's slots alone goes beside the
// line's, as NAME.potions.png.
//
// "stars" is the throwing stars of the inventory's Use tab, read beside the
// inventory's own mesos box as the look loop reads them: the status (null
// when there was no box to read them beside, or a money window is open),
// why there is no answer, each star slot's index (row * 5 + column), kind
// and count, and the total. A full-screen capture needs -bands for the
// mesos box to be found, and so for the stars.
//
// -debug writes the part around the line, enlarged, with the boxes the
// reader worked from; with several files the name of each is added to OUT.
// -runs repeats the colour look and reports the median time (the first look
// also draws the digits it compares with).
//
// A picture whose pixels are repeated (a capture from a display with several
// pixels per point) is thinned to the game's own pixels first, as a look
// does, and "repeat" says by how much; -no-thin reads it as it is.
//
// Pictures of the owner's game show names: write a debug picture of one
// only under ./frames/.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nxdir-s/msct/assets"
	"github.com/nxdir-s/msct/internal/adapters/vision"
	"github.com/nxdir-s/msct/internal/core/domain"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
	"github.com/nxdir-s/msct/tools/internal/frames"
)

// ErrUsage is a command line the tool cannot run.
type ErrUsage struct {
	Reason string
}

func (e *ErrUsage) Error() string {
	return e.Reason + "\nusage: readframe FILE... [-debug OUT.png] [-inset-top N] [-bands] [-no-thin] [-runs N] [-filtered] [-vision] [-text-debug DIR]"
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
	files    []string
	debug    string
	insetTop int
	bands    bool
	noThin   bool
	runs     int
	filtered bool
	// vision reads the map name and the class with macOS's Vision, and
	// textDebug is the folder for pictures of the two parts shown to it.
	vision    bool
	textDebug string
}

// reader is the wired domain.
type reader struct {
	rules  domain.Rules
	exp    ports.ExpReader
	levels ports.Levels
	layout *domain.UILayout
	badge  ports.LevelBadge
	mesos  ports.MesosReader
	bar    *entity.FilterBar
	// party counts the party list, potions reads the potion bar, stars
	// the Use tab's throwing stars.
	party   ports.PartyReader
	potions ports.PotionReader
	stars   ports.StarReader
	// mapName and jobName read text: over no recognizer (nothing is
	// read) unless withText put one in.
	mapName ports.MapName
	jobName ports.JobName
}

// rectOut is a rectangle in the output.
type rectOut struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// layoutOut is where the line was found.
type layoutOut struct {
	Box         rectOut `json:"box"`
	GlyphHeight float64 `json:"glyph_height"`
	CenterY     float64 `json:"center_y"`
	ExpCells    int     `json:"exp_cells"`
	PctCells    int     `json:"pct_cells"`
	PercentOnly bool    `json:"percent_only"`
}

// scoresOut is how well the drawn font matched.
type scoresOut struct {
	Line  float64 `json:"line"`
	Digit float64 `json:"digit"`
	Lead  float64 `json:"lead"`
	Label float64 `json:"label"`
}

// timesOut is how long the look took, in milliseconds: Find and Read are
// the colour finder and the digit reader (the median of Runs), Filter, Shape,
// Level and Mesos the other parts, run once (Mesos is the search for a money
// window and the mesos box in the whole picture; the mesos object says each
// alone). Total is all of them.
type timesOut struct {
	Find   float64 `json:"find"`
	Read   float64 `json:"read"`
	Filter float64 `json:"filter"`
	Shape  float64 `json:"shape"`
	Level  float64 `json:"level"`
	Mesos  float64 `json:"mesos"`
	Total  float64 `json:"total"`
	Runs   int     `json:"runs"`
}

// mesosBoxOut is one mesos box found: where, and its number when it read.
type mesosBoxOut struct {
	Box   rectOut `json:"box"`
	Value *int64  `json:"value"`
}

// mesosScoresOut says how the number was read: the UI scale the box was
// found at, whether the digits matched drawn block for block, the error of
// the worst digit (0 is an exact match), how far the least certain digit
// is ahead of its runner-up, how many design pixels the comma takes between
// two digits, and how many times every pixel of the picture is repeated (0
// when it was read as it is).
type mesosScoresOut struct {
	Scale  float64 `json:"scale"`
	Block  bool    `json:"block"`
	Fit    float64 `json:"fit"`
	Lead   float64 `json:"lead"`
	Comma  float64 `json:"comma"`
	Repeat int     `json:"repeat"`
}

// mesosTimesOut is how long the two halves of the mesos look took, in
// milliseconds.
type mesosTimesOut struct {
	Window float64 `json:"window"`
	Read   float64 `json:"read"`
}

// mesosOut is what the mesos reader made of the picture. Value is null
// unless Status is "ok". Window is "shop", "storage" or "trade" when such a
// window is open.
type mesosOut struct {
	Value        *int64          `json:"value"`
	Status       string          `json:"status"`
	Window       string          `json:"window,omitempty"`
	Scales       []float64       `json:"scales"`
	Boxes        []mesosBoxOut   `json:"boxes"`
	Scores       *mesosScoresOut `json:"scores"`
	Milliseconds mesosTimesOut   `json:"ms"`
	// spot is where the box was read, for the stars; nil when it was not.
	spot *valobj.MesosSpot
}

// starsOut is what the Use tab reader made of the picture.
type starsOut struct {
	Status string        `json:"status"`
	Why    string        `json:"why,omitempty"`
	Slots  []starSlotOut `json:"slots"`
	Total  *int          `json:"total"`
}

// starSlotOut is one star slot of the Use tab.
type starSlotOut struct {
	Index int     `json:"index"`
	Kind  string  `json:"kind"`
	Count int     `json:"count"`
	Box   rectOut `json:"box"`
}

// filterOut is what the filter probe made of the picture. Match and Bright
// are null when the probe measured nothing (the interface is drawn 1:1, the
// UI size is Ideal, or the picture is no whole window). Blocky is true when
// the bar is drawn block for block at a whole scale (a 1:1 interface on a
// display with several pixels per point), which is never the filter.
type filterOut struct {
	State  string   `json:"state"`
	Forced bool     `json:"forced,omitempty"`
	Match  *float64 `json:"match"`
	Bright *float64 `json:"bright"`
	Blocky bool     `json:"blocky,omitempty"`
}

// levelOut is what the level badge read. Level is null when it read
// nothing, and Why says why. NameRow is true when the name row under the
// class shows something.
type levelOut struct {
	Level   *int   `json:"level"`
	Why     string `json:"why,omitempty"`
	NameRow bool   `json:"name_row"`
}

// result is one file's line of output. Exp and Pct are null when nothing
// was read (and Exp also on a bar that shows only the percentage).
type result struct {
	File     string  `json:"file"`
	Error    string  `json:"error,omitempty"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	InsetTop int     `json:"inset_top"`
	Bands    *[2]int `json:"bands,omitempty"`
	// Repeat is how the picture's pixels were repeated (times, and the
	// pixel the blocks are counted from) when it was read thinned; Width
	// and Height are then the thinned picture's.
	Repeat  *[3]int `json:"repeat,omitempty"`
	UIScale float64 `json:"ui_scale_from_height"`

	Found  bool       `json:"found"`
	Search string     `json:"search,omitempty"`
	Finder string     `json:"finder,omitempty"`
	Layout *layoutOut `json:"layout"`

	Read        bool       `json:"read"`
	Exp         *int64     `json:"exp"`
	Pct         *string    `json:"pct"`
	PercentOnly bool       `json:"percent_only"`
	Levels      []int      `json:"levels"`
	FitsTable   *bool      `json:"fits_table"`
	Digits      string     `json:"digits,omitempty"`
	Scores      *scoresOut `json:"scores"`
	Blur        *float64   `json:"blur"`
	Scale       *float64   `json:"fitted_scale"`

	Filter *filterOut `json:"filter"`
	Level  *levelOut  `json:"level"`
	Mesos  *mesosOut  `json:"mesos"`
	Map    *textOut   `json:"map"`
	Job    *textOut   `json:"job"`

	Milliseconds timesOut `json:"ms"`
	Debug        string   `json:"debug,omitempty"`

	Party   *partyOut   `json:"party"`
	Potions *potionsOut `json:"potions"`
	Stars   *starsOut   `json:"stars"`
}

func main() {
	opts, err := parse(os.Args[1:])
	if err == nil {
		err = run(opts)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "readframe: "+err.Error())
		os.Exit(1)
	}
}

// parse reads the command line. Flags may stand before, between or after the
// files.
func parse(args []string) (options, error) {
	var opts options

	flags := flag.NewFlagSet("readframe", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	flags.StringVar(&opts.debug, "debug", "", "write the line with its boxes to this PNG")
	flags.IntVar(&opts.insetTop, "inset-top", 0, "rows of title bar to cut off the top of each picture")
	flags.BoolVar(&opts.bands, "bands", false, "cut off the black bands above and below a full-screen game's picture")
	flags.BoolVar(&opts.noThin, "no-thin", false, "read a picture whose pixels are repeated as it is, not thinned to the game's own pixels")
	flags.IntVar(&opts.runs, "runs", 1, "times to repeat the look for the timing")
	flags.BoolVar(&opts.filtered, "filtered", false, "take the game's filter for on, whatever the probe says")
	flags.BoolVar(&opts.vision, "vision", false, "read the map name and the class with macOS's Vision")
	flags.StringVar(&opts.textDebug, "text-debug", "", "write the map's info box and the class word, as they are shown to Vision, into this folder")

	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return options{}, &ErrUsage{Reason: err.Error()}
		}

		args = flags.Args()
		if len(args) == 0 {
			break
		}

		opts.files = append(opts.files, args[0])
		args = args[1:]
	}

	if len(opts.files) == 0 {
		return options{}, &ErrUsage{Reason: "no file given"}
	}

	if opts.insetTop < 0 || opts.runs < 1 {
		return options{}, &ErrUsage{Reason: "-inset-top must not be negative and -runs must be at least 1"}
	}

	return opts, nil
}

// asset reads one embedded asset.
func asset(name string) ([]byte, error) {
	data, err := assets.FS.ReadFile(name)
	if err != nil {
		return nil, &ErrAsset{Name: name, Err: err}
	}

	return data, nil
}

// wire builds the domain: outbound adapters there are none, the fonts and
// the status bar picture come from the embedded assets.
func wire() (reader, error) {
	data, err := asset("exp_font.json")
	if err != nil {
		return reader{}, err
	}

	font, err := entity.ParseExpFont(data)
	if err != nil {
		return reader{}, err
	}

	data, err = asset("fonts_v2/badge.json")
	if err != nil {
		return reader{}, err
	}

	digits, err := entity.ParseBadgeFont(data)
	if err != nil {
		return reader{}, err
	}

	data, err = asset("fonts_v2/mesos.json")
	if err != nil {
		return reader{}, err
	}

	mesosDigits, err := entity.ParseGlyphFont(data)
	if err != nil {
		return reader{}, err
	}

	data, err = asset("filter_bar.bar.png")
	if err != nil {
		return reader{}, err
	}

	bar, err := entity.ParseFilterBar(data)
	if err != nil {
		return reader{}, err
	}

	data, err = asset("party_shapes.json")
	if err != nil {
		return reader{}, err
	}

	shape, err := entity.ParsePartyShape(data)
	if err != nil {
		return reader{}, err
	}

	data, err = asset("potion_table.json")
	if err != nil {
		return reader{}, err
	}

	table, err := entity.ParsePotionTable(data)
	if err != nil {
		return reader{}, err
	}

	data, err = asset("fonts_v2/potion_count.json")
	if err != nil {
		return reader{}, err
	}

	countDigits, err := entity.ParseGlyphFont(data)
	if err != nil {
		return reader{}, err
	}

	data, err = asset("star_table.json")
	if err != nil {
		return reader{}, err
	}

	stars, err := entity.ParseStarTable(data)
	if err != nil {
		return reader{}, err
	}

	rules := domain.DefaultRules()

	rd := reader{
		rules:   rules,
		exp:     domain.NewExpReader(rules, font),
		levels:  domain.NewLevels(rules, entity.DefaultLevels()),
		layout:  domain.NewUILayout(rules),
		badge:   domain.NewLevelBadge(rules, digits),
		mesos:   domain.NewMesosBox(rules, mesosDigits),
		bar:     bar,
		party:   domain.NewPartyBars(rules, shape),
		potions: domain.NewPotionBar(rules, table, countDigits),
		stars:   domain.NewUseTab(rules, stars, countDigits),
	}

	return rd.withText(nil), nil
}

func run(opts options) error {
	rd, err := wire()
	if err != nil {
		return err
	}

	if opts.vision {
		var recognizer ports.TextRecognizer = vision.NewAdapter(slog.New(slog.DiscardHandler))

		rd = rd.withText(recognizer)
	}

	out := json.NewEncoder(os.Stdout)
	failed := false

	for i := range opts.files {
		res := look(rd, opts, opts.files[i])
		failed = failed || len(res.Error) != 0

		if err := out.Encode(res); err != nil {
			return err
		}
	}

	if failed {
		os.Exit(1)
	}

	return nil
}

// look reads one file.
func look(rd reader, opts options, path string) result {
	res := result{File: path, InsetTop: opts.insetTop}

	whole, err := frames.LoadPNG(path)
	if err != nil {
		res.Error = err.Error()

		return res
	}

	frame, ok := pixel.View(whole, valobj.Rect{X: 0, Y: opts.insetTop, W: whole.Width, H: whole.Height - opts.insetTop})
	if !ok {
		res.Error = "nothing is left of the picture under -inset-top " + strconv.Itoa(opts.insetTop)

		return res
	}

	if opts.bands {
		band := domain.NewClientArea(rd.rules).Bands(frame)
		res.Bands = &[2]int{band.Y, frame.Height - band.Y - band.H}

		if cut, ok := pixel.View(frame, band); ok {
			frame = cut
		}
	}

	// A capture whose pixels are repeated is read thinned, as a look reads
	// it (domain.Screen).
	if !opts.noThin {
		if repeat, ok := domain.NewClientArea(rd.rules).Repeat(frame, valobj.Repeat{N: 1}); ok && repeat.Repeated() {
			frame = domain.Thinned(frame, repeat, nil)
			res.Repeat = &[3]int{repeat.N, repeat.X, repeat.Y}
		}
	}

	res.Width, res.Height = frame.Width, frame.Height
	res.UIScale = rd.layout.DefaultScale(frame.Height)

	var (
		lay     valobj.Layout
		reading valobj.ExpReading
		finds   []float64
		reads   []float64
	)

	for range opts.runs {
		started := time.Now()

		res.Search = "strip"
		lay, res.Found = rd.exp.Find(frame, rd.layout.SearchStrip(frame.Width, frame.Height))

		if !res.Found {
			res.Search = "whole"
			lay, res.Found = rd.exp.Find(frame, valobj.Rect{})
		}

		found := time.Now()

		if res.Found {
			reading, res.Read = rd.exp.Read(frame, lay)
		}

		finds = append(finds, float64(found.Sub(started).Microseconds())/1000)
		reads = append(reads, float64(time.Since(found).Microseconds())/1000)
	}

	res.Milliseconds = timesOut{Find: median(finds), Read: median(reads), Runs: opts.runs}

	if res.Read {
		res.Finder = domain.FinderColour
	}

	// The filter probe, told the UI size when the line's digit height
	// says which it is.
	started := time.Now()

	glyph := 0.0
	if res.Found {
		glyph = lay.GlyphHeight
	}

	res.Filter = rd.probe(frame, glyph, opts.filtered)
	filtered := res.Filter.State == valobj.FilterOn.String()
	res.Milliseconds.Filter = since(started)

	// The shape finder, when the colours gave no number that fits.
	started = time.Now()

	if !(res.Read && !reading.PercentOnly && rd.levels.Fits(reading.Exp, reading.Percent)) {
		found, ok := rd.shape(frame, filtered, res.Found && !lay.PercentOnly)

		// The same bar without a number the colours read: nothing to add.
		if ok && !(res.Read && found.lay.PercentOnly && found.lay.Box == lay.Box) {
			lay, reading = found.lay, found.reading
			res.Found, res.Read = true, true
			res.Search, res.Finder = found.search, domain.FinderShape
		}
	}

	res.Milliseconds.Shape = since(started)

	// The mesos, wherever in the picture the box is, with or without a
	// line.
	glyph = 0
	if res.Found {
		glyph = lay.GlyphHeight
	}

	res.Mesos = rd.readMesos(frame, glyph, filtered)
	res.Milliseconds.Mesos = round3(res.Mesos.Milliseconds.Window + res.Mesos.Milliseconds.Read)

	// The party list and the potion bar, as the look loop reads them once
	// it has the line (here with or without one). They are timed apart.
	potionDebug := ""
	if len(opts.debug) != 0 {
		potionDebug = strings.TrimSuffix(debugPath(opts.debug, path, len(opts.files) > 1), ".png") + ".potions.png"
	}

	res.Party = rd.readParty(frame, glyph, filtered, res.Filter.State != valobj.FilterUnknown.String())
	res.Potions = rd.readPotions(frame, glyph, filtered, potionDebug)
	res.Stars = rd.readStars(frame, res.Mesos, filtered)

	if !res.Found {
		res.Search = ""
		res.Milliseconds.Total = total(res.Milliseconds)
		res.Map, res.Job = &textOut{Why: whyNoLine}, &textOut{Why: whyNoLine}

		return res
	}

	// The level badge and the name row, left of the line.
	started = time.Now()
	res.Level = rd.level(frame, lay, filtered)
	res.Milliseconds.Level = since(started)
	res.Milliseconds.Total = total(res.Milliseconds)

	// The map name and the class: text, timed apart from the look (they
	// are read now and then, not at every look).
	textDebug := textDebugPath(opts.textDebug, path)
	res.Map = rd.readMap(frame, lay.GlyphHeight, textDebug)
	res.Job = rd.readJob(frame, valobj.PointF{X: float64(lay.Box.X), Y: lay.CenterY}, lay.GlyphHeight, textDebug)

	res.Layout = &layoutOut{
		Box:         rectOut{lay.Box.X, lay.Box.Y, lay.Box.W, lay.Box.H},
		GlyphHeight: lay.GlyphHeight,
		CenterY:     lay.CenterY,
		ExpCells:    len(lay.Exp),
		PctCells:    len(lay.Pct),
		PercentOnly: lay.PercentOnly,
	}
	res.PercentOnly = lay.PercentOnly

	// A try that got as far as a fit left its scores, read or not.
	if reading.Scale > 0 {
		res.Digits = reading.Digits
		res.Scores = &scoresOut{Line: round3(reading.Score), Digit: round3(reading.DigitScore), Lead: round3(reading.Lead), Label: round3(reading.LabelScore)}
		res.Blur = &reading.Blur
		res.Scale = &reading.Scale
	}

	if res.Read {
		pct := strconv.FormatFloat(reading.Percent, 'f', 2, 64)
		res.Pct = &pct

		if !reading.PercentOnly {
			res.Exp = &reading.Exp
			res.Levels = rd.levels.ForReading(reading.Exp, reading.Percent)
			fits := rd.levels.Fits(reading.Exp, reading.Percent)
			res.FitsTable = &fits
		}
	}

	if len(opts.debug) != 0 {
		target := debugPath(opts.debug, path, len(opts.files) > 1)

		if err := frames.SavePNG(target, debugPicture(frame, lay, reading)); err != nil {
			res.Error = err.Error()

			return res
		}

		res.Debug = target
	}

	return res
}

// shapeFound is a line the shape finder found and the digit reader read.
type shapeFound struct {
	lay     valobj.Layout
	reading valobj.ExpReading
	search  string
}

// shape looks for the line by its shape, as domain.Screen does: the spots
// where the bar should be, then the bottom strip; and last the whole
// picture, for a picture that is only the bar. It is true for a line that
// read: a number that fits the EXP table, or a percentage alone where the
// colour finder saw no number either (number says it did).
func (rd reader) shape(frame *valobj.Frame, filtered, number bool) (shapeFound, bool) {
	areas := rd.exp.Spots(frame.Width, frame.Height)
	spots := len(areas)
	areas = append(areas, rd.layout.SearchStrip(frame.Width, frame.Height), valobj.Rect{X: 0, Y: 0, W: frame.Width, H: frame.Height})

	for i := range areas {
		area := pixel.Clip(areas[i], frame.Width, frame.Height)
		if area.Empty() {
			continue
		}

		lay, ok := rd.exp.FindShape(frame, area, filtered)
		if !ok {
			continue
		}

		got, ok := rd.exp.Read(frame, lay)
		if !ok || got.Percent < 0 || got.Percent > 100 {
			continue
		}

		if got.PercentOnly && number {
			continue
		}

		if !got.PercentOnly && !rd.levels.Fits(got.Exp, got.Percent) {
			continue
		}

		search := "shape whole"

		switch {
		case i < spots:
			search = "shape spot"
		case i == spots:
			search = "shape strip"
		}

		return shapeFound{lay: lay, reading: got, search: search}, true
	}

	return shapeFound{}, false
}

// probe is what the filter probe settles on for a game standing still on
// frame: as many probes as the watch wants to agree, one probe interval
// apart. glyph is the EXP digit height, zero when no line was found.
func (rd reader) probe(frame *valobj.Frame, glyph float64, forced bool) *filterOut {
	watch := domain.NewFilterWatch(rd.rules, rd.bar)
	mode := valobj.UIModeUnknown

	if glyph > 0 {
		if known, ok := rd.layout.ModeFromGlyphHeight(glyph, frame.Height); ok {
			mode = known.Mode
		}
	}

	state := valobj.FilterUnknown
	now := time.Unix(0, 0)

	for range rd.rules.Filter.Votes {
		state = watch.Look(frame, mode, now)
		now = now.Add(time.Duration(rd.rules.Filter.EverySeconds * float64(time.Second)))
	}

	out := &filterOut{State: state.String()}

	if last, ok := watch.Last(); ok {
		match, bright := round3(last.Match), round3(last.Bright)
		out.Match, out.Bright = &match, &bright
		out.Blocky = watch.Blocky(frame, watch.ProbeBox(frame.Width, frame.Height))
	}

	if forced && state != valobj.FilterOn {
		out.State, out.Forced = valobj.FilterOn.String(), true
	}

	return out
}

// level reads the badge left of the line and looks whether the name row
// shows anything.
func (rd reader) level(frame *valobj.Frame, lay valobj.Layout, filtered bool) *levelOut {
	start := valobj.PointF{X: float64(lay.Box.X), Y: lay.CenterY}
	candidates := rd.layout.Candidates(frame.Height)
	scales := make([]float64, len(candidates))

	for i := range candidates {
		scales[i] = candidates[i].Scale
	}

	out := &levelOut{}

	look, ok := rd.badge.Read(frame, start, lay.GlyphHeight, scales, filtered)
	if ok {
		out.Level = &look.Level
	} else {
		out.Why = look.Why
	}

	_, out.NameRow = rd.badge.NamePrint(frame, start, lay.GlyphHeight)

	return out
}

// readMesos looks the whole picture over for a money window and the mesos
// box, as domain.Screen's scan does. glyph is the EXP digit height, zero
// when no line was found: the UI scale it says is tried first.
func (rd reader) readMesos(frame *valobj.Frame, glyph float64, filtered bool) *mesosOut {
	candidates := rd.layout.Candidates(frame.Height)
	scales := make([]float64, 0, len(candidates)+1)

	if glyph > 0 {
		if known, ok := rd.layout.ModeFromGlyphHeight(glyph, frame.Height); ok {
			scales = append(scales, known.Scale)
		}
	}

	for i := range candidates {
		sc := candidates[i].Scale

		if len(scales) != 0 && math.Abs(sc-scales[0]) <= rd.rules.Screen.MesosSameScale*sc {
			continue
		}

		scales = append(scales, sc)
	}

	out := &mesosOut{Scales: scales, Boxes: []mesosBoxOut{}}

	started := time.Now()
	out.Window = rd.mesos.Window(frame).String()
	out.Milliseconds.Window = since(started)

	started = time.Now()
	look := rd.mesos.Read(frame, valobj.Rect{}, scales, nil, filtered)
	out.Milliseconds.Read = since(started)

	out.Status = look.Status.String()

	for i := range look.Boxes {
		box := &look.Boxes[i]
		one := mesosBoxOut{Box: rectOut{box.Rect.X, box.Rect.Y, box.Rect.W, box.Rect.H}}

		if box.Read {
			one.Value = &box.Value
		}

		out.Boxes = append(out.Boxes, one)
	}

	if look.Status == valobj.LookOK {
		out.spot = &look.Spot
		out.Value = &look.Value
		out.Scores = &mesosScoresOut{
			Scale: look.Spot.Scale, Block: look.Spot.Block, Fit: round3(look.Fit), Lead: round3(look.Lead),
			Comma: look.Spot.Comma, Repeat: look.Spot.Repeat,
		}
	}

	return out
}

// readStars reads the Use tab beside the mesos box mesos read, as the look
// loop does: only on the inventory's own box (the reader says so for
// another) and with no money window open. Nil when there is no box.
func (rd reader) readStars(frame *valobj.Frame, mesos *mesosOut, filtered bool) *starsOut {
	if mesos.spot == nil || mesos.Window != valobj.MoneyNone.String() {
		return nil
	}

	look := rd.stars.Read(frame, *mesos.spot, filtered)
	out := &starsOut{Status: look.Status.String(), Why: look.Why, Slots: []starSlotOut{}}

	for i := range look.Slots {
		s := &look.Slots[i]
		out.Slots = append(out.Slots, starSlotOut{Index: s.Index, Kind: s.Kind, Count: s.Count, Box: rectOut{s.Rect.X, s.Rect.Y, s.Rect.W, s.Rect.H}})
	}

	if look.Status == valobj.LookOK {
		out.Total = &look.Total
	}

	return out
}

// since is the milliseconds since started.
func since(started time.Time) float64 {
	return round3(float64(time.Since(started).Microseconds()) / 1000)
}

// total is the sum of a look's parts.
func total(ms timesOut) float64 {
	return round3(ms.Find + ms.Read + ms.Filter + ms.Shape + ms.Level + ms.Mesos)
}

// debugPath is where a file's debug picture goes: out itself for a single
// file, and out with the file's name added for several.
func debugPath(out, file string, several bool) string {
	if !several {
		return out
	}

	ext := filepath.Ext(out)
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))

	return strings.TrimSuffix(out, ext) + "-" + name + ext
}

// median is the middle of values (the mean of the middle two), zero for
// none.
func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}

	sorted := slices.Clone(values)
	slices.Sort(sorted)

	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}

	return (sorted[mid-1] + sorted[mid]) / 2
}

// round3 rounds a score or a time to three decimals for the output.
func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}
