package domain

import (
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// potionSlot is one slot of a made-up look: its index, item and count
// (count < 0: unreadable; item "": an empty slot).
type potionSlot struct {
	index int
	item  string
	count int
}

// plook is a look at the bar in layout holding slots.
func plook(layout string, slots ...potionSlot) valobj.PotionLook {
	look := valobj.PotionLook{Looked: true, Seen: true, Bar: valobj.BarLook{Layout: layout, Mode: valobj.UIModeDefault, Scale: 1}}

	for i := range slots {
		s := slots[i]
		read := valobj.SlotRead{Index: s.index, Controller: layout == valobj.LayoutController}

		switch {
		case len(s.item) == 0:
			read.Kind = valobj.SlotEmpty
		default:
			read.Item, read.Kind = s.item, valobj.SlotConsumable
			read.Count, read.CountRead = max(s.count, 0), s.count >= 0
		}

		look.Slots = append(look.Slots, read)
	}

	return look
}

const (
	kb  = valobj.LayoutKeyboard
	ctl = valobj.LayoutController
)

// trackerWatch is a tracker with its own clock: look moves it on after
// seconds (3 by default, as the overlay looks every 3 s).
type trackerWatch struct {
	t   *PotionTracker
	now time.Time
}

func newTrackerWatch() *trackerWatch {
	return &trackerWatch{t: NewPotionTracker(DefaultRules()), now: testTime()}
}

func (w *trackerWatch) look(look valobj.PotionLook) map[string]int {
	return w.lookAfter(look, 3, false)
}

func (w *trackerWatch) lookAfter(look valobj.PotionLook, after float64, window bool) map[string]int {
	w.now = w.now.Add(time.Duration(after * float64(time.Second)))
	w.t.Observe(look, true, w.now, window)

	return w.t.Used()
}

// lookAll looks at slot 0 holding item at each count in turn, 3 s apart.
func (w *trackerWatch) lookAll(item string, counts ...int) {
	for i := range counts {
		w.look(plook(kb, potionSlot{0, item, counts[i]}))
	}
}

// usedText is a used map as "item n" lines in name order, for messages.
func usedText(used map[string]int) []string {
	var out []string
	for name, n := range used {
		out = append(out, name+" "+strconv.Itoa(n))
	}

	sort.Strings(out)

	return out
}

// The potion tracker's tests, of potion use and the rules of potion
// counting; the session's half is in session_potions_test.go. The prices
// are made up.
func TestPotionTrackerStacks(t *testing.T) {
	t.Parallel()

	w := newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}, potionSlot{1, "Red Potion", 50}))
	w.look(plook(kb, potionSlot{0, "Red Potion", 99}, potionSlot{1, "Red Potion", 48}))
	assert.Equal(t, map[string]int{"Red Potion": 3}, w.t.Used(), "two look-alike stacks in one layout are each their own")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}, potionSlot{1, "Blue Potion", 50}))
	w.look(plook(ctl, potionSlot{3, "Red Potion", 99}, potionSlot{5, "Blue Potion", 50}))
	assert.Equal(t, map[string]int{"Red Potion": 1}, w.t.Used(), "a flip finds each stack by item and count")
	w.look(plook(ctl, potionSlot{3, "Red Potion", 98}, potionSlot{5, "Blue Potion", 49}))
	w.look(plook(kb, potionSlot{0, "Red Potion", 98}, potionSlot{1, "Blue Potion", 49}))
	assert.Equal(t, map[string]int{"Red Potion": 2, "Blue Potion": 1}, w.t.Used(), "and back again")
	w.look(plook(kb, potionSlot{0, "Red Potion", 97}, potionSlot{1, "Blue Potion", 49}))
	w.look(plook(ctl, potionSlot{3, "Red Potion", 97}, potionSlot{5, "Blue Potion", 49}))
	assert.Equal(t, map[string]int{"Red Potion": 3, "Blue Potion": 1}, w.t.Used(), "the same stacks in the same slots")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}, potionSlot{1, "Red Potion", 50}))
	w.look(plook(ctl, potionSlot{2, "Red Potion", 50}, potionSlot{4, "Red Potion", 99}))
	assert.Equal(t, map[string]int{"Red Potion": 1}, w.t.Used(), "a flip with look-alikes matches by count")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}, potionSlot{1, "Red Potion", 50}))
	w.look(plook(ctl, potionSlot{2, "Red Potion", 49}, potionSlot{3, "Red Potion", 99}))
	assert.Empty(t, w.t.Used(), "a flip with two look-alikes that both changed is ambiguous")
	w.look(plook(ctl, potionSlot{2, "Red Potion", 49}, potionSlot{3, "Red Potion", 98}))
	assert.Equal(t, map[string]int{"Red Potion": 1}, w.t.Used(), "and starts over from there")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}, potionSlot{1, "Blue Potion", 50}))
	w.look(plook(ctl, potionSlot{3, "Blue Potion", 50}))
	w.lookAfter(plook(ctl, potionSlot{3, "Blue Potion", 50}), 6, false)
	w.look(plook(ctl, potionSlot{3, "Blue Potion", 50}, potionSlot{4, "Red Potion", 97}))
	assert.Equal(t, map[string]int{"Red Potion": 3}, w.t.Used(), "a stack out of sight keeps its count")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}))
	w.look(plook(kb, potionSlot{0, "Red Potion", -1}))
	w.look(plook(kb, potionSlot{0, "Red Potion", 98}))
	assert.Equal(t, map[string]int{"Red Potion": 2}, w.t.Used(), "an unreadable count keeps the old one")

	w = newTrackerWatch()
	w.look(plook(ctl, potionSlot{2, "Red Potion", 100}))
	w.look(plook(ctl, potionSlot{2, "Blue Potion", 50}))
	w.look(plook(ctl, potionSlot{2, "Red Potion", 99}))
	assert.Equal(t, map[string]int{"Red Potion": 1}, w.t.Used(), "the same spot holding another item is not the old stack")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}))
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}, potionSlot{1, "Red Potion", 100}))
	w.look(plook(kb, potionSlot{0, "Red Potion", 99}, potionSlot{1, "Red Potion", 100}))
	assert.Equal(t, map[string]int{"Red Potion": 1}, w.t.Used(), "a stack showing up beside another is kept apart")

	w = newTrackerWatch()
	counts := [][2]int{{4, 19}, {4, 18}, {5, 18}, {4, 18}, {4, 17}, {3, 17}}
	for i := range counts {
		w.look(plook(kb, potionSlot{1, "Blue Potion", counts[i][0]}, potionSlot{11, "Blue Potion", counts[i][1]}))
	}

	assert.Equal(t, map[string]int{"Blue Potion": 4}, w.t.Used(), "two stacks of one item: every drop counts, a rise does not")
}

func TestPotionTrackerDrinkingSpeed(t *testing.T) {
	t.Parallel()

	w := newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}))
	w.lookAfter(plook(kb, potionSlot{0, "Red Potion", 99}), 65, false)
	assert.Empty(t, w.t.Used(), "no look for a long while: the tracking was cut short")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}))
	w.lookAfter(plook(kb, potionSlot{0, "Red Potion", 90}), 1, false)
	assert.Empty(t, w.t.Used(), "10 gone in one second is not drinking")
	w.lookAfter(plook(kb, potionSlot{0, "Red Potion", 78}), 3, false)
	w.lookAfter(plook(kb, potionSlot{0, "Red Potion", 78}), 3, false)
	assert.Equal(t, map[string]int{"Red Potion": 12}, w.t.Used(), "12 in three seconds is, once seen twice")
	w.lookAfter(plook(kb, potionSlot{0, "Red Potion", 65}), 3, false)
	assert.Equal(t, map[string]int{"Red Potion": 12}, w.t.Used(), "13 in three seconds is not")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 500}))
	w.lookAfter(plook(ctl, potionSlot{1, "Blue Potion", 9}), 600, false)
	w.look(plook(kb, potionSlot{0, "Red Potion", 255}, potionSlot{1, "Blue Potion", 9}))
	w.look(plook(kb, potionSlot{0, "Red Potion", 255}, potionSlot{1, "Blue Potion", 9}))
	assert.Empty(t, w.t.Used(), "even after ten minutes no more than a minute of drinking counts")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}))
	w.lookAfter(plook(kb, potionSlot{0, "Red Potion", 80}), 15, false)
	assert.Empty(t, w.t.Used(), "a drop bigger than 10 waits for a second look")
	w.look(plook(kb, potionSlot{0, "Red Potion", 80}))
	assert.Equal(t, map[string]int{"Red Potion": 20}, w.t.Used(), "and is use when seen again")

	w = newTrackerWatch()
	w.lookAll("Lemon", []int{326, 320, 326}...)

	assert.Empty(t, w.t.Used(), "a small misread gone at the next look is taken back")
}

func TestPotionTrackerMisreadDigits(t *testing.T) {
	t.Parallel()

	w := newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Lemon", 326}))

	w.lookAll("Lemon", []int{26, 26, 326, 26, 326, 26, 26, 26, 326}...)

	assert.Empty(t, w.t.Used(), "326 read as 26 is never use")
	w.look(plook(kb, potionSlot{0, "Lemon", 325}))
	assert.Equal(t, map[string]int{"Lemon": 1}, w.t.Used(), "a real use afterwards counts")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Lemon", 326}))
	w.lookAfter(plook(kb, potionSlot{0, "Lemon", 26}), 60, false)
	w.lookAfter(plook(kb, potionSlot{0, "Lemon", 26}), 60, false)
	assert.Empty(t, w.t.Used(), "also with a long time between the looks")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Lemon", 224}))

	w.lookAll("Lemon", []int{22, 22, 2, 224, 224}...)

	assert.Empty(t, w.t.Used(), "224 read as 22 and 2 under the cursor is never use")
	w.look(plook(kb, potionSlot{0, "Lemon", 223}))
	assert.Equal(t, map[string]int{"Lemon": 1}, w.t.Used())

	w = newTrackerWatch()
	w.lookAll("Lemon", []int{10, 1, 10}...)

	assert.Empty(t, w.t.Used(), "10 read as 1 is never use")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Lemon", 13}))
	w.lookAfter(plook(kb, potionSlot{0, "Lemon", 1}), 300, false)
	w.look(plook(kb, potionSlot{0, "Lemon", 13}))
	assert.Empty(t, w.t.Used(), "13 read as 1 after a long time out of sight is never use")

	w = newTrackerWatch()
	w.lookAll("Lemon", []int{13, 1, 0}...)

	assert.Equal(t, map[string]int{"Lemon": 1}, w.t.Used(), "a real drink ending on a prefix is lost, later use is not")

	w = newTrackerWatch()
	w.lookAll("Lemon", []int{100, 99, 9}...)

	assert.Equal(t, map[string]int{"Lemon": 1}, w.t.Used(), "only a leading-digit prefix re-bases")
}

func TestPotionTrackerRefillsAndWindows(t *testing.T) {
	t.Parallel()

	w := newTrackerWatch()
	w.lookAll("Red Potion", []int{40, 39, 90, 89}...)

	assert.Equal(t, map[string]int{"Red Potion": 2}, w.t.Used(), "a rise (buying, looting) is no use")

	w = newTrackerWatch()
	w.lookAll("Red Potion", []int{3, 2, 1, 0, 0}...)

	assert.Equal(t, map[string]int{"Red Potion": 3}, w.t.Used(), "a stack used up shows 0 and all of it counts")
	w.look(plook(kb, potionSlot{0, "Red Potion", 50}))
	w.look(plook(kb, potionSlot{0, "Red Potion", 49}))
	assert.Equal(t, map[string]int{"Red Potion": 4}, w.t.Used(), "buying back up from 0 is no use, the next drink is")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}, potionSlot{1, "Blue Potion", 50}))
	w.lookAfter(plook(kb, potionSlot{0, "Red Potion", 95}, potionSlot{1, "Blue Potion", 50}), 3, true)
	w.lookAfter(plook(kb, potionSlot{0, "Red Potion", 95}, potionSlot{1, "Blue Potion", 50}), 3, true)
	w.look(plook(kb, potionSlot{0, "Red Potion", 94}, potionSlot{1, "Blue Potion", 50}))
	assert.Equal(t, map[string]int{"Red Potion": 1}, w.t.Used(), "counts moving at a shop are no use")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}))
	w.lookAfter(plook(ctl, potionSlot{1, "Blue Potion", 50}), 3, true)
	w.look(plook(kb, potionSlot{0, "Red Potion", 94}))
	assert.Empty(t, w.t.Used(), "a stack out of sight during a money window starts over")

	w = newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Orange", 20}, potionSlot{1, "Blue Potion", 100}, potionSlot{2, "Red Potion", 50}))
	w.look(plook(kb, potionSlot{0, "Orange", 19}, potionSlot{1, "Blue Potion", 97}, potionSlot{2, "Red Potion", 50}))
	assert.Equal(t, map[string]int{"Orange": 1, "Blue Potion": 3}, w.t.Used(), "several slots changing are each counted")

	w = newTrackerWatch()
	w.look(valobj.PotionLook{Looked: true})
	w.look(plook(kb, potionSlot{0, "Scroll", -1}))
	assert.Empty(t, w.t.Used(), "no bar, or no readable count, does nothing")

	// counting off: the looks only set the counts
	tr := NewPotionTracker(DefaultRules())
	now := testTime()
	tr.Observe(plook(kb, potionSlot{0, "Red Potion", 100}), false, now, false)
	tr.Observe(plook(kb, potionSlot{0, "Red Potion", 99}), false, now.Add(3*time.Second), false)
	assert.Empty(t, tr.Used(), "nothing counts while the clock does not run")
	tr.Observe(plook(kb, potionSlot{0, "Red Potion", 98}), true, now.Add(6*time.Second), false)
	assert.Equal(t, map[string]int{"Red Potion": 1}, tr.Used(), "counting carries on from the last count")
}

// otherSlot is a SlotOther read of item in slot index: with a count when
// count >= 0 (a return scroll, pet food), without one when count < 0 (a
// throwing star, whose count the bar's reader never reads).
func otherSlot(index int, item string, count int) valobj.SlotRead {
	return valobj.SlotRead{Index: index, Item: item, Kind: valobj.SlotOther, Count: max(count, 0), CountRead: count >= 0}
}

// withSlots is look with reads added to its slots.
func withSlots(look valobj.PotionLook, reads ...valobj.SlotRead) valobj.PotionLook {
	look.Slots = append(look.Slots, reads...)

	return look
}

// TestPotionTrackerCountsOtherItems holds Phase 16: a return scroll or pet
// food on the bar is counted like a potion, and a throwing star (no count
// read) is not, and leaves the other slots alone.
func TestPotionTrackerCountsOtherItems(t *testing.T) {
	t.Parallel()

	const scroll = "Return Scroll - Nearest Town"

	w := newTrackerWatch()
	w.look(withSlots(plook(kb), otherSlot(0, scroll, 3)))
	w.look(withSlots(plook(kb), otherSlot(0, scroll, 2)))
	assert.Equal(t, map[string]int{scroll: 1}, w.t.Used(), "a scroll going 3 to 2 is one used")

	w = newTrackerWatch()
	w.look(withSlots(plook(kb), otherSlot(0, "Pet Food", 10)))
	w.look(withSlots(plook(kb), otherSlot(0, "Pet Food", 9)))
	w.look(withSlots(plook(kb), otherSlot(0, "Pet Food", 8)))
	assert.Equal(t, map[string]int{"Pet Food": 2}, w.t.Used(), "pet food is counted")

	w = newTrackerWatch()
	w.look(withSlots(plook(kb, potionSlot{0, "Red Potion", 100}, potionSlot{1, "Blue Potion", 50}), otherSlot(2, "Subi Throwing Stars", -1)))
	require.Len(t, w.t.stacks, 2, "no stack is made for a star: only the two potions make stacks")

	w.look(withSlots(plook(kb, potionSlot{0, "Red Potion", 99}, potionSlot{1, "Blue Potion", 48}), otherSlot(2, "Subi Throwing Stars", -1)))
	assert.Equal(t, map[string]int{"Red Potion": 1, "Blue Potion": 2}, w.t.Used(), "the stars leave the other slots' counts alone")
	require.Len(t, w.t.stacks, 2)

	for i := range w.t.stacks {
		assert.NotEqual(t, "Subi Throwing Stars", w.t.stacks[i].item)
	}
}

// TestPotionPrices holds the cost to made-up prices (the table's own are
// not shipped): the player's price wins, an item without one costs 0.
func TestPotionPrices(t *testing.T) {
	t.Parallel()

	table := &entity.PotionTable{Items: []entity.PotionItem{
		{Name: "Red Potion", Kind: entity.PotionConsumable},
		{Name: "Blue Potion", Kind: entity.PotionConsumable, Price: 31},
		{Name: "Sap of Ancient Tree", Kind: entity.PotionConsumable, Unpriced: true},
	}}

	prices := NewPotionPrices(table, map[string]int64{"Red Potion": 7, "Orange Potion": 13, "Bad": -4})
	assert.Equal(t, int64(7), prices.Get("Red Potion"), "the player's own price")
	assert.Equal(t, int64(31), prices.Get("Blue Potion"), "the table's price where the player set none")
	assert.Equal(t, int64(13), prices.Get("Orange Potion"), "a price for an item the table lacks")
	assert.Zero(t, prices.Get("Mystery Food"), "an item with no price costs nothing")
	assert.Zero(t, prices.Get("Bad"), "a negative price is dropped")

	w := newTrackerWatch()
	w.look(plook(kb, potionSlot{0, "Red Potion", 100}, potionSlot{1, "Orange Potion", 50}, potionSlot{2, "Blue Potion", 80}, potionSlot{3, "Mystery Food", 9}))
	w.look(plook(kb, potionSlot{0, "Red Potion", 97}, potionSlot{1, "Orange Potion", 48}, potionSlot{2, "Blue Potion", 79}, potionSlot{3, "Mystery Food", 8}))
	assert.Equal(t, int64(3*7+2*13+31), prices.Cost(w.t.Used()), "each kind at its own price, %v", usedText(w.t.Used()))
	assert.Zero(t, NewPotionPrices(nil, nil).Cost(w.t.Used()), "no prices at all cost nothing")
	assert.Equal(t, []string{"Mystery Food"}, prices.Unpriced(w.t.Used()))
	assert.Equal(t, []valobj.PotionUse{
		{Item: "Blue Potion", Count: 1, Price: 31}, {Item: "Mystery Food", Count: 1}, {Item: "Orange Potion", Count: 2, Price: 13},
		{Item: "Red Potion", Count: 3, Price: 7},
	}, prices.Uses(w.t.Used()))
}
