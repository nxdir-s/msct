package entity

import (
	"sort"
	"time"
)

// Entry is one line of the farming log: what was gained on one map, on one
// day, at one level, as one class, in one party size. Stretches of play with
// the same key add up in one Entry.
type Entry struct {
	// ID is the row's identity in the database, zero before the first
	// save.
	ID int64

	// Date is the local day, "2006-01-02".
	Date string
	// Map is the map's name as shown (after any rename) and MapRead the
	// name as it was read from the screen.
	Map     string
	MapRead string
	Level   int
	// Job is the character's class, such as "Bandit".
	Job string
	// Party is the party size, 1 when playing alone.
	Party int

	// Exp is the EXP gained over Seconds of counted time. Estimated is
	// true when some of it was estimated from a bar that showed only its
	// percentage.
	Exp       int64
	Seconds   float64
	Estimated bool
	// Mesos is the mesos gained over MesosSeconds.
	Mesos        int64
	MesosSeconds float64
	// PotionCost is the price of the Potions used (name to count) over
	// PotionSeconds.
	PotionCost    int64
	Potions       map[string]int
	PotionSeconds float64
	// Stars is the throwing stars used over StarSeconds: the time between
	// the two looks at the inventory they were counted from. StarSeconds
	// above 0 means the stars were counted (a count of 0 included).
	Stars       int64
	StarSeconds float64

	Note string
	// Updated is when the entry was last written.
	Updated time.Time
}

// PotionCount is one item of a log line's potions and how many were used.
type PotionCount struct {
	Item  string
	Count int
}

// PotionsUsed is the line's potions with a count above 0, by name: the order
// the card and the headless line use (PotionPrices.Uses).
func (e *Entry) PotionsUsed() []PotionCount {
	out := make([]PotionCount, 0, len(e.Potions))

	for name, n := range e.Potions {
		if n > 0 {
			out = append(out, PotionCount{Item: name, Count: n})
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Item < out[j].Item })

	return out
}
