package domain

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// potionStack is one stack on the bar: its item, its count at the last look
// that counted it and when that was, and the slot it sits in in each layout
// it has been seen in (none while out of sight).
type potionStack struct {
	item  string
	count int
	seen  time.Time
	at    map[string]int
	// pending is a big drop waiting to be seen a second time.
	pending    int
	hasPending bool
	// lastUse is (count after, count before) of the use at the last
	// look, undone if the next look is the count before again.
	lastUse    [2]int
	hasLastUse bool
}

// PotionTracker counts what is used from the potion bar: a stack's count
// going down is a use. Every slot whose count the bar's reader reads is
// tracked: potions, foods, pet food and scrolls (never skills, and never
// throwing stars, whose count is not read: the Use tab counts them).
//
// A stack is told apart by its item and its count history, not by its place
// alone: in one layout each slot is its own stack; when the bar flips to
// another layout (or an item is moved) a stack is found again by its item
// and count, and when that is ambiguous nothing is counted for the item and
// it starts over. A stack out of sight keeps its count. A rise (buying,
// looting) is no use and becomes the new count. A drop bigger than drinking
// could explain since the stack was last counted is a move, a trade or a
// misread, and starts over without counting. A look with a shop, storage or
// trade window open starts everything over. Only looks made while counting
// count; the others just set the counts, and a pause clears them, so town
// time never counts.
//
// It is owned by the Session and used by one goroutine.
type PotionTracker struct {
	rules PotionTrackerRules
	// used is how many of each item were used since the counting began.
	used     map[string]int
	stacks   []*potionStack
	lastLook time.Time
	looked   bool
}

// NewPotionTracker builds the tracker from rules.Potions.
func NewPotionTracker(rules Rules) *PotionTracker {
	t := &PotionTracker{rules: rules.Potions}
	t.Reset()

	return t
}

// Reset forgets what was used, and every stack.
func (t *PotionTracker) Reset() {
	t.used = map[string]int{}
	t.Pause()
}

// Pause forgets every stack: what is drunk or bought until the next look
// that counts is not counted.
func (t *PotionTracker) Pause() {
	t.stacks = nil
	t.looked = false
}

// Used is how many of each item were used, by name.
func (t *PotionTracker) Used() map[string]int {
	out := make(map[string]int, len(t.used))

	for name, n := range t.used {
		if n > 0 {
			out[name] = n
		}
	}

	return out
}

// usedFrom is how many of each item were used between two of Used's
// answers, before and after. Only counts above the one before are kept: a
// misread undone after before was taken can leave a count below it.
func usedFrom(before, after map[string]int) map[string]int {
	out := map[string]int{}

	for name, n := range after {
		if n > before[name] {
			out[name] = n - before[name]
		}
	}

	return out
}

// allowedDrop is the most one stack can lose to drinking in seconds.
func (t *PotionTracker) allowedDrop(seconds float64) int {
	return int(t.rules.DrinkRate * math.Min(math.Max(seconds, t.rules.RateMinSeconds), t.rules.RateMaxSeconds))
}

// Observe takes in a look at the bar: counting is whether the session's
// clock runs, window whether a shop, storage or trade window is open.
func (t *PotionTracker) Observe(look valobj.PotionLook, counting bool, now time.Time, window bool) {
	if t.looked && now.Sub(t.lastLook).Seconds() > t.rules.LookGapSeconds {
		t.stacks = nil
	}

	t.lastLook, t.looked = now, true

	if window {
		// Counts move for other reasons there.
		t.stacks, counting = nil, false
	}

	if !look.Seen {
		return
	}

	layout := look.Bar.Layout
	here := map[int]bool{}

	var fresh []valobj.SlotRead

	for i := range look.Slots {
		s := look.Slots[i]

		switch s.Kind {
		case valobj.SlotSkill, valobj.SlotEmpty:
			continue
		}

		if len(s.Item) == 0 {
			// Something that cannot be named: its stack is left alone.
			here[s.Index] = true

			continue
		}

		stack := t.at(layout, s.Index)

		switch {
		case stack != nil && stack.item == s.Item:
			here[s.Index] = true

			if s.CountRead {
				t.count(stack, s.Count, counting, now)
			}
		case s.CountRead:
			// The stack that was here is gone: found again below, by
			// item and count.
			fresh = append(fresh, s)
		}
	}

	for i := range t.stacks {
		// What left its slot has no place in this layout any more.
		if index, ok := t.stacks[i].at[layout]; ok && !here[index] {
			delete(t.stacks[i].at, layout)
		}
	}

	var loose []*potionStack

	for i := range t.stacks {
		if _, ok := t.stacks[i].at[layout]; !ok {
			loose = append(loose, t.stacks[i])
		}
	}

	var items []string

	for i := range fresh {
		if !contains(items, fresh[i].Item) {
			items = append(items, fresh[i].Item)
		}
	}

	for i := range items {
		var (
			old   []*potionStack
			slots []valobj.SlotRead
		)

		for j := range loose {
			if loose[j].item == items[i] {
				old = append(old, loose[j])
			}
		}

		for j := range fresh {
			if fresh[j].Item == items[i] {
				slots = append(slots, fresh[j])
			}
		}

		t.place(layout, old, slots, counting, now)
	}
}

// contains is true when xs holds x.
func contains(xs []string, x string) bool {
	for i := range xs {
		if xs[i] == x {
			return true
		}
	}

	return false
}

// at is the stack in a layout's slot, or nil.
func (t *PotionTracker) at(layout string, index int) *potionStack {
	for i := range t.stacks {
		if got, ok := t.stacks[i].at[layout]; ok && got == index {
			return t.stacks[i]
		}
	}

	return nil
}

// place puts slots that hold an item no stack in this layout sits in onto
// that item's stacks out of sight.
func (t *PotionTracker) place(layout string, old []*potionStack, slots []valobj.SlotRead, counting bool, now time.Time) {
	type pair struct {
		stack *potionStack
		slot  valobj.SlotRead
	}

	var (
		pairs []pair
		rest  []valobj.SlotRead
	)

	for i := range slots {
		// The same count: surely the same stack.
		same := -1

		for j := range old {
			if old[j].count == slots[i].Count {
				same = j

				break
			}
		}

		if same >= 0 {
			pairs = append(pairs, pair{stack: old[same], slot: slots[i]})
			old = append(old[:same:same], old[same+1:]...)

			continue
		}

		rest = append(rest, slots[i])
	}

	switch {
	case len(old) == 1 && len(rest) == 1:
		// One of each: the count moved by use (or a rise, or a misread).
		pairs = append(pairs, pair{stack: old[0], slot: rest[0]})
		rest = nil
	case len(old) > 0 && len(rest) > 0:
		// Which is which cannot be told: the item starts over.
		kept := t.stacks[:0:0]

		for i := range t.stacks {
			gone := false

			for j := range old {
				if t.stacks[i] == old[j] {
					gone = true
				}
			}

			if !gone {
				kept = append(kept, t.stacks[i])
			}
		}

		t.stacks = kept
	}

	for i := range pairs {
		t.count(pairs[i].stack, pairs[i].slot.Count, counting, now)
		t.claim(pairs[i].stack, layout, pairs[i].slot.Index)
	}

	for i := range rest {
		stack := &potionStack{item: rest[i].Item, count: rest[i].Count, seen: now, at: map[string]int{}}
		t.stacks = append(t.stacks, stack)
		t.claim(stack, layout, rest[i].Index)
	}
}

// claim puts a stack in a layout's slot, taking it from any other.
func (t *PotionTracker) claim(stack *potionStack, layout string, index int) {
	for i := range t.stacks {
		if other := t.stacks[i]; other != stack {
			if got, ok := other.at[layout]; ok && got == index {
				delete(other.at, layout)
			}
		}
	}

	stack.at[layout] = index
}

// count takes in a stack's new count.
func (t *PotionTracker) count(stack *potionStack, count int, counting bool, now time.Time) {
	before, undo, hadUndo := stack.count, stack.lastUse, stack.hasLastUse
	stack.hasLastUse = false

	if count < before && strings.HasPrefix(strconv.Itoa(before), strconv.Itoa(count)) {
		// "224" read as "22" or "2": the mouse cursor or a popup hides the
		// last digits (a drink that really ends on such a count, 13 -> 1,
		// is lost too: accepted). Never a use; the count starts over.
		stack.count, stack.seen, stack.hasPending = count, now, false

		return
	}

	switch {
	case counting && count < before:
		drop := before - count
		if drop <= t.allowedDrop(now.Sub(stack.seen).Seconds()) {
			if drop > t.rules.MaxStep && !(stack.hasPending && stack.pending == count) {
				stack.pending, stack.hasPending = count, true
				stack.lastUse, stack.hasLastUse = undo, hadUndo

				return
			}

			t.used[stack.item] += drop
			// Undone if the next look is the count before again.
			stack.lastUse, stack.hasLastUse = [2]int{count, before}, true
		}
	case counting && hadUndo && undo == [2]int{before, count}:
		// Back to the count before a use: that was a misread.
		t.used[stack.item] -= count - before
	}

	stack.count, stack.seen, stack.hasPending = count, now, false
}

// PotionPrices is what each item costs: the player's own price where one is
// set, else the table's (zero: the table's prices are not shipped).
type PotionPrices struct {
	items  map[string]entity.PotionItem
	custom map[string]int64
}

// NewPotionPrices is the prices of the table's items and the player's own
// (Settings.PotionPrices; a negative price is dropped).
func NewPotionPrices(table *entity.PotionTable, custom map[string]int64) PotionPrices {
	p := PotionPrices{items: map[string]entity.PotionItem{}, custom: map[string]int64{}}

	if table != nil {
		for i := range table.Items {
			p.items[table.Items[i].Name] = table.Items[i]
		}
	}

	for name, price := range custom {
		if price >= 0 {
			p.custom[name] = price
		}
	}

	return p
}

// Get is an item's price.
func (p PotionPrices) Get(name string) int64 {
	if price, ok := p.custom[name]; ok {
		return price
	}

	return p.items[name].Price
}

// Cost is what the used items cost, by their prices.
func (p PotionPrices) Cost(used map[string]int) int64 {
	var sum int64

	for name, n := range used {
		sum += int64(n) * p.Get(name)
	}

	return sum
}

// Uses is the used items in name order, with their prices.
func (p PotionPrices) Uses(used map[string]int) []valobj.PotionUse {
	out := make([]valobj.PotionUse, 0, len(used))

	for name, n := range used {
		if n > 0 {
			out = append(out, valobj.PotionUse{Item: name, Count: n, Price: p.Get(name)})
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Item < out[j].Item })

	return out
}

// Unpriced is the used items without a price, in name order.
func (p PotionPrices) Unpriced(used map[string]int) []string {
	var out []string

	for name, n := range used {
		if n > 0 && p.Get(name) == 0 {
			out = append(out, name)
		}
	}

	sort.Strings(out)

	return out
}
