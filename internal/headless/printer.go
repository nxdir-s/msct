// Package headless is msct without its overlay: a Printer that stands
// between the engine and the watcher and writes one line per look, so a
// session can be followed in a terminal. cmd/msct -headless uses it over
// the live game and tools/replay over a folder of captures.
package headless

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// unknown is what a line shows for a number that is not known yet.
const unknown string = "-"

// Summary is a headless run added up.
type Summary struct {
	// Looks is how many looks were taken, and Read how many of them ended
	// with an EXP reading on the board.
	Looks int
	Read  int
	// Failed is how many looks ended with an error worth logging. A line
	// that could not be written is not counted: it says nothing about the
	// game.
	Failed int
	// First and Last are the engine's times of the first and last look.
	First time.Time
	Last  time.Time
	// Final is the last Snapshot published, nil when there was none.
	Final *valobj.Snapshot
}

// String is the summary as one line.
func (s Summary) String() string {
	line := "looks=" + strconv.Itoa(s.Looks) + " read=" + strconv.Itoa(s.Read) + " failed=" + strconv.Itoa(s.Failed)

	if s.Final == nil {
		return line
	}

	f := s.Final

	return line +
		" gained=" + gained(f) +
		" levels=" + strconv.Itoa(f.LevelsGained) +
		" deaths=" + strconv.Itoa(f.Deaths) +
		" elapsed=" + f.Elapsed.Round(time.Millisecond).String() +
		" exp_hr=" + rate(f.ExpPerHour, f.ExpPerHourKnown) +
		" exp=" + exp(f) +
		" pct=" + percent(f) +
		" level=" + level(f) +
		" status=" + strconv.Quote(f.Status) +
		" mesos=" + mesos(f) +
		" mesos_gained=" + strconv.FormatInt(f.MesosGained, 10) +
		" mesos_hr=" + rate(f.MesosPerHour, f.MesosPerHourKnown) +
		" mesos_left_out=" + leftOut(f) +
		" map=" + name(f.Map) +
		" job=" + name(f.Job)
}

// Printer is a ports.Watcher that passes every call on to the next one and,
// after each look, writes what the Board then holds as one line:
//
//	time=12:00:01.500 status="Tracking · Lv 30" exp=68601 pct=71.68 level=30 gained=0 exp_hr=- exp_hr_5m=- to_level=- elapsed=0s detail="Tracking your EXP." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=- potion_cost=0 potions=- net=-
//
// time is the engine clock's time of the look. A number that is not known
// yet is "-". A number worked out from a percentage alone (a bar that shows
// no EXP number), and a level that was typed in or carried over, has "~" in
// front: "exp=~48807".
//
// The mesos fields come last, after detail, so the fields before them read
// as they did before mesos were counted: mesos is the count in the
// inventory ("-" until it was seen), mesos_gained what the session earned,
// mesos_hr and mesos_hr_5m the hourly rates over the session and over its
// last five minutes, mesos_left_out the mesos that came in and went out
// without being earned (at a shop, storage or trade, or while paused), and
// window the shop, storage or trade window that is open ("-": none).
//
// The map and the class come after them, and after those the party and the
// potions: party is the party size ("-" until read, "~" in front while the
// list cannot be read and the size is the one of a moment ago),
// potion_cost what the potions used cost at the prices set ("-": potions
// are not counted), potions the potions used ("-": none), net the mesos
// earned between the first and the latest inventory count less what the
// priced potions used over the same stretch cost while potions are counted,
// the mesos earned alone when none is priced or potions are not counted
// ("-" until the mesos count has started).
//
// Like every Watcher it is called from the engine goroutine only; Summary
// is for after the engine has stopped.
type Printer struct {
	next  ports.Watcher
	board ports.Board
	out   io.Writer

	// ended, when set, is asked after every look whether the run is over,
	// and stop is then called: a replay ends with its last frame.
	ended func() bool
	stop  func()

	sum Summary
}

// ErrLine is a look's line that the printer could not write. The engine
// logs it as it logs a failed look, and the run goes on.
type ErrLine struct {
	// Look is the look's own error, nil when the look went well.
	Look error
	// Err is the write's error.
	Err error
}

func (e *ErrLine) Error() string {
	msg := "the look's line could not be written"
	if e.Look != nil {
		msg = e.Look.Error() + "; its line could not be written either"
	}

	if e.Err == nil {
		return msg
	}

	return msg + ": " + e.Err.Error()
}

// Unwrap gives back the look's error first, then the write's, so errors.As
// finds either.
func (e *ErrLine) Unwrap() []error {
	errs := make([]error, 0, 2)
	if e.Look != nil {
		errs = append(errs, e.Look)
	}

	if e.Err != nil {
		errs = append(errs, e.Err)
	}

	return errs
}

// Option sets one optional part of a Printer.
type Option func(p *Printer)

// WithEnd makes the printer call stop after the first look for which ended
// is true. tools/replay passes the replay adapter's Ended and the cancel of
// the engine's context, so the run is as long as the folder.
func WithEnd(ended func() bool, stop func()) Option {
	return func(p *Printer) {
		p.ended, p.stop = ended, stop
	}
}

// NewPrinter returns a printer in front of next that reads board and writes
// to out.
func NewPrinter(next ports.Watcher, board ports.Board, out io.Writer, opts ...Option) *Printer {
	p := &Printer{next: next, board: board, out: out}

	for i := range opts {
		opts[i](p)
	}

	return p
}

// ProcessLook takes the look and writes its line. A look that shutdown cut
// short writes nothing. A line that cannot be written comes back as an
// *ErrLine, with the look's own error in it when the look failed too; the
// look is counted all the same, and the run goes on as it would have.
func (p *Printer) ProcessLook(ctx context.Context, now time.Time) error {
	err := p.next.ProcessLook(ctx, now)

	if ctx.Err() != nil {
		return err
	}

	if p.sum.Looks == 0 {
		p.sum.First = now
	}

	p.sum.Looks++
	p.sum.Last = now

	if err != nil {
		p.sum.Failed++
	}

	snap := p.board.Snapshot()
	if snap != nil {
		p.sum.Final = snap

		if snap.ExpRead {
			p.sum.Read++
		}

		if _, werr := fmt.Fprintln(p.out, Line(snap, now)); werr != nil {
			err = &ErrLine{Look: err, Err: werr}
		}
	}

	if p.ended != nil && p.stop != nil && p.ended() {
		p.stop()
	}

	return err
}

// ProcessCommand passes the command on.
func (p *Printer) ProcessCommand(ctx context.Context, cmd valobj.Command, now time.Time) error {
	err := p.next.ProcessCommand(ctx, cmd, now)

	if snap := p.board.Snapshot(); snap != nil {
		p.sum.Final = snap
	}

	return err
}

// ProcessStop passes the stop on.
func (p *Printer) ProcessStop(ctx context.Context, now time.Time) error {
	return p.next.ProcessStop(ctx, now)
}

// Summary is the run so far. Call it once the engine has stopped.
func (p *Printer) Summary() Summary {
	return p.sum
}

// Line is one Snapshot as a line of text, stamped with the time of its
// look.
func Line(s *valobj.Snapshot, now time.Time) string {
	return "time=" + now.Format("15:04:05.000") +
		" status=" + strconv.Quote(s.Status) +
		" exp=" + exp(s) +
		" pct=" + percent(s) +
		" level=" + level(s) +
		" gained=" + gained(s) +
		" exp_hr=" + rate(s.ExpPerHour, s.ExpPerHourKnown) +
		" exp_hr_5m=" + rate(s.ExpPerHourRecent, s.ExpPerHourRecentKnown) +
		" to_level=" + toLevel(s) +
		" elapsed=" + s.Elapsed.Round(100*time.Millisecond).String() +
		" detail=" + strconv.Quote(s.Detail) +
		" mesos=" + mesos(s) +
		" mesos_gained=" + strconv.FormatInt(s.MesosGained, 10) +
		" mesos_hr=" + rate(s.MesosPerHour, s.MesosPerHourKnown) +
		" mesos_hr_5m=" + rate(s.MesosPerHourRecent, s.MesosPerHourRecentKnown) +
		" mesos_left_out=" + leftOut(s) +
		" window=" + window(s) +
		" map=" + name(s.Map) +
		" job=" + name(s.Job) +
		" party=" + party(s) +
		" potion_cost=" + potionCost(s) +
		" potions=" + potions(s) +
		" net=" + net(s)
}

// party is the party size, "~" in front while it is held (the list cannot
// be read), "-" while it was not read.
func party(s *valobj.Snapshot) string {
	switch {
	case s.Party == 0:
		return unknown
	case s.PartyHeld:
		return estimate + strconv.Itoa(s.Party)
	default:
		return strconv.Itoa(s.Party)
	}
}

// net is the net mesos, "-" while they are not known.
func net(s *valobj.Snapshot) string {
	if !s.NetKnown {
		return unknown
	}

	return strconv.FormatInt(s.Net, 10)
}

// potionCost is what the potions used cost, "-" while potions are off.
func potionCost(s *valobj.Snapshot) string {
	if !s.PotionsOn {
		return unknown
	}

	return strconv.FormatInt(s.PotionCost, 10)
}

// potions is the potions used, in quotes ("Blue Potion x3, Red Potion
// x12"), "-" while none were or potions are off.
func potions(s *valobj.Snapshot) string {
	if !s.PotionsOn || len(s.Potions) == 0 {
		return unknown
	}

	text := ""

	for i := range s.Potions {
		if i != 0 {
			text += ", "
		}

		text += s.Potions[i].Item + " x" + strconv.Itoa(s.Potions[i].Count)
	}

	return strconv.Quote(text)
}

// name is a map or class name in quotes, or the sign for unknown while it
// was not read.
func name(text string) string {
	if len(text) == 0 {
		return unknown
	}

	return strconv.Quote(text)
}

// estimate marks a number that was worked out from a percentage alone, or a
// level that was not read: the overlay's approx sign, in plain ASCII.
const estimate string = "~"

func exp(s *valobj.Snapshot) string {
	if !s.ExpRead {
		return unknown
	}

	if s.PercentOnly {
		return estimate + strconv.FormatInt(s.Exp, 10)
	}

	return strconv.FormatInt(s.Exp, 10)
}

func gained(s *valobj.Snapshot) string {
	if s.ExpEstimated && s.ExpGained != 0 {
		return estimate + strconv.FormatInt(s.ExpGained, 10)
	}

	return strconv.FormatInt(s.ExpGained, 10)
}

func percent(s *valobj.Snapshot) string {
	if !s.ExpRead {
		return unknown
	}

	return strconv.FormatFloat(s.Percent, 'f', 2, 64)
}

func level(s *valobj.Snapshot) string {
	if s.Level == 0 {
		return unknown
	}

	if s.LevelEstimated {
		return estimate + strconv.Itoa(s.Level)
	}

	return strconv.Itoa(s.Level)
}

func mesos(s *valobj.Snapshot) string {
	if !s.MesosKnown {
		return unknown
	}

	return strconv.FormatInt(s.Mesos, 10)
}

// leftOut is the mesos that came in and went out without being earned, as
// "+in/-out".
func leftOut(s *valobj.Snapshot) string {
	return "+" + strconv.FormatInt(s.MesosLeftIn, 10) + "/-" + strconv.FormatInt(s.MesosLeftOut, 10)
}

func window(s *valobj.Snapshot) string {
	switch s.Window {
	case valobj.MoneyShop:
		return "shop"
	case valobj.MoneyStorage:
		return "storage"
	case valobj.MoneyTrade:
		return "trade"
	default:
		return unknown
	}
}

func rate(perHour float64, known bool) string {
	if !known {
		return unknown
	}

	return strconv.FormatFloat(perHour, 'f', 0, 64)
}

func toLevel(s *valobj.Snapshot) string {
	if s.ToLevel <= 0 {
		return unknown
	}

	return s.ToLevel.Round(time.Second).String()
}
