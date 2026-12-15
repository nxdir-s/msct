package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

const (
	potionDir       string = "../../../testdata/synth/potions/"
	potionTablePath string = "../../../assets/potion_table.json"
)

// potionAnswerSlot is one slot of a recorded potion look.
type potionAnswerSlot struct {
	Index       int     `json:"index"`
	Rect        [4]int  `json:"rect"`
	Style       string  `json:"style"`
	Item        *string `json:"item"`
	Kind        *string `json:"kind"`
	Count       *int    `json:"count"`
	Dist        float64 `json:"dist"`
	Dropped     bool    `json:"dropped"`
	Fingerprint *string `json:"fingerprint"`
}

// potionScene is one scene of testdata/synth/potions/scenes.json.
type potionScene struct {
	File     string           `json:"file"`
	Kind     string           `json:"kind"`
	Window   [2]int           `json:"window"`
	At       [2]int           `json:"at"`
	Filtered bool             `json:"filtered"`
	Expect   map[string][]any `json:"expect"`
	Answer   struct {
		Seen   bool               `json:"seen"`
		Layout *string            `json:"layout"`
		Mode   *string            `json:"mode"`
		Scale  *float64           `json:"scale"`
		Slots  []potionAnswerSlot `json:"slots"`
	} `json:"answer"`
}

type potionScenes struct {
	Scenes []potionScene `json:"scenes"`
	Icons  []struct {
		File        string `json:"file"`
		Name        string `json:"name"`
		Fingerprint string `json:"fingerprint"`
	} `json:"icons"`
	Slots []struct {
		File   string  `json:"file"`
		Text   string  `json:"text"`
		Scale  float64 `json:"scale"`
		Rect   [4]int  `json:"rect"`
		Answer *int    `json:"answer"`
	} `json:"slots"`
	Table []struct {
		Item     string    `json:"item"`
		Rows     string    `json:"rows"`
		Row      int       `json:"row"`
		Style    string    `json:"style"`
		Filtered bool      `json:"filtered"`
		Answer   []any     `json:"answer"`
		Nearest  []float64 `json:"nearest"`
	} `json:"table"`
}

func loadPotionScenes(t testing.TB) potionScenes {
	t.Helper()

	data, err := os.ReadFile(potionDir + "scenes.json")
	require.NoError(t, err)

	var doc potionScenes
	require.NoError(t, json.Unmarshal(data, &doc))
	require.NotEmpty(t, doc.Scenes)

	return doc
}

// testPotionTable parses a potion table file.
func testPotionTable(t testing.TB, path string) *entity.PotionTable {
	t.Helper()

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	table, err := entity.ParsePotionTable(data)
	require.NoError(t, err)

	return table
}

// testPotionBar is the reader over the test table of made-up icons in
// testdata/synth/potions.
func testPotionBar(t testing.TB) *PotionBar {
	t.Helper()

	return NewPotionBar(DefaultRules(), testPotionTable(t, potionDir+"table.json"), testCountFont(t))
}

// parseFingerprint reads a fingerprint written as one line of numbers.
func parseFingerprint(t testing.TB, text string) []float32 {
	t.Helper()

	fields := strings.Fields(text)
	out := make([]float32, len(fields))

	for i := range fields {
		v, err := strconv.ParseFloat(fields[i], 32)
		require.NoError(t, err)

		out[i] = float32(v)
	}

	return out
}

// potionsOf is a look's consumables as "index: item count" lines, the
// count "?" when none was read.
func potionsOf(look valobj.PotionLook) []string {
	var out []string

	for i := range look.Slots {
		s := look.Slots[i]
		if s.Kind != valobj.SlotConsumable {
			continue
		}

		count := "?"
		if s.CountRead {
			count = strconv.Itoa(s.Count)
		}

		out = append(out, fmt.Sprintf("%d: %s %s", s.Index, s.Item, count))
	}

	sort.Strings(out)

	return out
}

// answerPotionsOf is the same of the recorded answer.
func answerPotionsOf(sc *potionScene) []string {
	var out []string

	for i := range sc.Answer.Slots {
		s := sc.Answer.Slots[i]
		if s.Kind == nil || *s.Kind != "consumable" {
			continue
		}

		count := "?"
		if s.Count != nil {
			count = strconv.Itoa(*s.Count)
		}

		item := ""
		if s.Item != nil {
			item = *s.Item
		}

		out = append(out, fmt.Sprintf("%d: %s %s", s.Index, item, count))
	}

	sort.Strings(out)

	return out
}

// TestPotionBarOnTheRecordedScenes reads every potion bar drawn in
// testdata/synth/potions and holds the answers to the recorded ones:
// where the bar is, what each slot holds, its count. A count that is read
// is never wrong; a covered or smeared one is no number.
func TestPotionBarOnTheRecordedScenes(t *testing.T) {
	t.Parallel()

	doc := loadPotionScenes(t)
	bar := testPotionBar(t)
	wrong, differ := []string{}, []string{}
	prints, printsOff := 0, 0

	for i := range doc.Scenes {
		sc := &doc.Scenes[i]
		frame := loadFrame(t, potionDir+sc.File)
		pic := valobj.PotionPicture{Frame: frame, At: valobj.Point{X: sc.At[0], Y: sc.At[1]}, Width: sc.Window[0], Height: sc.Window[1]}
		look := bar.Read(pic, valobj.PotionHint{}, sc.Filtered)

		if look.Seen != sc.Answer.Seen {
			differ = append(differ, fmt.Sprintf("%s: seen %v, recorded %v", sc.File, look.Seen, sc.Answer.Seen))

			continue
		}

		if !look.Seen {
			continue
		}

		if sc.Answer.Layout != nil && look.Bar.Layout != *sc.Answer.Layout {
			differ = append(differ, fmt.Sprintf("%s: layout %s, recorded %s", sc.File, look.Bar.Layout, *sc.Answer.Layout))
		}

		if sc.Answer.Scale != nil && math.Abs(look.Bar.Scale-*sc.Answer.Scale) > 1e-6 {
			differ = append(differ, fmt.Sprintf("%s: scale %v, recorded %v", sc.File, look.Bar.Scale, *sc.Answer.Scale))
		}

		got, want := potionsOf(look), answerPotionsOf(sc)
		if strings.Join(got, ", ") != strings.Join(want, ", ") {
			differ = append(differ, fmt.Sprintf("%s: %v, recorded %v", sc.File, got, want))
		}

		kinds := map[int]valobj.SlotKind{}
		for j := range look.Slots {
			kinds[look.Slots[j].Index] = look.Slots[j].Kind
		}

		for j := range sc.Answer.Slots {
			slot := sc.Answer.Slots[j]
			kind := ""

			if slot.Kind != nil {
				kind = *slot.Kind
			}

			if kinds[slot.Index].String() != kind {
				differ = append(differ, fmt.Sprintf("%s slot %d: kind %q, recorded %q", sc.File, slot.Index, kinds[slot.Index].String(), kind))
			}

			if slot.Fingerprint == nil {
				continue
			}

			rect := valobj.Rect{X: slot.Rect[0] - sc.At[0], Y: slot.Rect[1] - sc.At[1], W: slot.Rect[2], H: slot.Rect[3]}
			printed, ok := bar.icons.fingerprint(frame, rect, slot.Style == "controller", false)
			fp := printed.fp
			prints++

			if !ok || !sameFingerprint(fp, parseFingerprint(t, *slot.Fingerprint)) {
				printsOff++
			}
		}

		// what the scene shows: a count read is the drawn one
		for j := range look.Slots {
			s := look.Slots[j]
			if s.Kind != valobj.SlotConsumable || !s.CountRead {
				continue
			}

			shown, ok := sc.Expect[strconv.Itoa(s.Index)]
			if sc.Expect != nil && ok && shown[1] != nil && int(shown[1].(float64)) != s.Count {
				wrong = append(wrong, fmt.Sprintf("%s slot %d: %d, shows %v", sc.File, s.Index, s.Count, shown[1]))
			}

			if sc.Expect != nil && ok && shown[1] == nil {
				wrong = append(wrong, fmt.Sprintf("%s slot %d: %d, its count is hidden", sc.File, s.Index, s.Count))
			}

			if sc.Expect != nil && ok && shown[0].(string) != s.Item {
				wrong = append(wrong, fmt.Sprintf("%s slot %d: %s, shows %v", sc.File, s.Index, s.Item, shown[0]))
			}
		}
	}

	t.Logf("%d scenes: %d answers differ from the recorded ones; %d of %d slot fingerprints differ by more than 1e-3",
		len(doc.Scenes), len(differ), printsOff, prints)

	for i := range differ {
		t.Log("  " + differ[i])
	}

	assert.Empty(t, wrong, "a wrong count or item")
	assert.Empty(t, differ, "every answer is the recorded one")
	assert.Zero(t, printsOff, "every fingerprint is the recorded one")
}

// TestPotionBarReadsTheReturnScrollsCount holds Phase 16: a return scroll
// is counted, so its count is read. Every scene draws "500" on its
// scroll's slot (tools/parity/ref_scenes.py): a count read there is 500,
// never another number.
func TestPotionBarReadsTheReturnScrollsCount(t *testing.T) {
	t.Parallel()

	doc := loadPotionScenes(t)
	bar := testPotionBar(t)
	slots, read := 0, 0

	for i := range doc.Scenes {
		sc := &doc.Scenes[i]
		frame := loadFrame(t, potionDir+sc.File)
		pic := valobj.PotionPicture{Frame: frame, At: valobj.Point{X: sc.At[0], Y: sc.At[1]}, Width: sc.Window[0], Height: sc.Window[1]}
		look := bar.Read(pic, valobj.PotionHint{}, sc.Filtered)

		for j := range look.Slots {
			s := &look.Slots[j]
			if s.Item != "Return Scroll" {
				continue
			}

			slots++

			assert.Equal(t, valobj.SlotOther, s.Kind, "%s slot %d", sc.File, s.Index)

			if !s.CountRead {
				continue
			}

			read++

			assert.Equal(t, 500, s.Count, "%s slot %d", sc.File, s.Index)
		}
	}

	t.Logf("%d return scroll slots, %d counts read", slots, read)

	assert.NotZero(t, slots, "the scenes show a return scroll")
	assert.NotZero(t, read, "a return scroll's count is read")
}

// sameFingerprint is true when two fingerprints agree to the 4 decimals
// scenes.json keeps.
func sameFingerprint(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1.5e-4 {
			return false
		}
	}

	return true
}

func TestPotionBarAndPartyBarsAreThePorts(t *testing.T) {
	var potions ports.PotionReader = testPotionBar(t)

	var party ports.PartyReader = NewPartyBars(DefaultRules(), testPartyShape(t))

	assert.NotNil(t, potions)
	assert.NotNil(t, party)
}

// TestPotionIconsMakeTheRecordedFingerprints fingerprints the test table's
// icons and holds the fingerprints to the recorded ones.
func TestPotionIconsMakeTheRecordedFingerprints(t *testing.T) {
	t.Parallel()

	doc := loadPotionScenes(t)
	bar := testPotionBar(t)

	for i := range doc.Icons {
		ic := doc.Icons[i]
		frame := loadFrame(t, potionDir+ic.File)
		printed, ok := bar.icons.fingerprint(frame, valobj.Rect{W: frame.Width, H: frame.Height}, false, true)
		fp := printed.fp
		require.True(t, ok, ic.Name)
		assert.True(t, sameFingerprint(fp, parseFingerprint(t, ic.Fingerprint)), "%s: %v", ic.Name, fp)
	}
}

// TestPotionCountsInTheControllersPlace reads counts drawn where the
// controller's slots put them.
func TestPotionCountsInTheControllersPlace(t *testing.T) {
	t.Parallel()

	doc := loadPotionScenes(t)
	bar := testPotionBar(t)
	read := 0

	for i := range doc.Slots {
		s := doc.Slots[i]
		frame := loadFrame(t, potionDir+s.File)
		rect := valobj.Rect{X: s.Rect[0], Y: s.Rect[1], W: s.Rect[2], H: s.Rect[3]}
		got, ok := bar.count(frame, rect, s.Scale, true, nil, false)
		n := got.n

		if s.Answer == nil {
			assert.False(t, ok, "%s: no number is recorded", s.File)

			continue
		}

		read++

		if assert.True(t, ok, s.File) {
			assert.Equal(t, *s.Answer, n, s.File)
		}
	}

	assert.Equal(t, 23, read)
}

// TestPotionTableIdentifiesItsOwnRows holds the real potion table's
// identify to the recorded one on every fingerprint the table records:
// the same item, or none, plain and filtered, in both slot styles.
func TestPotionTableIdentifiesItsOwnRows(t *testing.T) {
	t.Parallel()

	doc := loadPotionScenes(t)
	table := testPotionTable(t, potionTablePath)
	icons := newPotionIcons(DefaultRules().Potion, table)
	byName := map[string]*entity.PotionItem{}

	for i := range table.Items {
		byName[table.Items[i].Name] = &table.Items[i]
	}

	for i := range doc.Table {
		row := doc.Table[i]
		it := byName[row.Item]
		require.NotNil(t, it, row.Item)

		var rows [][]float32

		switch row.Rows {
		case "seen":
			rows = it.Seen
		case "seen_controller":
			rows = it.SeenController
		case "seen_filtered":
			rows = it.SeenFiltered
		case "seen_controller_filtered":
			rows = it.SeenControllerFiltered
		}

		require.Less(t, row.Row, len(rows))

		match, ok := icons.identify(rows[row.Row], row.Style == "controller", row.Filtered)
		k, dist := match.index, match.dist
		where := fmt.Sprintf("%s %s[%d] %s filtered=%v", row.Item, row.Rows, row.Row, row.Style, row.Filtered)

		if row.Answer == nil {
			assert.False(t, ok, "%s: none is recorded", where)

			continue
		}

		if assert.True(t, ok, where) {
			assert.Equal(t, row.Answer[0], icons.items[k].Name, where)
			assert.InDelta(t, row.Answer[2].(float64), dist, 1e-4, where)
		}
	}
}

// A look that starts from the bar of the look before it (Hint.Last), and
// the count runs it read, answers what a look from nothing answers; so
// does one that starts from a bar of the other layout, or of another size,
// which it finds out is not there.
func TestPotionBarStartsFromTheLastBar(t *testing.T) {
	t.Parallel()

	doc := loadPotionScenes(t)
	bar := testPotionBar(t)

	var keyboard, controller valobj.BarLook

	checked := 0

	for i := range doc.Scenes {
		sc := &doc.Scenes[i]
		if !sc.Answer.Seen || (sc.Kind != "keyboard" && sc.Kind != "controller") {
			continue
		}

		frame := loadFrame(t, potionDir+sc.File)
		pic := valobj.PotionPicture{Frame: frame, At: valobj.Point{X: sc.At[0], Y: sc.At[1]}, Width: sc.Window[0], Height: sc.Window[1]}
		cold := bar.Read(pic, valobj.PotionHint{}, sc.Filtered)

		last, ok := bar.BarFromLook(cold, sc.Window[0], sc.Window[1])
		require.True(t, ok, sc.File)

		runs := map[int]valobj.GlyphRun{}
		for j := range cold.Slots {
			if cold.Slots[j].Run.Status == valobj.RunOK {
				runs[cold.Slots[j].Index] = cold.Slots[j].Run
			}
		}

		warm := bar.Read(pic, valobj.PotionHint{Last: last, Runs: runs}, sc.Filtered)
		assert.Equal(t, potionsOf(cold), potionsOf(warm), "%s: from its own bar", sc.File)
		assert.Equal(t, cold.Bar.Layout, warm.Bar.Layout, sc.File)

		other := controller
		if last.Layout == valobj.LayoutController {
			other = keyboard
		}

		if other.Layout != "" {
			flipped := bar.Read(pic, valobj.PotionHint{Last: other}, sc.Filtered)
			assert.Equal(t, potionsOf(cold), potionsOf(flipped), "%s: from the other layout's bar", sc.File)
			assert.Equal(t, cold.Bar.Layout, flipped.Bar.Layout, sc.File)
		}

		if last.Layout == valobj.LayoutController {
			controller = last
		} else {
			keyboard = last
		}

		checked++
	}

	assert.Greater(t, checked, 20)
}

// The bar read on a part of a bigger picture (a view sharing its pixels,
// rows wider than the part) answers what it answers on a picture of that
// part alone, as domain.Screen reads it.
func TestPotionBarReadsAViewOfABiggerPicture(t *testing.T) {
	t.Parallel()

	doc := loadPotionScenes(t)
	bar := testPotionBar(t)

	for i := range doc.Scenes {
		sc := &doc.Scenes[i]
		if !sc.Answer.Seen || sc.Kind != "keyboard" {
			continue
		}

		part := loadFrame(t, potionDir+sc.File)
		whole := pixel.NewFrame(sc.Window[0], sc.Window[1])
		fillFrame(whole, 40)

		for y := range part.Height {
			copy(whole.Pix[(sc.At[1]+y)*whole.Stride+sc.At[0]*4:], part.Pix[y*part.Stride:y*part.Stride+part.Width*4])
		}

		want := bar.Read(valobj.PotionPicture{Frame: part, At: valobj.Point{X: sc.At[0], Y: sc.At[1]}, Width: sc.Window[0], Height: sc.Window[1]}, valobj.PotionHint{}, sc.Filtered)

		box := bar.GrabBox(whole.Width, whole.Height, valobj.BarLook{})
		view, ok := pixel.View(whole, box)
		require.True(t, ok)

		got := bar.Read(valobj.PotionPicture{Frame: view, At: valobj.Point{X: box.X, Y: box.Y}, Width: whole.Width, Height: whole.Height}, valobj.PotionHint{}, sc.Filtered)
		assert.Equal(t, potionsOf(want), potionsOf(got), sc.File)

		return
	}

	t.Fatal("no keyboard scene")
}
