package overlay

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// A whole number with thousands separators, rounded half to even.
func TestFmtNum(t *testing.T) {
	tests := []struct {
		n    float64
		want string
	}{
		{0, "0"},
		{7, "7"},
		{999, "999"},
		{1000, "1,000"},
		{15429.4, "15,429"},
		{15429.6, "15,430"},
		{0.5, "0"},
		{1.5, "2"},
		{2.5, "2"},
		{1234567, "1,234,567"},
		{2147483647, "2,147,483,647"},
		{-1234.4, "-1,234"},
		{-999, "-999"},
	}

	for i := range tests {
		assert.Equal(t, tests[i].want, fmtNum(tests[i].n), "%v", tests[i].n)
	}
}

// A big number shortened to two decimals and a letter.
func TestFmtShort(t *testing.T) {
	tests := []struct {
		n    float64
		want string
	}{
		{0, "0"},
		{999, "999"},
		{1000, "1.00K"},
		{6429, "6.43K"},
		{999_999, "1000.00K"},
		{1_000_000, "1.00M"},
		{1_234_567, "1.23M"},
		{2_147_483_647, "2.15B"},
		{3.5e12, "3.50T"},
		{-45_600, "-45.60K"},
	}

	for i := range tests {
		assert.Equal(t, tests[i].want, fmtShort(tests[i].n), "%v", tests[i].n)
	}
}

// The approx sign only for an estimate, and a number
// too long for its box shortened.
func TestApproxNum(t *testing.T) {
	assert.Equal(t, "15,429", approxNum(15429, false))
	assert.Equal(t, "≈15,429", approxNum(15429, true))
	assert.Equal(t, "≈9,999,999", approxNum(9_999_999, true))
	assert.Equal(t, "≈10.00M", approxNum(10_000_000, true))
	assert.Equal(t, "99,999,999", approxNum(99_999_999, false), "a read number is never shortened")
	assert.Equal(t, "≈100.00M", approxNum(99_999_999, true))
}

// A time to wait, the way people say it.
func TestFmtEta(t *testing.T) {
	tests := []struct {
		seconds float64
		want    string
		ok      bool
	}{
		{0, "under 1 min", true},
		{59.9, "under 1 min", true},
		{60, "1 min", true},
		{36*60 + 59, "36 min", true},
		{3600, "1 h 00 min", true},
		{2*3600 + 5*60, "2 h 05 min", true},
		{99*3600 + 59*60, "99 h 59 min", true},
		{100 * 3600, "", false},
		{-1, "", false},
		{math.NaN(), "", false},
	}

	for i := range tests {
		got, ok := fmtEta(tests[i].seconds)
		assert.Equal(t, tests[i].ok, ok, "%v", tests[i].seconds)
		assert.Equal(t, tests[i].want, got, "%v", tests[i].seconds)
	}
}

// A length of time as a clock.
func TestFmtDur(t *testing.T) {
	assert.Equal(t, "0:00:00", fmtDur(0))
	assert.Equal(t, "0:00:59", fmtDur(59.9))
	assert.Equal(t, "0:25:07", fmtDur(25*60+7))
	assert.Equal(t, "1:00:00", fmtDur(3600))
	assert.Equal(t, "99:00:00", fmtDur(99*3600))
	assert.Equal(t, dash, fmtDur(99*3600+1))
	assert.Equal(t, dash, fmtDur(-1))
	assert.Equal(t, dash, fmtDur(math.NaN()))

	assert.Equal(t, "61.0%", fmtPercent(61.02, 1))
	assert.Equal(t, "61.02%", fmtPercent(61.02, 2))
	assert.Equal(t, "0.0%", fmtPercent(0, 1))
}

// Before the engine has looked at anything there is a card all the same.
func TestCardOfNothing(t *testing.T) {
	card := NewCard(nil)

	assert.Equal(t, valobj.StateWaiting, card.State)
	assert.Equal(t, "Starting", card.Status)
	assert.Equal(t, dash, card.Rate)
	assert.False(t, card.RateKnown)
	assert.Equal(t, TrendNone, card.Trend)
	assert.Equal(t, "", card.TrendText)
	assert.Equal(t, dash, card.Recent)
	assert.Equal(t, "", card.Percent)
	assert.Zero(t, card.Fraction)
	assert.Equal(t, "", card.Level)
	assert.Equal(t, "", card.Eta)
	assert.Equal(t, dash, card.ToLevel)
	assert.Equal(t, "NEXT LEVEL", card.NextCaption)
	assert.Equal(t, "to next level", card.ToLevelCaption)
	assert.Equal(t, dash, card.RateShort)
	assert.Equal(t, "0", card.Gained)
	assert.Equal(t, "0:00:00", card.Elapsed)
	assert.Equal(t, dash, card.PercentPerHour)
	assert.Equal(t, dash, card.Current)
	assert.Equal(t, "0", card.Levels)
	assert.Equal(t, "0", card.Deaths)
	assert.Equal(t, "Start", card.Button)
	assert.Equal(t, kit.IconPlay, card.ButtonIcon)
	assert.True(t, card.ButtonPrimary)
}

func TestCardOfATrackingSession(t *testing.T) {
	card := NewCard(tracking())

	assert.Equal(t, valobj.StateTracking, card.State)
	assert.Equal(t, "Tracking · Lv 27", card.Status)
	assert.Equal(t, "Reading the EXP bar once a second.", card.Detail)
	assert.Equal(t, "15,429", card.Rate)
	assert.Equal(t, "15.4K", card.RateShort)
	assert.True(t, card.RateKnown)
	assert.Equal(t, TrendUp, card.Trend)
	assert.Equal(t, "12%  vs 5 min", card.TrendText)
	assert.Equal(t, "17,321", card.Recent)
	assert.Equal(t, "61.02%", card.Percent)
	assert.InDelta(t, 0.6102, card.Fraction, 1e-9)
	assert.Equal(t, "LV 27", card.Level)
	assert.Equal(t, "Lv 28 in 1 h 26 min", card.Eta)
	assert.Equal(t, "1 h 26 min", card.ToLevel)
	assert.Equal(t, "TO LV 28", card.NextCaption)
	assert.Equal(t, "to LV 28", card.ToLevelCaption)
	assert.Equal(t, "6.43K", card.Gained)
	assert.Equal(t, "0:25:07", card.Elapsed)
	assert.Equal(t, "24.24%", card.PercentPerHour)
	assert.Equal(t, "38,849 [61.02%]", card.Current)
	assert.Equal(t, "Pause", card.Button)
	assert.Equal(t, kit.IconPause, card.ButtonIcon)
	assert.False(t, card.ButtonPrimary, "quiet while the session runs")
}

func TestCardTrend(t *testing.T) {
	tests := []struct {
		name   string
		rate   float64
		recent float64
		known  bool
		trend  Trend
		text   string
	}{
		{"faster", 10000, 12340, true, TrendUp, "23%  vs 5 min"},
		{"slower", 10000, 8000, true, TrendDown, "20%  vs 5 min"},
		{"just faster", 10000, 10060, true, TrendUp, "1%  vs 5 min"},
		{"barely faster", 10000, 10049, true, TrendSteady, "steady  vs 5 min"},
		{"barely slower", 10000, 9951, true, TrendSteady, "steady  vs 5 min"},
		{"just slower", 10000, 9940, true, TrendDown, "1%  vs 5 min"},
		{"no recent rate yet", 10000, 12000, false, TrendNone, ""},
		{"nothing gained lately", 10000, 0, true, TrendNone, ""},
		{"no session rate", 0, 500, true, TrendNone, ""},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			snap := tracking()
			snap.ExpPerHour, snap.ExpPerHourRecent, snap.ExpPerHourRecentKnown = tt.rate, tt.recent, tt.known

			card := NewCard(snap)
			assert.Equal(t, tt.trend, card.Trend)
			assert.Equal(t, tt.text, card.TrendText)
		})
	}
}

// The card's row of the last five minutes: the rate in three figures, and
// the trend decided on the whole percentage it shows, so never "▲ 0%".
func TestCardRecent(t *testing.T) {
	tests := []struct {
		name      string
		rate      float64
		rateKnown bool
		recent    float64
		known     bool
		estimated bool
		short     string
		trend     Trend
		text      string
	}{
		{"not known yet", 10000, true, 12000, false, false, dash, TrendNone, ""},
		{"rising", 10000, true, 12340, true, false, "12.3K", TrendUp, "▲ 23%"},
		{"falling", 10000, true, 8000, true, false, "8.00K", TrendDown, "▼ 20%"},
		{"steady", 10000, true, 10049, true, false, "10.0K", TrendSteady, "steady"},
		{"steady, a little slower", 10000, true, 9951, true, false, "9.95K", TrendSteady, "steady"},
		{"exactly the same", 10000, true, 10000, true, false, "10.0K", TrendSteady, "steady"},
		{"half a percent faster rounds up", 10000, true, 10050, true, false, "10.1K", TrendUp, "▲ 1%"},
		{"half a percent slower rounds down", 10000, true, 9950, true, false, "9.95K", TrendDown, "▼ 1%"},
		{"nothing gained lately", 10000, true, 0, true, false, "0", TrendNone, ""},
		{"nothing gained lately, estimated", 10000, true, 0, true, true, "0", TrendNone, ""},
		{"estimated", 10000, true, 12340, true, true, "≈12.3K", TrendUp, "▲ 23%"},
		{"no session rate", 0, true, 500, true, false, "500", TrendNone, ""},
		{"the session rate not known", 10000, false, 500, true, false, "500", TrendNone, ""},
		{"big", 1_240_000, true, 1_380_000, true, false, "1.38M", TrendUp, "▲ 11%"},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			snap := tracking()
			snap.ExpPerHour, snap.ExpPerHourKnown = tt.rate, tt.rateKnown
			snap.ExpPerHourRecent, snap.ExpPerHourRecentKnown = tt.recent, tt.known
			snap.ExpEstimated = tt.estimated

			card := NewCard(snap)
			assert.Equal(t, tt.short, card.RecentShort)
			assert.Equal(t, tt.known, card.RecentKnown)
			assert.Equal(t, tt.trend, card.RecentTrend)
			assert.Equal(t, tt.text, card.RecentTrendText)
			assert.NotContains(t, card.RecentTrendText, " 0%")
		})
	}

	// The chip keeps its own words and its own edge.
	snap := tracking()
	snap.ExpPerHour, snap.ExpPerHourRecent = 10000, 12340
	card := NewCard(snap)
	assert.Equal(t, "23%  vs 5 min", card.TrendText)
	assert.Equal(t, TrendUp, card.Trend)

	// Nothing read yet: a dash, not known.
	first := NewCard(nil)
	assert.Equal(t, dash, first.RecentShort)
	assert.False(t, first.RecentKnown)
	assert.Equal(t, TrendNone, first.RecentTrend)
}

// What is not known is a dash, never a zero that looks like a reading.
func TestCardUnknownValues(t *testing.T) {
	snap := &valobj.Snapshot{State: valobj.StateReady, Status: "Ready", Detail: "Press Start."}
	card := NewCard(snap)

	assert.Equal(t, dash, card.Rate)
	assert.Equal(t, dash, card.Recent)
	assert.Equal(t, dash, card.ToLevel)
	assert.Equal(t, dash, card.Current)
	assert.Equal(t, dash, card.PercentPerHour)
	assert.Equal(t, "", card.Percent)
	assert.Equal(t, "", card.Eta)

	// A level without a time to the next one.
	snap.Level, snap.ExpRead, snap.Exp, snap.Percent = 27, true, 100, 0.16
	card = NewCard(snap)
	assert.Equal(t, "Lv 27", card.Eta)
	assert.Equal(t, "LV 27", card.Level)
	assert.Equal(t, dash, card.ToLevel)
	assert.Equal(t, "0.16%", card.Percent)
	assert.Equal(t, "to LV 28", card.ToLevelCaption, "the level is known, the time is not")
	assert.Equal(t, "100 [0.16%]", card.Current)

	// A time too far off to say is no time.
	snap.ToLevel = 200 * time.Hour
	card = NewCard(snap)
	assert.Equal(t, "Lv 27", card.Eta)
	assert.Equal(t, dash, card.ToLevel)

	// A time without a level (the EXP table does not know the number).
	snap.Level, snap.ToLevel = 0, 30*time.Minute
	card = NewCard(snap)
	assert.Equal(t, "", card.Eta)
	assert.Equal(t, "30 min", card.ToLevel)
	assert.Equal(t, "NEXT LEVEL", card.NextCaption)
	assert.Equal(t, "to next level", card.ToLevelCaption)

	// A rate without the level's size: no % per hour.
	snap.ExpPerHourKnown, snap.ExpPerHour = true, 5000
	card = NewCard(snap)
	assert.Equal(t, "5,000", card.Rate)
	assert.Equal(t, "5.00K", card.RateShort)
	assert.Equal(t, dash, card.PercentPerHour)

	// A percentage off the scale does not push the bar out of its track.
	snap.Percent = 140
	assert.Equal(t, 1.0, NewCard(snap).Fraction)
}

// Numbers worked out from a percentage alone carry the approx sign.
func TestCardEstimated(t *testing.T) {
	snap := tracking()
	snap.ExpEstimated, snap.PercentOnly = true, true
	snap.ExpGained, snap.LevelsGained = 1_234_567, 2
	snap.ExpPerHour = 12_345_678

	card := NewCard(snap)
	assert.Equal(t, "≈12.35M", card.Rate)
	assert.Equal(t, "≈12.3M", card.RateShort)
	assert.Equal(t, "≈17,321", card.Recent)
	assert.Equal(t, "≈1.23M  (+2 lvl)", card.Gained)
	assert.Equal(t, "≈38,849 [61.02%]", card.Current)
	assert.Equal(t, "2", card.Levels)
	assert.Equal(t, "LV 27", card.Level, "the level was read from the badge")
	assert.False(t, card.LevelNeeded)

	// The bar shows its number again: what it shows now is exact, what
	// the session added up stays an estimate.
	snap.PercentOnly = false

	card = NewCard(snap)
	assert.Equal(t, "≈12.35M", card.Rate)
	assert.Equal(t, "≈1.23M  (+2 lvl)", card.Gained)
	assert.Equal(t, "38,849 [61.02%]", card.Current)

	// A level that was typed in or carried over, not read.
	snap.PercentOnly, snap.LevelEstimated = true, true

	card = NewCard(snap)
	assert.Equal(t, "LV ≈27", card.Level)
	assert.Equal(t, "Lv 28 in 1 h 26 min", card.Eta)
	assert.Equal(t, "TO LV 28", card.NextCaption)
	assert.Equal(t, "to LV 28", card.ToLevelCaption, "the next level is said without the sign")

	snap.ToLevel = 0
	assert.Equal(t, "Lv ≈27", NewCard(snap).Eta)

	// Nothing gained yet is nothing estimated.
	snap.ExpGained, snap.LevelsGained = 0, 0
	assert.Equal(t, "0", NewCard(snap).Gained)

	// Nothing estimated: no sign anywhere.
	card = NewCard(tracking())
	assert.NotContains(t, card.Rate+card.RateShort+card.Recent+card.Gained+card.Current+card.Level+card.Eta, approx)

	// The level is asked for.
	asked := &valobj.Snapshot{State: valobj.StateWaiting, Status: "Tracking", LevelNeeded: true}
	assert.True(t, NewCard(asked).LevelNeeded)
}

// The button says what pressing it does.
func TestCardButton(t *testing.T) {
	tests := []struct {
		name    string
		started bool
		state   valobj.SessionState
		text    string
		icon    kit.Icon
		primary bool
	}{
		{"nothing started", false, valobj.StateReady, "Start", kit.IconPlay, true},
		{"still looking for the game", false, valobj.StateWaiting, "Start", kit.IconPlay, true},
		{"running", true, valobj.StateTracking, "Pause", kit.IconPause, false},
		{"standing still by itself", true, valobj.StatePaused, "Pause", kit.IconPause, false},
		{"paused by the player", false, valobj.StatePaused, "Resume", kit.IconPlay, true},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			card := NewCard(&valobj.Snapshot{Started: tt.started, State: tt.state})
			assert.Equal(t, tt.text, card.Button)
			assert.Equal(t, tt.icon, card.ButtonIcon)
			assert.Equal(t, tt.primary, card.ButtonPrimary)
		})
	}
}

// Two Snapshots that read the same give the same Card: that is how the
// overlay knows it has nothing to draw.
func TestCardsCompare(t *testing.T) {
	a, b := tracking(), tracking()
	b.ExpPerHour += 0.05
	b.Elapsed += 300 * time.Millisecond

	assert.Equal(t, NewCard(a), NewCard(b))
	assert.True(t, NewCard(a) == NewCard(b))

	b.Elapsed += time.Second
	assert.NotEqual(t, NewCard(a), NewCard(b))
}

// The mesos on the card: the rates shortened, the count with what was
// earned, what was left out both ways, and the question for the inventory
// until the count was read once, and while the session runs until it was
// read since Start.
func TestNewCardMesos(t *testing.T) {
	card := NewCard(&valobj.Snapshot{State: valobj.StateTracking, Started: true})

	assert.True(t, card.MesosAsk, "the count was never read")
	assert.Equal(t, dash, card.Mesos)
	assert.Equal(t, dash, card.MesosRecent)
	assert.Equal(t, dash, card.MesosCount)
	assert.Equal(t, "none", card.MesosLeftOut)

	card = NewCard(&valobj.Snapshot{State: valobj.StateTracking, Started: true, Mesos: 318204, MesosKnown: true})
	assert.False(t, card.MesosAsk, "started, the clock not run yet: the count read is enough for now")

	card = NewCard(&valobj.Snapshot{State: valobj.StateTracking, Started: true, Elapsed: time.Second, Mesos: 318204, MesosKnown: true})
	assert.True(t, card.MesosAsk, "read before the clock ran only: the mesos and the net start from a count after it")

	card = NewCard(&valobj.Snapshot{State: valobj.StateReady, Mesos: 318204, MesosKnown: true})
	assert.False(t, card.MesosAsk, "not started: the count read is enough")

	card = NewCard(&valobj.Snapshot{State: valobj.StateTracking, Started: true, Mesos: 318204, MesosKnown: true, MesosStarted: true})

	assert.False(t, card.MesosAsk)
	assert.Equal(t, dash, card.Mesos, "no rate yet")
	assert.Equal(t, dash, card.MesosRecent)
	assert.Equal(t, "318,204  (+0)", card.MesosCount)

	card = NewCard(&valobj.Snapshot{
		State: valobj.StateTracking, Started: true, Mesos: 1284053, MesosKnown: true, MesosGained: 2400,
		MesosPerHour: 43200.4, MesosPerHourKnown: true, MesosPerHourRecent: 1519000, MesosPerHourRecentKnown: true,
		MesosLeftIn: 3000, MesosLeftOut: 1250000,
	})

	assert.Equal(t, "43.2K", card.Mesos)
	assert.Equal(t, "1.52M", card.MesosRecent)
	assert.Equal(t, "1,284,053  (+2.40K)", card.MesosCount)
	assert.Equal(t, "+3.00K / -1.25M", card.MesosLeftOut)

	// Spent more than earned: the rate and the gain are below zero.
	card = NewCard(&valobj.Snapshot{
		State: valobj.StateTracking, Started: true, Mesos: 7400, MesosKnown: true, MesosGained: -600,
		MesosPerHour: -1200, MesosPerHourKnown: true, MesosLeftOut: 500,
	})

	assert.Equal(t, "-1.20K", card.Mesos)
	assert.Equal(t, "7,400  (-600)", card.MesosCount)
	assert.Equal(t, "+0 / -500", card.MesosLeftOut)

	// Two snapshots that differ only in their mesos give different cards,
	// so the overlay draws again.
	a := NewCard(&valobj.Snapshot{Mesos: 100, MesosKnown: true})
	b := NewCard(&valobj.Snapshot{Mesos: 101, MesosKnown: true})
	assert.NotEqual(t, a, b)
}

// The map, the class, the two switches and the head of the log panel on
// the Card.
func TestNewCardMapClassAndLog(t *testing.T) {
	tests := []struct {
		name string
		snap valobj.Snapshot
		want Card
	}{
		{
			name: "nothing read",
			snap: valobj.Snapshot{},
			want: Card{LogLabel: "Not logging"},
		},
		{
			name: "map and class, logging",
			snap: valobj.Snapshot{Map: "Mushroom Meadow II", Job: "Bandit", LogRun: true,
				LogWhere: "Mushroom Meadow II · Lv 27 · Bandit · Solo", LogStatus: "Next log in 4:12 of non-stop EXP gain"},
			want: Card{Map: "Mushroom Meadow II", Job: "Bandit", LogRun: true, LogLabel: "Log this run",
				LogWhere: "Mushroom Meadow II · Lv 27 · Bandit · Solo", LogStatus: "Next log in 4:12 of non-stop EXP gain"},
		},
		{
			name: "in a town",
			snap: valobj.Snapshot{Map: "Windy Ridge Village", Town: true, LogRun: true},
			want: Card{Map: "Windy Ridge Village", MapNote: "town", LogRun: true, LogLabel: "Log this run"},
		},
		{
			name: "the map's name out of sight",
			snap: valobj.Snapshot{Map: "Windy Ridge", Job: "Cleric", MapHidden: true, LogRun: true},
			want: Card{Map: "Windy Ridge", MapNote: "not in view", Job: "Cleric", LogRun: true, LogLabel: "Log this run"},
		},
		{
			name: "a town comes before out of sight",
			snap: valobj.Snapshot{Map: "Windy Ridge Village", Town: true, MapHidden: true},
			want: Card{Map: "Windy Ridge Village", MapNote: "town", LogLabel: "Not logging"},
		},
		{
			name: "never read and out of sight",
			snap: valobj.Snapshot{MapHidden: true, Job: "Bandit"},
			want: Card{Map: "Map not in view", Job: "Bandit", LogLabel: "Not logging"},
		},
		{
			name: "a town without a name says nothing",
			snap: valobj.Snapshot{Town: true},
			want: Card{LogLabel: "Not logging"},
		},
		{
			name: "No Reset on, this run not logged, the log not written",
			snap: valobj.Snapshot{NoReset: true, LogStatus: "Not logging this run.",
				Journal: valobj.LogState{Problem: "Could not write the log."}},
			want: Card{NoReset: true, LogLabel: "Not logging", LogStatus: "Not logging this run.", LogProblem: "Could not write the log."},
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			card := NewCard(&tt.snap)
			got := Card{Map: card.Map, MapNote: card.MapNote, Job: card.Job, NoReset: card.NoReset, LogRun: card.LogRun,
				LogLabel: card.LogLabel, LogWhere: card.LogWhere, LogStatus: card.LogStatus, LogProblem: card.LogProblem}

			assert.Equal(t, tt.want, got)
		})
	}

	// Before the first Snapshot the run counts as logged, as it is once
	// the session is there.
	assert.True(t, NewCard(nil).LogRun)
	assert.Equal(t, "Log this run", NewCard(nil).LogLabel)

	// The Journal's version is not on the Card: a log that changed is read
	// again, not drawn again.
	a, b := tracking(), tracking()
	b.Journal.Version = 7
	assert.True(t, NewCard(a) == NewCard(b))

	b.LogStatus = "Waiting for EXP gain..."
	assert.False(t, NewCard(a) == NewCard(b))
}

// The party size on the Card: nothing while it is not known, "Solo" alone,
// "4ppl party" (short "4ppl") in a party, and a question mark while the
// size is held from a moment ago.
func TestNewCardParty(t *testing.T) {
	tests := []struct {
		party int
		held  bool
		long  string
		short string
	}{
		{0, false, "", ""},
		{0, true, "", ""},
		{1, false, "Solo", "Solo"},
		{1, true, "Solo?", "Solo?"},
		{4, false, "4ppl party", "4ppl"},
		{6, true, "6ppl party?", "6ppl?"},
	}

	for i := range tests {
		tt := &tests[i]

		card := NewCard(&valobj.Snapshot{Party: tt.party, PartyHeld: tt.held})
		assert.Equal(t, tt.long, card.Party, "party %d held %v", tt.party, tt.held)
		assert.Equal(t, tt.short, card.PartyShort, "party %d held %v", tt.party, tt.held)
	}

	a, b := tracking(), tracking()
	b.Party = 3
	assert.NotEqual(t, NewCard(a), NewCard(b), "a new party size is drawn again")
}

// The potions on the Card: what was used and what it cost with the note
// after it, dashes while potions are not counted, and the net mesos,
// whenever it is known (once the mesos count has started), potions counted
// or not.
func TestNewCardPotions(t *testing.T) {
	priced := valobj.Snapshot{
		State: valobj.StateTracking, Started: true, MesosKnown: true, MesosStarted: true, MesosPerHour: 43217, MesosPerHourKnown: true,
		PotionsOn: true, PotionBarSeen: true, PotionCostKnown: true, PotionCost: 1080,
		Potions: []valobj.PotionUse{{Item: "Blue Potion", Count: 3, Price: 160}, {Item: "Red Potion", Count: 1200, Price: 50}},
		Net:     1_234_567, NetKnown: true,
	}

	tests := []struct {
		name   string
		change func(s *valobj.Snapshot)
		used   string
		cost   string
		net    string
		short  string
		loss   bool
	}{
		{"priced, the net known", func(*valobj.Snapshot) {}, "Blue Potion ×3 · Red Potion ×1,200", "1,080", "1,234,567", "+1.23M", false},
		{"the note after the cost", func(s *valobj.Snapshot) { s.PotionNote = "No price for: White Potion" },
			"Blue Potion ×3 · Red Potion ×1,200", "1,080 · No price for: White Potion", "1,234,567", "+1.23M", false},
		{"a cost of 0 is the note alone, the net still shown", func(s *valobj.Snapshot) {
			s.Potions = []valobj.PotionUse{{Item: "Red Potion", Count: 12}}
			s.PotionCost, s.PotionCostKnown = 0, false
			s.PotionNote = "No price for: Red Potion"
		}, "Red Potion ×12", "No price for: Red Potion", "1,234,567", "+1.23M", false},
		{"the bar not seen", func(s *valobj.Snapshot) { s.PotionBarSeen, s.PotionNote = false, "Potion bar not seen" },
			"Blue Potion ×3 · Red Potion ×1,200", "1,080 · Potion bar not seen", "1,234,567", "+1.23M", false},
		{"nothing used yet, the net still shown", func(s *valobj.Snapshot) {
			s.Potions, s.PotionCost, s.PotionCostKnown = nil, 0, false
		}, "none", "0", "1,234,567", "+1.23M", false},
		{"the net not known yet", func(s *valobj.Snapshot) { s.MesosStarted, s.Net, s.NetKnown = false, 0, false },
			"Blue Potion ×3 · Red Potion ×1,200", "1,080", dash, "", false},
		{"a net of 0 is no loss", func(s *valobj.Snapshot) { s.Net = 0 },
			"Blue Potion ×3 · Red Potion ×1,200", "1,080", "0", "+0", false},
		{"an item counted zero times is not named", func(s *valobj.Snapshot) {
			s.Potions = append(s.Potions, valobj.PotionUse{Item: "Elixir"})
		}, "Blue Potion ×3 · Red Potion ×1,200", "1,080", "1,234,567", "+1.23M", false},
		{"costing more than the mesos come to", func(s *valobj.Snapshot) { s.Net = -40720 },
			"Blue Potion ×3 · Red Potion ×1,200", "1,080", "-40,720", "-40.7K", true},
		{"not counted, the net still shown", func(s *valobj.Snapshot) { s.PotionsOn = false }, dash, dash, "1,234,567", "+1.23M", false},
		{"potions off, the net is the mesos earned", func(s *valobj.Snapshot) {
			s.PotionsOn, s.Potions, s.PotionCost, s.PotionCostKnown = false, nil, 0, false
			s.MesosGained, s.Net = 18090, 18090
		}, dash, dash, "18,090", "+18.1K", false},
		{"potions off, the net not known yet", func(s *valobj.Snapshot) {
			s.PotionsOn, s.MesosStarted, s.Net, s.NetKnown = false, false, 0, false
		}, dash, dash, dash, "", false},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			snap := priced
			snap.Potions = append([]valobj.PotionUse(nil), priced.Potions...)
			tt.change(&snap)

			card := NewCard(&snap)
			assert.Equal(t, tt.used, card.Potions)
			assert.Equal(t, tt.cost, card.PotionCost)
			assert.Equal(t, tt.net, card.NetMesos)
			assert.Equal(t, tt.short, card.Net)
			assert.Equal(t, tt.loss, card.NetLoss)
		})
	}

	// Before the first Snapshot nothing is counted.
	card := NewCard(nil)
	assert.Equal(t, dash, card.Potions)
	assert.Equal(t, dash, card.PotionCost)
	assert.Equal(t, dash, card.NetMesos)
	assert.Equal(t, "", card.Net)
	assert.Equal(t, "", card.Party)

	// A Card still compares: one more potion is drawn again.
	a, b := priced, priced
	b.Potions = []valobj.PotionUse{{Item: "Blue Potion", Count: 4, Price: 160}, {Item: "Red Potion", Count: 1200, Price: 50}}
	assert.True(t, NewCard(&a) == NewCard(&a))
	assert.False(t, NewCard(&a) == NewCard(&b))
}

// The card's three-figure numbers.
func TestFmtCompact(t *testing.T) {
	cases := []struct {
		n    float64
		want string
	}{
		{0, "0"}, {950, "950"}, {999.4, "999"}, {1000, "1.00K"}, {15429, "15.4K"}, {412000, "412K"}, {999_600, "1.00M"},
		{1_240_000, "1.24M"}, {-97_237, "-97.2K"}, {12_345_678, "12.3M"}, {3e12, "3.00T"},
	}

	for i := range cases {
		assert.Equal(t, cases[i].want, fmtCompact(cases[i].n), "%v", cases[i].n)
	}
}
