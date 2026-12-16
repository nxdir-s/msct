package overlay

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
)

const (
	// noteMax is the most characters a note on a log line holds and
	// noteMark what the Note column shows for a line that has one.
	noteMax  int    = 4000
	noteMark string = "✎"

	// groupClosed and groupOpen end the Party cell of a row that stands
	// for several party sizes.
	groupClosed string = "▸"
	groupOpen   string = "▾"

	// noteJoin stands between the lines of a note in the one-line field
	// it is typed into.
	noteJoin string = " / "

	// nameMax is the most characters a map's name takes when it is typed
	// in.
	nameMax int = 80

	// textNoLogs is the hint under an empty log, and textLogHint the hint
	// for what this panel offers: buttons under the table, not a
	// right-click menu.
	textNoLogs  string = "No logs yet. Press Start and gain EXP for 5 minutes."
	textLogHint string = "Click a line to write a note about it, or to copy, rename or delete it. " +
		"Click a party line to see each party size."

	textLogging    string = "Log this run"
	textNotLogging string = "Not logging"

	// textPotionsUsed leads the selected line's potions, and textNoneCounted
	// stands in for them when its potions were counted and none was seen
	// used: the bar may simply have been out of sight.
	textPotionsUsed string = "Items used: "
	textNoneCounted string = "No items counted"

	// textStarsUsed leads the selected line's throwing stars.
	textStarsUsed string = "Throwing stars used: "
)

// logKey names one row of the log's table, so that the same row can be
// found again after the log was read anew: an entry by its ID, and a row
// that stands for several party sizes by what they share.
type logKey struct {
	// id is the entry's ID, zero for a party row.
	id int64

	// party is true for a party row, and date, name, level and job are
	// what its lines share.
	party bool
	date  string
	name  string
	level int
	job   string
}

// logGroup is the log lines one row of the table stands for.
type logGroup struct {
	key     logKey
	entries []entity.Entry
}

// logCells are one row's texts, a field for each column of the table.
type logCells struct {
	Date     string
	Map      string
	Level    string
	Job      string
	Party    string
	Time     string
	Exp      string
	Mesos    string
	NetTotal string
	Note     string
}

// list is the cells in the order of the columns.
func (c *logCells) list() []string {
	return []string{c.Date, c.Map, c.Level, c.Job, c.Party, c.Time, c.Exp, c.Mesos, c.NetTotal, c.Note}
}

// logLine is one row of the log's table.
type logLine struct {
	key   logKey
	cells logCells
	// entries are the log lines the row stands for: one, or every party
	// size of a party row, smallest first.
	entries []entity.Entry
	// merged is true for a party row, and open while its party sizes are
	// listed under it. part is true for one of those.
	merged bool
	open   bool
	part   bool
}

// fmtLogged is how long a log line was measured over: "25 min" and
// "1 h 05 min", or short "25m" and "1h 05m".
func fmtLogged(seconds float64, short bool) string {
	if math.IsNaN(seconds) || seconds < 0 {
		seconds = 0
	}

	minutes := int(math.RoundToEven(seconds / 60))
	hours := minutes / 60
	minutes %= 60

	switch {
	case short && hours > 0:
		return strconv.Itoa(hours) + "h " + twoDigits(minutes) + "m"
	case short:
		return strconv.Itoa(minutes) + "m"
	case hours > 0:
		return strconv.Itoa(hours) + " h " + twoDigits(minutes) + " min"
	default:
		return strconv.Itoa(minutes) + " min"
	}
}

// cleanNote is a note as it is kept: plain text with "\n" line breaks, no
// control characters and nothing that is not text, without blanks at either
// end.
func cleanNote(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ToValidUTF8(text, "")

	var out strings.Builder

	for _, r := range text {
		if r == '\n' || r == '\t' || (r >= ' ' && r != 0x7f) {
			out.WriteRune(r)
		}
	}

	return strings.TrimSpace(out.String())
}

// noteOf is the note on a log line, ready to show; "" when it has none.
func noteOf(e *entity.Entry) string {
	return cleanNote(e.Note)
}

// notesOf is one note for log lines shown as one (a map's party sizes):
// each different note once.
func notesOf(entries []entity.Entry) string {
	seen := map[string]bool{}
	notes := []string{}

	for i := range entries {
		note := noteOf(&entries[i])
		if len(note) == 0 || seen[note] {
			continue
		}

		seen[note] = true
		notes = append(notes, note)
	}

	return strings.Join(notes, "\n\n")
}

// oneLine is a note as the one-line field shows it: its lines side by
// side, with noteJoin between them: a note is kept with its line breaks,
// and the kit has a field of one line.
func oneLine(note string) string {
	lines := strings.Split(strings.ReplaceAll(note, "\t", " "), "\n")
	kept := []string{}

	for i := range lines {
		if line := strings.TrimSpace(lines[i]); len(line) != 0 {
			kept = append(kept, line)
		}
	}

	return strings.Join(kept, noteJoin)
}

// clipNote is a note cut to the most characters one may have.
func clipNote(note string) string {
	runes := []rune(note)
	if len(runes) <= noteMax {
		return note
	}

	return strings.TrimSpace(string(runes[:noteMax]))
}

// logDay is a log line's day as the table shows it: "Sep 30", with the
// year when it is not this one ("Sep 30 '25"). A date that is none is
// shown as it is.
func logDay(date string, year int) string {
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}

	if day.Year() == year {
		return day.Format("Jan 2")
	}

	return day.Format("Jan 2 '06")
}

// partyText is the Party cell: nothing while the party size is not known
// (lines from before parties were counted), "Solo" alone,
// and "4ppl" in a party.
func partyText(party int) string {
	switch {
	case party <= 0:
		return ""
	case party == 1:
		return "Solo"
	default:
		return strconv.Itoa(party) + "ppl"
	}
}

// netTotalText is the Net cell: the mesos less what the potions cost over
// the time the mesos were counted (the cost scaled by MesosSeconds over
// PotionSeconds), or the mesos alone when no potion cost was counted for
// the line or none of the potions used had a price. While the mesos were
// not read it is "?" when the potions cost something, and empty when they
// did not: as on the card, there is no net until the mesos count has
// started. It keeps the rule of domain.EntryNetTotal.
func netTotalText(e *entity.Entry) string {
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

	return fmtNum(net)
}

// logRow is the log table's cells for an entry: Date, Map, Lv, Class,
// Party, Time, EXP/hr, Mesos/hr, Net, Note. With part it is one party
// size under a merged party row, so just its own numbers. year is this
// year, which a date is written without.
func logRow(e *entity.Entry, part bool, year int) logCells {
	cells := logCells{
		Party:    partyText(e.Party),
		Time:     fmtLogged(e.Seconds, true),
		Exp:      dash,
		Mesos:    "?",
		NetTotal: netTotalText(e),
	}

	if e.Seconds > 0 {
		cells.Exp = fmtNum(float64(e.Exp) / e.Seconds * 3600)

		if e.Estimated {
			cells.Exp = approx + cells.Exp
		}
	}

	if e.MesosSeconds > 0 {
		cells.Mesos = fmtNum(float64(e.Mesos) / e.MesosSeconds * 3600)
	}

	if len(noteOf(e)) != 0 {
		cells.Note = noteMark
	}

	if part {
		return cells
	}

	cells.Date, cells.Map, cells.Job, cells.Level = logDay(e.Date, year), e.Map, e.Job, "?"
	if e.Level > 0 {
		cells.Level = strconv.Itoa(e.Level)
	}

	return cells
}

// partyGroups is the log lines as the log shows them, newest first: the
// party sizes (2 and up) of one map on one day, at one level and class,
// together (smallest party first); everything else, solo play and a party
// size that is not known included, on its own.
func partyGroups(entries []entity.Entry) []logGroup {
	groups := []logGroup{}
	at := map[logKey]int{}

	for i := range entries {
		e := &entries[i]

		if e.Party < 2 {
			groups = append(groups, logGroup{key: logKey{id: e.ID}, entries: []entity.Entry{*e}})

			continue
		}

		key := logKey{party: true, date: e.Date, name: e.Map, level: e.Level, job: e.Job}

		if j, ok := at[key]; ok {
			groups[j].entries = append(groups[j].entries, *e)

			continue
		}

		at[key] = len(groups)
		groups = append(groups, logGroup{key: key, entries: []entity.Entry{*e}})
	}

	for i := range groups {
		g := &groups[i]

		if len(g.entries) == 1 {
			// One party size is a line like any other.
			g.key = logKey{id: g.entries[0].ID}

			continue
		}

		sort.SliceStable(g.entries, func(a, b int) bool { return g.entries[a].Party < g.entries[b].Party })
	}

	return groups
}

// merged is log lines added together, so that EXP/hr and mesos/hr are over
// all of their time. One estimated part makes the whole line an estimate.
// Their potions are added up in a map of its own, made only once a count
// comes in, so the first line's map is never written to.
func merged(entries []entity.Entry) entity.Entry {
	if len(entries) == 0 {
		return entity.Entry{}
	}

	m := entries[0]
	m.Exp, m.Seconds, m.Mesos, m.MesosSeconds, m.PotionCost, m.PotionSeconds = 0, 0, 0, 0, 0, 0
	m.Potions = nil
	m.Stars, m.StarSeconds = 0, 0

	for i := range entries {
		e := &entries[i]

		m.Estimated = m.Estimated || e.Estimated
		m.Exp += e.Exp
		m.Seconds += e.Seconds
		m.Mesos += e.Mesos
		m.MesosSeconds += e.MesosSeconds
		m.PotionCost += e.PotionCost
		m.PotionSeconds += e.PotionSeconds
		m.Stars += e.Stars
		m.StarSeconds += e.StarSeconds

		for name, n := range e.Potions {
			if m.Potions == nil {
				m.Potions = map[string]int{}
			}

			m.Potions[name] += n
		}
	}

	return m
}

// potionsUsedText is what the log panel says about a line's potions: each
// item used with how many, by name, potionJoin between them, as in
// "Items used: Blue Potion ×12 · Red Potion ×40". It is textNoneCounted
// when its items were counted and none was seen used, and empty when they
// were not counted at all (Settings > Quick slot items off, or a line from
// before items were counted), so that nothing is shown.
func potionsUsedText(e *entity.Entry) string {
	if e.PotionSeconds <= 0 {
		return ""
	}

	used := e.PotionsUsed()
	if len(used) == 0 {
		return textNoneCounted
	}

	names := make([]string, 0, len(used))

	for i := range used {
		names = append(names, used[i].Item+" ×"+groupDigits(int64(used[i].Count)))
	}

	return textPotionsUsed + strings.Join(names, potionJoin)
}

// starsUsedText is what the log panel says about a line's throwing stars,
// as in "Throwing stars used: 1,234", 0 included. It is empty when they
// were not counted (Settings > Throwing stars off, the Use tab never read
// clearly, or a line from before stars were counted), so that nothing is
// shown.
func starsUsedText(e *entity.Entry) string {
	if e.StarSeconds <= 0 {
		return ""
	}

	return textStarsUsed + groupDigits(e.Stars)
}

// groupRow is the log table's cells for a map's party sizes together, such
// as Party "4–5ppl ▸".
func groupRow(entries []entity.Entry, open bool, year int) logCells {
	if len(entries) == 0 {
		return logCells{}
	}

	sum := merged(entries)
	cells := logRow(&sum, false, year)

	sign := groupClosed
	if open {
		sign = groupOpen
	}

	cells.Party = strconv.Itoa(entries[0].Party) + "–" + strconv.Itoa(entries[len(entries)-1].Party) + "ppl " + sign

	cells.Note = ""
	if len(notesOf(entries)) != 0 {
		cells.Note = noteMark
	}

	return cells
}

// logLines is the log's table, row by row: a row for each group of
// partyGroups, and under a party row that is open one for each of its
// party sizes.
func logLines(entries []entity.Entry, open map[logKey]bool, year int) []logLine {
	groups := partyGroups(entries)
	lines := make([]logLine, 0, len(groups))

	for i := range groups {
		g := &groups[i]

		if len(g.entries) == 1 {
			lines = append(lines, logLine{key: g.key, cells: logRow(&g.entries[0], false, year), entries: g.entries})

			continue
		}

		isOpen := open[g.key]
		lines = append(lines, logLine{key: g.key, cells: groupRow(g.entries, isOpen, year), entries: g.entries, merged: true, open: isOpen})

		if !isOpen {
			continue
		}

		for j := range g.entries {
			lines = append(lines, logLine{key: logKey{id: g.entries[j].ID}, cells: logRow(&g.entries[j], true, year),
				entries: g.entries[j : j+1 : j+1], part: true})
		}
	}

	return lines
}

// name is the row in a few words, for the note's title and the question
// before a delete: "Sep 30 · Mushroom Meadow II", with the party size of a
// line that has one.
func (l *logLine) name(year int) string {
	if len(l.entries) == 0 {
		return ""
	}

	first := &l.entries[0]
	name := logDay(first.Date, year) + " · " + first.Map

	if len(l.entries) == 1 && first.Party > 1 {
		name += " · " + strconv.Itoa(first.Party) + "ppl"
	}

	return name
}

// noteTitle is what stands over the note field.
func (l *logLine) noteTitle(year int) string {
	return "Note for " + l.name(year) + " (kept on this computer only)"
}

// hint is what the panel says about the selected row: what it was measured
// over, and for a party row which party sizes it holds.
func (l *logLine) hint() string {
	if len(l.entries) == 0 {
		return ""
	}

	first := &l.entries[0]

	if !l.merged {
		return first.Map + ": measured over " + fmtLogged(first.Seconds, false) + " of non-stop EXP gain."
	}

	sizes, seconds := "", 0.0

	for i := range l.entries {
		seconds += l.entries[i].Seconds

		switch {
		case i == len(l.entries)-1:
			sizes += " and " + strconv.Itoa(l.entries[i].Party)
		case i == 0:
			sizes = strconv.Itoa(l.entries[i].Party)
		default:
			sizes += ", " + strconv.Itoa(l.entries[i].Party)
		}
	}

	what := "see"
	if l.open {
		what = "hide"
	}

	return first.Map + ": parties of " + sizes + ", over " + fmtLogged(seconds, false) + " of non-stop EXP gain in all. Click it to " +
		what + " each party size."
}

// potions is what the panel says about the selected row's potions
// (potionsUsedText): a line's own, and for a party row those of every party
// size together, as its EXP/hr is over all of them.
func (l *logLine) potions() string {
	if len(l.entries) == 0 {
		return ""
	}

	if len(l.entries) == 1 {
		return potionsUsedText(&l.entries[0])
	}

	sum := merged(l.entries)

	return potionsUsedText(&sum)
}

// stars is what the panel says about the selected row's throwing stars
// (starsUsedText): a line's own, and for a party row those of every party
// size together, as its potions.
func (l *logLine) stars() string {
	if len(l.entries) == 0 {
		return ""
	}

	if len(l.entries) == 1 {
		return starsUsedText(&l.entries[0])
	}

	sum := merged(l.entries)

	return starsUsedText(&sum)
}

// deleteQuestion is what is asked before the row's lines are deleted.
func (l *logLine) deleteQuestion(year int) string {
	many := len(l.entries) > 1

	question := "Delete this log entry?"
	if many {
		question = "Delete these " + strconv.Itoa(len(l.entries)) + " log entries?"
	}

	noted := false
	for i := range l.entries {
		noted = noted || len(noteOf(&l.entries[i])) != 0
	}

	switch {
	case noted && many:
		question += " The notes on them will be deleted too."
	case noted:
		question += " The note on it will be deleted too."
	}

	return question + " (" + l.name(year) + ")"
}

// deleteText is what the delete button says.
func (l *logLine) deleteText() string {
	if len(l.entries) > 1 {
		return "Delete all " + strconv.Itoa(len(l.entries)) + " party sizes"
	}

	return "Delete entry"
}

// drawerRow is one of today's maps as the card's log drawer lists it: the
// map, how long it was measured over, and its EXP and mesos per hour
// shortened to three figures ("1.24M"), the same numbers as its row in the
// full log.
type drawerRow struct {
	Map   string
	Time  string
	Exp   string
	Mesos string
}

// drawerRows is the drawer's list: the log's lines of the day today
// ("2006-01-02"), newest first, a map's party sizes together as the full
// log has them (partyGroups, merged).
func drawerRows(entries []entity.Entry, today string) []drawerRow {
	groups := partyGroups(entries)
	rows := []drawerRow{}

	for i := range groups {
		sum := merged(groups[i].entries)
		if sum.Date != today {
			continue
		}

		row := drawerRow{Map: sum.Map, Time: fmtLogged(sum.Seconds, true), Exp: dash, Mesos: "?"}

		if sum.Seconds > 0 {
			row.Exp = fmtCompact(float64(sum.Exp) / sum.Seconds * 3600)

			if sum.Estimated {
				row.Exp = approx + row.Exp
			}
		}

		if sum.MesosSeconds > 0 {
			row.Mesos = fmtCompact(float64(sum.Mesos) / sum.MesosSeconds * 3600)
		}

		rows = append(rows, row)
	}

	return rows
}
