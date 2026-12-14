package domain

import (
	"context"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// Logbook reads the farming log for the overlay: the rows of the log panel,
// and one row as a line of text for the clipboard. It holds only
// ports.Database and no state, so it may be called from any goroutine. It
// implements ports.Logbook.
//
// The Journal writes the entries. How the rows are grouped in the log panel
// is the overlay's.
type Logbook struct {
	database ports.Database
}

// NewLogbook builds the logbook over the database. rules is taken for the
// convention that every domain constructor has it first; nothing of it is
// used yet.
func NewLogbook(_ Rules, database ports.Database) *Logbook {
	return &Logbook{database: database}
}

// Entries returns every entry of the log, the one written last first; of two
// written at the same moment the one of the later day, then the one added
// later.
func (l *Logbook) Entries(ctx context.Context) ([]entity.Entry, error) {
	entries, err := l.database.Entries(ctx)
	if err != nil {
		return nil, err
	}

	sort.SliceStable(entries, func(i, j int) bool {
		a, b := &entries[i], &entries[j]

		switch {
		case !a.Updated.Equal(b.Updated):
			return a.Updated.After(b.Updated)
		case a.Date != b.Date:
			return a.Date > b.Date
		default:
			return a.ID > b.ID
		}
	})

	return entries, nil
}

// logWhere is what the log would file this moment under: the map, the level,
// the class and the party.
func logWhere(s *valobj.Snapshot) string {
	where := s.Map
	if len(where) == 0 {
		where = "Map not read yet"
	}

	if s.Level > 0 {
		where += " · Lv " + strconv.Itoa(s.Level)
	} else {
		where += " · Lv ?"
	}

	if len(s.Job) != 0 {
		where += " · " + s.Job
	}

	return where + " · " + partyLabel(s.Party)
}

// logStatus is the sentence under it: whether the log is running, and how
// long until the next line.
func logStatus(s *valobj.Snapshot) string {
	switch {
	case !s.LogRun:
		return "Not logging this run."
	case !s.Started:
		return "Press Start to log EXP/hr here."
	case !s.Log.Running:
		// Started, and standing still by itself.
		return "Paused. Logging carries on at your next EXP gain."
	case s.Town:
		return "In a town: nothing is logged here."
	}

	text := "Waiting for EXP gain..."

	if s.Journal.Open {
		left := int(s.Journal.Left.Seconds())
		seconds := strconv.Itoa(left % 60)

		if len(seconds) < 2 {
			seconds = "0" + seconds
		}

		text = "Next log in " + strconv.Itoa(left/60) + ":" + seconds + " of non-stop EXP gain"
	}

	if s.Journal.JustLogged {
		text += "  (just logged)"
	}

	return text
}

// Line is log entry id as one line of text, or *valobj.ErrNoEntry.
func (l *Logbook) Line(ctx context.Context, id int64) (string, error) {
	entries, err := l.database.Entries(ctx)
	if err != nil {
		return "", err
	}

	for i := range entries {
		if entries[i].ID == id {
			return EntryLine(&entries[i]), nil
		}
	}

	return "", &valobj.ErrNoEntry{ID: id}
}

// EntryLine is one log entry as the line that is copied to the clipboard,
// such as
//
//	Oct 8th, 2026 - Rocky Road II - Lv 27 - Bandit - Solo - 15,429exp/hr - 3,210mesos/hr - 1,338net - 25 min
//
// A line whose mesos were counted carries its net mesos in all, after the
// mesos/hr ("1,234,567net", EntryNetTotal): its mesos less what its priced
// potions cost, or its mesos alone when none cost anything. A line whose
// mesos were not read has no net, unless its potions cost something
// ("?net"), such as
//
//	Oct 8th, 2026 - Rocky Road II - Lv 27 - Bandit - Solo - 15,429exp/hr - ?mesos/hr - 25 min
//
// A line that used potions carries their counts after
// that and before the time (EntryPotions), such as
//
//	Oct 11th, 2026 - The Vale of Wild Geese II - Lv 29 - 4ppl party - 51,862exp/hr - 32,713mesos/hr - 27,913net - Red Potion x300 - 1 h 00 min
//
// A line whose throwing stars were counted says how many were thrown after
// the potions, in plain digits ("Stars x1234", 0 too).
func EntryLine(e *entity.Entry) string {
	line := entryDate(e.Date) + " - " + e.Map + " - Lv "

	if e.Level > 0 {
		line += strconv.Itoa(e.Level)
	} else {
		line += "?"
	}

	if len(e.Job) != 0 {
		line += " - " + e.Job
	}

	line += " - " + partyLabel(e.Party)

	perHour := 0.0
	if e.Seconds > 0 {
		perHour = float64(e.Exp) / e.Seconds * 3600
	}

	line += " - "
	if e.Estimated {
		// Some of it was estimated from a percentage alone (APPROX).
		line += "≈"
	}

	line += groupDigits(int64(math.RoundToEven(perHour))) + "exp/hr"

	if e.MesosSeconds > 0 {
		line += " - " + groupDigits(int64(math.RoundToEven(float64(e.Mesos)/e.MesosSeconds*3600))) + "mesos/hr"
	} else {
		line += " - ?mesos/hr"
	}

	if net := EntryNetTotal(e); len(net) != 0 {
		line += " - " + net + "net"
	}

	if potions := EntryPotions(e); len(potions) != 0 {
		line += " - " + potions
	}

	if e.StarSeconds > 0 {
		// Plain digits, as the potions' counts.
		line += " - Stars x" + strconv.FormatInt(e.Stars, 10)
	}

	return line + " - " + loggedFor(e.Seconds)
}

// EntryPotions is the potions a log line used as text, by name, such as
// "Blue Potion x12, Red Potion x1204", and empty when it used none. The counts
// are written without commas, as the headless line writes them, so a comma
// only ever stands between two items.
func EntryPotions(e *entity.Entry) string {
	used := e.PotionsUsed()
	text := ""

	for i := range used {
		if i != 0 {
			text += ", "
		}

		text += used[i].Item + " x" + strconv.Itoa(used[i].Count)
	}

	return text
}

// EntryNetTotal is a log line's net mesos in all as text: its mesos less
// what its potions cost, the cost taken over the time its mesos were counted
// (PotionCost × MesosSeconds / PotionSeconds). Its potions run over the whole
// stretch while its mesos may cover a few minutes of it, so the cost is scaled
// rather than taken in full. When no potion cost was counted, or the potions
// it counted cost nothing (no price was set for them), the net is its mesos.
// While its mesos were not read it is "?" when its potions cost something,
// and empty when they did not: as on the card, there is no net until the
// mesos count has started. The overlay's netTotalText keeps the same rule.
func EntryNetTotal(e *entity.Entry) string {
	priced := e.PotionSeconds > 0 && e.PotionCost > 0

	if e.MesosSeconds <= 0 {
		if priced {
			return "?"
		}

		return ""
	}

	net := float64(e.Mesos)
	if priced {
		net -= float64(e.PotionCost) * e.MesosSeconds / e.PotionSeconds
	}

	return groupDigits(int64(math.RoundToEven(net)))
}

// entryDate is an entry's day as "Oct 8th, 2026"; a date that does not
// parse is shown as it is stored.
func entryDate(date string) string {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}

	return day.Format("Jan ") + ordinal(day.Day()) + ", " + strconv.Itoa(day.Year())
}

// ordinal is n with its ending: 1st, 2nd, 3rd, 4th, 11th.
func ordinal(n int) string {
	suffix := "th"

	if n%100 < 10 || n%100 > 20 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}

	return strconv.Itoa(n) + suffix
}

// partyLabel is the party size as the log says it.
func partyLabel(n int) string {
	if n <= 1 {
		return "Solo"
	}

	return strconv.Itoa(n) + "ppl party"
}

// loggedFor is how long a log line was measured over: "25 min" or
// "1 h 05 min".
func loggedFor(seconds float64) string {
	minutes := int(math.RoundToEven(seconds / 60))
	hours := minutes / 60
	minutes %= 60

	if hours == 0 {
		return strconv.Itoa(minutes) + " min"
	}

	pad := ""
	if minutes < 10 {
		pad = "0"
	}

	return strconv.Itoa(hours) + " h " + pad + strconv.Itoa(minutes) + " min"
}

// groupDigits is n with a comma between every three digits.
func groupDigits(n int64) string {
	digits := strconv.FormatInt(n, 10)
	sign := ""

	if n < 0 {
		sign, digits = "-", digits[1:]
	}

	out := make([]byte, 0, len(digits)+len(digits)/3)

	for i := range len(digits) {
		if i != 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}

		out = append(out, digits[i])
	}

	return sign + string(out)
}
