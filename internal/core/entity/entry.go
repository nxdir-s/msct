package entity

import "time"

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

	Note string
	// Updated is when the entry was last written.
	Updated time.Time
}
