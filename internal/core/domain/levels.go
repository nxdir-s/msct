package domain

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/entity"
)

// Levels is the EXP table as the readers and the tracker ask it: which
// levels a reading can belong to. A misread almost never fits a level
// ("1 [71.68%]" for "68,601 [71.68%]"), so a reading that fits none is not
// trusted.
//
// Levels holds no state and may be used from any goroutine.
type Levels struct {
	rules LevelRules
	table []entity.Level
}

// NewLevels builds the table from rules.Levels and the injected catalogue
// (entity.DefaultLevels in production).
func NewLevels(rules Rules, table []entity.Level) *Levels {
	return &Levels{rules: rules.Levels, table: table}
}

// ForReading returns the levels whose EXP requirement fits exp EXP at pct
// percent of the bar, lowest first. The percentage is shown with two
// decimals, so the tolerance grows as it shrinks. A percentage of zero or
// less fits none (it is divided by).
func (l *Levels) ForReading(exp int64, pct float64) []int {
	if !(pct > 0) {
		return nil
	}

	req := float64(exp) / (pct / 100)
	tolerance := l.rules.Tolerance + l.rules.PercentStep/pct

	var out []int

	for i := range l.table {
		need := float64(l.table[i].Need)
		if math.Abs(req-need) <= tolerance*need && exp < l.table[i].Need {
			out = append(out, l.table[i].Number)
		}
	}

	return out
}

// Fits is true when exp at pct percent matches some level's requirement, or
// pct is under Rules.Levels.MinPercent, where there is too little EXP to
// tell.
func (l *Levels) Fits(exp int64, pct float64) bool {
	return pct < l.rules.MinPercent || len(l.ForReading(exp, pct)) > 0
}

// ForRequirement returns the level whose EXP requirement is req, to within
// Rules.Levels.Match. It is false when req is no level's.
func (l *Levels) ForRequirement(req float64) (int, bool) {
	if !(req > 0) {
		return 0, false
	}

	for i := range l.table {
		need := float64(l.table[i].Need)
		if math.Abs(req-need) <= l.rules.Match*need {
			return l.table[i].Number, true
		}
	}

	return 0, false
}

// Need returns the EXP it takes to finish level. It is false for a level
// the table does not have.
func (l *Levels) Need(level int) (int64, bool) {
	for i := range l.table {
		if l.table[i].Number == level {
			return l.table[i].Need, true
		}
	}

	return 0, false
}
