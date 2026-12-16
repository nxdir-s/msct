package headless

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeWatcher is the ports.Watcher behind the printer. Each look publishes
// the next of its snapshots on the board, as a Watch would.
type fakeWatcher struct {
	board *fakeBoard
	snaps []*valobj.Snapshot
	errs  []error

	calls []string
	looks int
}

func (f *fakeWatcher) ProcessLook(context.Context, time.Time) error {
	f.calls = append(f.calls, "look")

	if f.looks < len(f.snaps) {
		f.board.snap = f.snaps[f.looks]
	}

	var err error

	if f.looks < len(f.errs) {
		err = f.errs[f.looks]
	}

	f.looks++

	return err
}

func (f *fakeWatcher) ProcessCommand(_ context.Context, cmd valobj.Command, _ time.Time) error {
	f.calls = append(f.calls, "command "+cmd.Kind.String())
	f.board.snap = &valobj.Snapshot{Status: "after " + cmd.Kind.String()}

	return nil
}

func (f *fakeWatcher) ProcessStop(context.Context, time.Time) error {
	f.calls = append(f.calls, "stop")

	return &valobj.ErrPlatform{Op: "write log"}
}

// fakeBoard is a ports.Board holding one Snapshot.
type fakeBoard struct {
	snap *valobj.Snapshot
}

func (f *fakeBoard) Publish(s *valobj.Snapshot, _ *valobj.CaptureView) { f.snap = s }
func (f *fakeBoard) Snapshot() *valobj.Snapshot                        { return f.snap }
func (f *fakeBoard) Capture() *valobj.CaptureView                      { return nil }

// fakeWriter is an io.Writer that fails every write with err, and counts
// the writes.
type fakeWriter struct {
	err    error
	writes int
}

func (f *fakeWriter) Write([]byte) (int, error) {
	f.writes++

	return 0, f.err
}

// noMesos is the end of a line, and noMesosSum of a summary, of a session
// that never saw the mesos box.
const (
	noMesos    string = ` mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=-`
	noMesosSum string = ` mesos=- mesos_gained=0 mesos_hr=- mesos_left_out=+0/-0`
	// noMap is the fields Phase 7 put after the others, on a line and on
	// a summary, of a session whose map and class were not read.
	noMap string = ` map=- job=-`
	// noPotions is the fields Phase 8 put after those, on a line, of a
	// session that read no party size and counts no potions.
	noPotions string = ` party=- potion_cost=- potions=- net=-`
)

// The mesos fields of a line and of the summary.
func TestLineMesos(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 1, 500_000_000, time.UTC)
	before := `time=12:00:01.500 status="Tracking" exp=- pct=- level=- gained=0 exp_hr=- exp_hr_5m=- to_level=- elapsed=0s detail=""`

	tests := []struct {
		name string
		snap valobj.Snapshot
		want string
		sum  string
	}{
		{
			"the count seen, nothing earned yet",
			valobj.Snapshot{Status: "Tracking", Mesos: 318204, MesosKnown: true},
			` mesos=318204 mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=-`,
			` mesos=318204 mesos_gained=0 mesos_hr=- mesos_left_out=+0/-0`,
		},
		{
			"earning",
			valobj.Snapshot{
				Status: "Tracking", Mesos: 12400, MesosKnown: true, MesosGained: 2400,
				MesosPerHour: 43200.4, MesosPerHourKnown: true, MesosPerHourRecent: 51999.6, MesosPerHourRecentKnown: true,
			},
			` mesos=12400 mesos_gained=2400 mesos_hr=43200 mesos_hr_5m=52000 mesos_left_out=+0/-0 window=-`,
			` mesos=12400 mesos_gained=2400 mesos_hr=43200 mesos_left_out=+0/-0`,
		},
		{
			"at the shop, mesos left out both ways, spent more than earned",
			valobj.Snapshot{
				Status: "Tracking", Mesos: 7400, MesosKnown: true, MesosGained: -600, MesosPerHour: -1200, MesosPerHourKnown: true,
				MesosLeftIn: 3000, MesosLeftOut: 5000, Window: valobj.MoneyShop,
			},
			` mesos=7400 mesos_gained=-600 mesos_hr=-1200 mesos_hr_5m=- mesos_left_out=+3000/-5000 window=shop`,
			` mesos=7400 mesos_gained=-600 mesos_hr=-1200 mesos_left_out=+3000/-5000`,
		},
		{"storage", valobj.Snapshot{Status: "Tracking", Window: valobj.MoneyStorage}, ` mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=storage`, noMesosSum},
		{"a trade", valobj.Snapshot{Status: "Tracking", Window: valobj.MoneyTrade}, ` mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=trade`, noMesosSum},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, before+tt.want+noMap+noPotions, Line(&tt.snap, at))
			assert.Equal(t, `looks=1 read=0 failed=0 gained=0 levels=0 deaths=0 elapsed=0s exp_hr=- exp=- pct=- level=- status="Tracking"`+tt.sum+noMap,
				Summary{Looks: 1, Final: &tt.snap}.String())
		})
	}
}

func TestLine(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 1, 500_000_000, time.UTC)

	tests := []struct {
		name string
		snap valobj.Snapshot
		want string
	}{
		{
			"nothing known yet",
			valobj.Snapshot{Status: "Looking for the game", Detail: "MapleStory window not found."},
			`time=12:00:01.500 status="Looking for the game" exp=- pct=- level=- gained=0 exp_hr=- exp_hr_5m=- to_level=- elapsed=0s detail="MapleStory window not found."`,
		},
		{
			"the bar read, the session not started",
			valobj.Snapshot{Status: "Ready", Detail: "Ready.", ExpRead: true, Exp: 32813, Percent: 3.02, Level: 62},
			`time=12:00:01.500 status="Ready" exp=32813 pct=3.02 level=62 gained=0 exp_hr=- exp_hr_5m=- to_level=- elapsed=0s detail="Ready."`,
		},
		{
			"tracking",
			valobj.Snapshot{
				Status: "Tracking · Lv 30", Detail: "Tracking your EXP.", ExpRead: true, Exp: 68601, Percent: 71.6, Level: 30,
				ExpGained: 3470, Elapsed: 39*time.Second + 40*time.Millisecond,
				ExpPerHour: 320307.69, ExpPerHourKnown: true, ExpPerHourRecent: 335000.4, ExpPerHourRecentKnown: true,
				ToLevel: 19*time.Minute + 16*time.Second + 300*time.Millisecond,
			},
			`time=12:00:01.500 status="Tracking · Lv 30" exp=68601 pct=71.60 level=30 gained=3470 exp_hr=320308 exp_hr_5m=335000 to_level=19m16s elapsed=39s detail="Tracking your EXP."`,
		},
		{
			// What was worked out from a percentage alone is marked.
			"a bar with only a percentage, the level typed in",
			valobj.Snapshot{
				Status: "Tracking · Lv 30", Detail: "Tracking your EXP.", ExpRead: true, Exp: 48807, Percent: 51, Level: 30,
				PercentOnly: true, ExpEstimated: true, LevelEstimated: true, ExpGained: 957, Elapsed: 30 * time.Second,
			},
			`time=12:00:01.500 status="Tracking · Lv 30" exp=~48807 pct=51.00 level=~30 gained=~957 exp_hr=- exp_hr_5m=- to_level=- elapsed=30s detail="Tracking your EXP."`,
		},
		{
			// The number is back on the bar: what it shows is exact, what
			// was added up before stays an estimate.
			"the number back on the bar",
			valobj.Snapshot{Status: "Tracking · Lv 30", ExpRead: true, Exp: 48900, Percent: 51.09, Level: 30, ExpEstimated: true, ExpGained: 1050},
			`time=12:00:01.500 status="Tracking · Lv 30" exp=48900 pct=51.09 level=30 gained=~1050 exp_hr=- exp_hr_5m=- to_level=- elapsed=0s detail=""`,
		},
		{
			// A rate of zero that is known is a number, not a dash.
			"a known rate of nothing",
			valobj.Snapshot{Status: "Paused", ExpRead: true, Exp: 0, Percent: 0, Level: 1, ExpPerHourKnown: true, Elapsed: 90 * time.Second},
			`time=12:00:01.500 status="Paused" exp=0 pct=0.00 level=1 gained=0 exp_hr=0 exp_hr_5m=- to_level=- elapsed=1m30s detail=""`,
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			// The fields from before mesos were counted read as they did;
			// the mesos fields follow them.
			assert.Equal(t, tt.want+noMesos+noMap+noPotions, Line(&tt.snap, at))
		})
	}
}

func TestPrinterWritesOneLinePerLook(t *testing.T) {
	board := &fakeBoard{}
	failure := &valobj.ErrPlatform{Op: "window capture", Code: -3801}
	next := &fakeWatcher{
		board: board,
		snaps: []*valobj.Snapshot{
			{Status: "Reading your EXP bar"},
			{Status: "Tracking", ExpRead: true, Exp: 100, Percent: 1, Level: 5},
			{Status: "Can't read the screen", ExpRead: true, Exp: 100, Percent: 1, Level: 5},
			{Status: "Tracking", ExpRead: true, Exp: 150, Percent: 1.5, Level: 5, ExpGained: 50, Elapsed: 4500 * time.Millisecond},
		},
		errs: []error{nil, nil, failure, nil},
	}

	var out bytes.Buffer

	printer := NewPrinter(next, board, &out)

	var watcher ports.Watcher = printer

	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	// Before any look there is nothing to add up.
	assert.Equal(t, "looks=0 read=0 failed=0", printer.Summary().String())

	require.NoError(t, watcher.ProcessCommand(context.Background(), valobj.Command{Kind: valobj.CommandStart}, t0))
	assert.Empty(t, out.String(), "a command writes no line")

	for i := range 4 {
		err := watcher.ProcessLook(context.Background(), t0.Add(time.Duration(i)*1500*time.Millisecond))

		if i == 2 {
			assert.Same(t, failure, err, "the look's error goes on to the engine")
		} else {
			assert.NoError(t, err)
		}
	}

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")

	require.Len(t, lines, 4)
	assert.True(t, strings.HasPrefix(lines[0], `time=12:00:00.000 status="Reading your EXP bar" exp=- `), lines[0])
	assert.True(t, strings.HasPrefix(lines[1], `time=12:00:01.500 status="Tracking" exp=100 pct=1.00 level=5 `), lines[1])
	assert.True(t, strings.HasPrefix(lines[2], `time=12:00:03.000 status="Can't read the screen" `), lines[2])
	assert.True(t, strings.HasPrefix(lines[3], `time=12:00:04.500 status="Tracking" exp=150 pct=1.50 level=5 gained=50 `), lines[3])

	sum := printer.Summary()

	assert.Equal(t, 4, sum.Looks)
	assert.Equal(t, 3, sum.Read)
	assert.Equal(t, 1, sum.Failed)
	assert.Equal(t, t0, sum.First)
	assert.Equal(t, t0.Add(4500*time.Millisecond), sum.Last)
	assert.Same(t, next.snaps[3], sum.Final)
	assert.Equal(t, `looks=4 read=3 failed=1 gained=50 levels=0 deaths=0 elapsed=4.5s exp_hr=- exp=150 pct=1.50 level=5 status="Tracking"`+noMesosSum+noMap, sum.String())

	// A command after the last look is what the summary ends on.
	require.NoError(t, watcher.ProcessCommand(context.Background(), valobj.Command{Kind: valobj.CommandPause}, t0))
	assert.Equal(t, "after pause", printer.Summary().Final.Status)

	// The stop goes through, with its answer.
	var platform *valobj.ErrPlatform

	require.ErrorAs(t, watcher.ProcessStop(context.Background(), t0), &platform)
	assert.Equal(t, []string{"command start", "look", "look", "look", "look", "command pause", "stop"}, next.calls)
}

// A replay ends with its last frame: the printer stops the run after the
// look that used it up, and that look's line is still written.
func TestPrinterStopsTheRunWhenItHasEnded(t *testing.T) {
	board := &fakeBoard{}
	next := &fakeWatcher{board: board, snaps: []*valobj.Snapshot{{Status: "one"}, {Status: "two"}, {Status: "three"}}}

	var out bytes.Buffer

	stops := 0
	printer := NewPrinter(next, board, &out, WithEnd(func() bool { return next.looks >= 3 }, func() { stops++ }))

	for i := range 3 {
		require.NoError(t, printer.ProcessLook(context.Background(), time.Time{}))
		assert.Equal(t, i/2, stops, "look %d", i+1)
	}

	assert.Equal(t, 3, strings.Count(out.String(), "\n"))
	assert.Contains(t, out.String(), `status="three"`)
}

// A look that shutdown cut short says nothing about the game: no line, and
// it is not counted.
func TestPrinterWritesNothingForALookCutShort(t *testing.T) {
	board := &fakeBoard{snap: &valobj.Snapshot{Status: "from the look before"}}
	next := &fakeWatcher{board: board, errs: []error{context.Canceled}}

	var out bytes.Buffer

	printer := NewPrinter(next, board, &out)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, printer.ProcessLook(ctx, time.Time{}), context.Canceled)
	assert.Empty(t, out.String())
	assert.Zero(t, printer.Summary().Looks)
}

// Before the first Snapshot is published there is no line to write.
func TestPrinterWithAnEmptyBoard(t *testing.T) {
	board := &fakeBoard{}
	next := &fakeWatcher{board: board, snaps: []*valobj.Snapshot{nil}}

	var out bytes.Buffer

	printer := NewPrinter(next, board, &out)

	require.NoError(t, printer.ProcessLook(context.Background(), time.Time{}))
	assert.Empty(t, out.String())
	assert.Equal(t, 1, printer.Summary().Looks)
	assert.Nil(t, printer.Summary().Final)
}

// The map and the class come after every earlier field, in quotes when they
// were read.
func TestLineMapAndClass(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 1, 500_000_000, time.UTC)
	snap := valobj.Snapshot{Status: "Tracking", Map: "Mushroom Meadow II", Job: "Bandit"}

	line := Line(&snap, at)
	assert.True(t, strings.HasSuffix(line, ` window=- map="Mushroom Meadow II" job="Bandit"`+noPotions), line)
	assert.True(t, strings.HasPrefix(line, Line(&valobj.Snapshot{Status: "Tracking"}, at)[:len(line)-len(` map="Mushroom Meadow II" job="Bandit"`+noPotions)]),
		"the fields before them are what they were")

	sum := Summary{Looks: 1, Final: &snap}.String()
	assert.True(t, strings.HasSuffix(sum, ` mesos_left_out=+0/-0 map="Mushroom Meadow II" job="Bandit"`), sum)
}

// The party and the potions come after every earlier field, which read as
// they did before.
func TestLinePartyAndPotions(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 1, 500_000_000, time.UTC)
	plain := Line(&valobj.Snapshot{Status: "Tracking"}, at)
	before := plain[:len(plain)-len(noPotions)]

	tests := []struct {
		name string
		snap valobj.Snapshot
		want string
	}{
		{"alone, potions on, none used", valobj.Snapshot{Status: "Tracking", Party: 1, PotionsOn: true}, ` party=1 potion_cost=0 potions=- net=-`},
		{
			"a party of 4, priced potions used",
			valobj.Snapshot{
				Status: "Tracking", Party: 4, PotionsOn: true, PotionCost: 103, PotionCostKnown: true,
				Potions: []valobj.PotionUse{{Item: "Blue Potion", Count: 3, Price: 21}, {Item: "Red Potion", Count: 5, Price: 8}},
				Net:     16712, NetKnown: true,
			},
			` party=4 potion_cost=103 potions="Blue Potion x3, Red Potion x5" net=16712`,
		},
		{"the list covered: the size of a moment ago", valobj.Snapshot{Status: "Tracking", Party: 3, PartyHeld: true}, ` party=~3 potion_cost=- potions=- net=-`},
		{
			"spending more than earning",
			valobj.Snapshot{Status: "Tracking", PotionsOn: true, PotionCost: 900, Net: -625, NetKnown: true},
			` party=- potion_cost=900 potions=- net=-625`,
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, before+tt.want, Line(&tt.snap, at))
		})
	}
}

// A line that cannot be written is not dropped: the look returns it, with
// the look's own error first when the look failed too. The look is counted
// as before, and a replay still ends with its last frame.
func TestPrinterReturnsALineItCouldNotWrite(t *testing.T) {
	board := &fakeBoard{}
	failure := &valobj.ErrPlatform{Op: "window capture", Code: -3801}
	next := &fakeWatcher{
		board: board,
		snaps: []*valobj.Snapshot{{Status: "Tracking", ExpRead: true}, {Status: "Can't read the screen"}},
		errs:  []error{nil, failure},
	}
	broken := &valobj.ErrPlatform{Op: "write", Detail: "broken pipe"}
	out := &fakeWriter{err: broken}

	stops := 0
	printer := NewPrinter(next, board, out, WithEnd(func() bool { return next.looks >= 2 }, func() { stops++ }))

	t.Run("the write alone fails", func(t *testing.T) {
		err := printer.ProcessLook(context.Background(), time.Time{})

		var line *ErrLine

		require.ErrorAs(t, err, &line)
		assert.Nil(t, line.Look)
		assert.Same(t, broken, line.Err)
		assert.ErrorIs(t, err, broken)
		assert.Equal(t, "the look's line could not be written: write failed: broken pipe", err.Error())
		assert.Zero(t, stops)
	})

	t.Run("the look and the write both fail", func(t *testing.T) {
		err := printer.ProcessLook(context.Background(), time.Time{})

		var line *ErrLine

		require.ErrorAs(t, err, &line)
		assert.Same(t, failure, line.Look)
		assert.Same(t, broken, line.Err)
		assert.ErrorIs(t, err, failure)
		assert.ErrorIs(t, err, broken)
		assert.Equal(t, []error{failure, broken}, line.Unwrap(), "the look's error comes first")
		assert.Equal(t, "window capture failed (code -3801); its line could not be written either: write failed: broken pipe", err.Error())

		var platform *valobj.ErrPlatform

		require.ErrorAs(t, err, &platform)
		assert.Same(t, failure, platform, "errors.As finds the look's error before the write's")
		assert.Equal(t, 1, stops, "the run still ends with its last look")
	})

	assert.Equal(t, 2, out.writes)

	sum := printer.Summary()

	assert.Equal(t, 2, sum.Looks)
	assert.Equal(t, 1, sum.Read)
	assert.Equal(t, 1, sum.Failed, "only the look's own failure is counted")
	assert.Same(t, next.snaps[1], sum.Final)
}
