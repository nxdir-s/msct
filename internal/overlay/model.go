package overlay

import (
	"math"
	"strconv"
	"strings"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// Trend says how the last five minutes compare with the whole session.
type Trend uint8

const (
	// TrendNone: one of the two rates is not known yet.
	TrendNone Trend = iota
	TrendUp
	TrendDown
	TrendSteady
)

const (
	// steady is how far the two rates may be apart, as a part of the
	// session rate, and still be called the same.
	steady float64 = 0.005

	// textSteady is the card's trend while the two rates round to the
	// same whole percentage.
	textSteady string = "steady"

	textStart  string = "Start"
	textPause  string = "Pause"
	textResume string = "Resume"

	// What the card says in the place of the mesos numbers while the
	// mesos count has never been read, and the same where room is short.
	textInventory      string = "Open your inventory"
	textInventoryShort string = "open inventory"

	// What the card says about the map beside its name, and in its place
	// when the name was never read and is out of sight.
	textTown      string = "town"
	textHidden    string = "not in view"
	textMapHidden string = "Map not in view"

	// textNone is what the Potions row says while potions are counted and
	// none was used, and potionJoin what stands between two items of it.
	textNone   string = "none"
	potionJoin string = " · "
)

// Card is a Snapshot as the overlay shows it: every number already written
// out. Two Snapshots that look the same give equal Cards, which is how the
// overlay knows there is nothing to draw.
//
// It holds everything the overlay's views show of a look, with the head of
// the log panel (which the session writes out). The docked card (card.go)
// shows only some of it, the last five minutes' RecentShort and RecentTrend
// among them; the rest is the log panel's, or kept for a view that may come
// back, as Recent, Trend and TrendText are.
type Card struct {
	State valobj.SessionState
	// Status is the status pill's few words and Detail the sentence under
	// the numbers.
	Status string
	Detail string
	// GameMissing is true when there is no game window to read.
	GameMissing bool

	// Rate is the EXP per hour of the session, a dash while it is not
	// known; RateKnown says which. RateShort is the same shortened to
	// three figures, as the card shows it: "1.24M".
	Rate      string
	RateShort string
	RateKnown bool
	// Trend and TrendText are the "vs 5 min" chip; TrendText is empty
	// with TrendNone.
	Trend     Trend
	TrendText string
	// Recent is the EXP per hour of the last five minutes. RecentShort is
	// the same shortened to three figures, as the card's second row shows
	// it ("1.38M", "≈1.38M", "0"), a dash while it is not known;
	// RecentKnown says which.
	Recent      string
	RecentShort string
	RecentKnown bool
	// RecentTrend and RecentTrendText are how that row says the last five
	// minutes compare with the session: "▲ 11%" (TrendUp), "▼ 18%"
	// (TrendDown) or "steady" (TrendSteady), decided on the rounded whole
	// percentage, so never "▲ 0%". They are TrendNone and empty while
	// either rate is not known or either is 0.
	RecentTrend     Trend
	RecentTrendText string

	// Percent is how far the level is, such as "61.02%", empty while it
	// has not been read, and Fraction the same from 0 to 1.
	Percent  string
	Fraction float64
	// Level is "LV 27", empty while the level is not known; a level that
	// was typed in or carried over, not read, is "LV ≈27". LevelNeeded is
	// true when the player is asked to type the level in.
	Level       string
	LevelNeeded bool
	// Eta is the line under the bar: "Lv 28 in 36 min", or just "Lv 27".
	Eta string
	// ToLevel is the time to the next level alone and NextCaption what
	// to call it: "TO LV 28" or "NEXT LEVEL". ToLevelCaption is the words
	// after it on the card: "to LV 28", or "to next level" while the level
	// is not known.
	ToLevel        string
	NextCaption    string
	ToLevelCaption string

	Gained  string
	Elapsed string

	// Mesos is the mesos per hour of the session and MesosRecent of its
	// last five minutes, each a dash while it is not known. MesosAsk is
	// true while the mesos count has never been read, or the session's
	// clock has run since Start and no count was confirmed while it ran
	// (the mesos and the net start from that count): the card then asks
	// for the inventory
	// (textInventory, or textInventoryShort where there is little room) in
	// the place of the numbers.
	Mesos       string
	MesosRecent string
	MesosAsk    bool

	// Net is the net mesos (the mesos earned between the first and the
	// latest inventory count, less what the priced potions used over the
	// same stretch cost while potions are counted; the mesos earned alone
	// when none is priced or potions are not counted), signed and shortened
	// as Mesos is (three figures). It is known once the mesos count has
	// started, and empty before: the card then has no place for it.
	// NetLoss is true when it is below zero.
	Net     string
	NetLoss bool

	// The Details rows. MesosCount is the count in the inventory with what
	// the session earned, and MesosLeftOut what came in and went out
	// without being earned. Potions is what was drunk ("Red Potion ×12 ·
	// Blue Potion ×3") and PotionCost what it cost with what is to be said
	// about that, each a dash while potions are not counted. NetMesos is
	// the net mesos in full (as Net), a dash until the mesos count has
	// started.
	PercentPerHour string
	Current        string
	Levels         string
	Deaths         string
	MesosCount     string
	MesosLeftOut   string
	Potions        string
	PotionCost     string
	NetMesos       string

	// Button is the start button's word, ButtonIcon its icon, and
	// ButtonPrimary true when pressing it starts something.
	Button        string
	ButtonIcon    kit.Icon
	ButtonPrimary bool

	// Map is the map the session is on and Job the character's class,
	// each empty while it has not been read. MapNote is what is to be said
	// about the map: textTown in a town, textHidden while its name is out
	// of sight.
	Map     string
	MapNote string
	Job     string
	// Party is the party size: "Solo", "4ppl party", empty while it is not
	// known, and PartyShort the same where room is short: "Solo", "4ppl".
	// While the party list is out of sight and the size is the one seen a
	// moment ago each ends with a question mark.
	Party      string
	PartyShort string

	// NoReset is the "No Reset" switch and LogRun the "Log this run" one,
	// with LogLabel the words beside it ("Not logging" while it is off).
	NoReset  bool
	LogRun   bool
	LogLabel string

	// The head of the log panel: what the log would file this moment
	// under, the sentence under it, and, when the log could not be
	// written, the sentence that says so.
	LogWhere   string
	LogStatus  string
	LogProblem string
	// LogNote is, for a few seconds, what came of the last "Save to log".
	// The card says it in place of Detail, the log panel under LogStatus
	// and the drawer in its heading.
	LogNote string
}

// NewCard writes a Snapshot out. A nil Snapshot is the engine's first
// moment, before it has looked at anything.
func NewCard(snap *valobj.Snapshot) Card {
	if snap == nil {
		snap = &valobj.Snapshot{State: valobj.StateWaiting, Status: "Starting", LogRun: true}
	}

	card := Card{
		State:          snap.State,
		Status:         snap.Status,
		Detail:         snap.Detail,
		GameMissing:    snap.GameMissing,
		Rate:           dash,
		RateShort:      dash,
		Recent:         dash,
		RecentShort:    dash,
		ToLevel:        dash,
		NextCaption:    "NEXT LEVEL",
		ToLevelCaption: "to next level",
		Elapsed:        fmtDur(snap.Elapsed.Seconds()),
		PercentPerHour: dash,
		Current:        dash,
		Levels:         strconv.Itoa(snap.LevelsGained),
		Deaths:         strconv.Itoa(snap.Deaths),
		Mesos:          dash,
		MesosRecent:    dash,
		MesosAsk:       !snap.MesosKnown || snap.Started && snap.Elapsed > 0 && !snap.MesosStarted,
		MesosCount:     dash,
		MesosLeftOut:   "none",
		Potions:        dash,
		PotionCost:     dash,
		NetMesos:       dash,
		Map:            snap.Map,
		Job:            snap.Job,
		Party:          partyLabel(snap.Party, snap.PartyHeld, false),
		PartyShort:     partyLabel(snap.Party, snap.PartyHeld, true),
		NoReset:        snap.NoReset,
		LogRun:         snap.LogRun,
		LogLabel:       textLogging,
		LogWhere:       snap.LogWhere,
		LogStatus:      snap.LogStatus,
		LogProblem:     snap.Journal.Problem,
		LogNote:        snap.Journal.Note,
	}

	if !snap.LogRun {
		card.LogLabel = textNotLogging
	}

	switch {
	case len(snap.Map) == 0 && snap.MapHidden:
		card.Map = textMapHidden
	case len(snap.Map) == 0:
	case snap.Town:
		card.MapNote = textTown
	case snap.MapHidden:
		card.MapNote = textHidden
	}

	if snap.MesosPerHourKnown {
		card.Mesos = fmtCompact(snap.MesosPerHour)
	}

	if snap.MesosPerHourRecentKnown {
		card.MesosRecent = fmtShort(snap.MesosPerHourRecent)
	}

	if snap.MesosKnown {
		card.MesosCount = fmtNum(float64(snap.Mesos)) + "  (" + signed(snap.MesosGained) + ")"
	}

	if snap.MesosLeftIn != 0 || snap.MesosLeftOut != 0 {
		card.MesosLeftOut = "+" + fmtShort(float64(snap.MesosLeftIn)) + " / -" + fmtShort(float64(snap.MesosLeftOut))
	}

	if snap.PotionsOn {
		card.Potions = potionsText(snap.Potions)
		card.PotionCost = potionCostText(snap.PotionCost, snap.PotionNote)
	}

	if snap.NetKnown {
		card.Net, card.NetLoss = fmtCompact(float64(snap.Net)), snap.Net < 0
		card.NetMesos = fmtNum(float64(snap.Net))

		if snap.Net >= 0 {
			card.Net = "+" + card.Net
		}
	}

	// What was worked out from a percentage alone carries the approx
	// sign: the session's figures once any of them was, the current EXP
	// while the bar shows no number, and a level that was not read.
	estimated := snap.ExpEstimated
	est, cur, lvl := "", "", ""

	if estimated {
		est = approx
	}

	if snap.PercentOnly {
		cur = approx
	}

	if snap.LevelEstimated {
		lvl = approx
	}

	card.LevelNeeded = snap.LevelNeeded

	if snap.ExpPerHourKnown {
		card.Rate, card.RateKnown = approxNum(snap.ExpPerHour, estimated), true
		card.RateShort = est + fmtCompact(snap.ExpPerHour)

		if snap.ExpNeed > 0 && snap.ExpPerHour > 0 {
			card.PercentPerHour = fmtPercent(snap.ExpPerHour/snap.ExpNeed*100, 2)
		}
	}

	if snap.ExpPerHourRecentKnown {
		card.Recent = approxNum(snap.ExpPerHourRecent, estimated)
		card.RecentShort, card.RecentKnown = fmtCompact(snap.ExpPerHourRecent), true

		if snap.ExpPerHourRecent != 0 {
			// Nothing gained lately is nothing estimated.
			card.RecentShort = est + card.RecentShort
		}
	}

	if snap.ExpPerHourKnown && snap.ExpPerHourRecentKnown && snap.ExpPerHour > 0 && snap.ExpPerHourRecent > 0 {
		delta := snap.ExpPerHourRecent/snap.ExpPerHour - 1

		switch {
		case delta >= steady:
			card.Trend, card.TrendText = TrendUp, strconv.FormatFloat(delta*100, 'f', 0, 64)+"%  vs 5 min"
		case delta <= -steady:
			card.Trend, card.TrendText = TrendDown, strconv.FormatFloat(-delta*100, 'f', 0, 64)+"%  vs 5 min"
		default:
			card.Trend, card.TrendText = TrendSteady, "steady  vs 5 min"
		}

		// The card's own: on the whole percentage as it is shown.
		pct := math.Round((snap.ExpPerHourRecent - snap.ExpPerHour) / snap.ExpPerHour * 100)
		shown := strconv.FormatFloat(math.Abs(pct), 'f', 0, 64) + "%"

		switch {
		case pct > 0:
			card.RecentTrend, card.RecentTrendText = TrendUp, string(kit.SignUp)+" "+shown
		case pct < 0:
			card.RecentTrend, card.RecentTrendText = TrendDown, string(kit.SignDown)+" "+shown
		default:
			card.RecentTrend, card.RecentTrendText = TrendSteady, textSteady
		}
	}

	if snap.ExpRead {
		card.Percent = fmtPercent(snap.Percent, 2)
		card.Fraction = min(1, max(0, snap.Percent/100))
		card.Current = cur + fmtNum(float64(snap.Exp)) + " [" + fmtPercent(snap.Percent, 2) + "]"
	}

	eta, soon := "", false
	if snap.ToLevel > 0 {
		eta, soon = fmtEta(snap.ToLevel.Seconds())
	}

	if soon {
		card.ToLevel = eta
	}

	if snap.Level > 0 {
		level := lvl + strconv.Itoa(snap.Level)
		card.Level = "LV " + level
		card.Eta = "Lv " + level
		card.NextCaption = "TO LV " + strconv.Itoa(snap.Level+1)
		card.ToLevelCaption = "to LV " + strconv.Itoa(snap.Level+1)

		if soon {
			card.Eta = "Lv " + strconv.Itoa(snap.Level+1) + " in " + eta
		}
	}

	card.Gained = fmtShort(float64(snap.ExpGained))
	if snap.ExpGained != 0 {
		// Nothing gained is nothing estimated.
		card.Gained = est + card.Gained
	}

	if snap.LevelsGained > 0 {
		card.Gained += "  (+" + strconv.Itoa(snap.LevelsGained) + " lvl)"
	}

	// The button is gold when pressing it starts something, and quiet
	// while the session runs.
	switch {
	case snap.Started:
		card.Button, card.ButtonIcon = textPause, kit.IconPause
	case snap.State == valobj.StatePaused:
		card.Button, card.ButtonIcon, card.ButtonPrimary = textResume, kit.IconPlay, true
	default:
		card.Button, card.ButtonIcon, card.ButtonPrimary = textStart, kit.IconPlay, true
	}

	return card
}

// partyLabel is the party size as the card says it: nothing while it is not
// known, "Solo" alone and "4ppl party" in a party, or short "4ppl" as the
// log's Party cell says it. A size held from a moment ago ends with a
// question mark.
func partyLabel(party int, held, short bool) string {
	label := partyText(party)

	switch {
	case len(label) == 0:
		return ""
	case party > 1 && !short:
		label += " party"
	}

	if held {
		label += "?"
	}

	return label
}

// potionsText is the Potions row: each item used with how many, in the
// order the session gives them, potionJoin between them; "none" while
// nothing was used. The layout shortens it to the room it has.
func potionsText(used []valobj.PotionUse) string {
	names := []string{}

	for i := range used {
		if used[i].Count > 0 {
			names = append(names, used[i].Item+" ×"+groupDigits(int64(used[i].Count)))
		}
	}

	if len(names) == 0 {
		return textNone
	}

	return strings.Join(names, potionJoin)
}

// potionCostText is the Potion cost row: the cost so far, with what is to be
// said about it after it; a cost of 0 shows the note alone, never a bare 0.
// The note is the session's.
func potionCostText(cost int64, note string) string {
	text := fmtNum(float64(cost))

	switch {
	case len(note) == 0:
		return text
	case cost == 0:
		return note
	default:
		return text + " · " + note
	}
}
