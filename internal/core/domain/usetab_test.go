package domain

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

const (
	starTablePath   string = "../../../assets/star_table.json"
	useTabDir       string = "../../../testdata/frames/"
	useTabFixture   string = useTabDir + "usetab.json"
	writeStarsEnv   string = "MSCT_WRITE_STARS"
	starTableRowTol        = 0.01
)

// useTabSlot is one slot of testdata/frames/usetab.json.
type useTabSlot struct {
	Index int    `json:"index"`
	Item  string `json:"item"`
	Star  bool   `json:"star"`
	Count int    `json:"count"`
}

// useTabFile is testdata/frames/usetab.json.
type useTabFile struct {
	Frames   []string `json:"frames"`
	Repeat   int      `json:"repeat"`
	MesosBox struct {
		X         int     `json:"x"`
		Y         int     `json:"y"`
		W         int     `json:"w"`
		H         int     `json:"h"`
		Scale     float64 `json:"scale"`
		LineWidth int     `json:"line_width"`
	} `json:"mesos_box"`
	Slots []useTabSlot `json:"slots"`
	Total int          `json:"total"`
}

// box is the inventory's mesos box in the thinned crops.
func (f *useTabFile) box() valobj.MesosSpot {
	b := f.MesosBox

	return valobj.MesosSpot{Rect: valobj.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H}, Scale: b.Scale, LineWidth: b.LineWidth}
}

func loadUseTabFile(t testing.TB) *useTabFile {
	t.Helper()

	data, err := os.ReadFile(useTabFixture)
	require.NoError(t, err)

	var file useTabFile
	require.NoError(t, json.Unmarshal(data, &file))

	return &file
}

// loadUseTabFrame is a fixture crop as the look reads it: thinned.
func loadUseTabFrame(t testing.TB, file *useTabFile, name string) *valobj.Frame {
	t.Helper()

	return Thinned(loadFrame(t, useTabDir+name), valobj.Repeat{N: file.Repeat}, nil)
}

func testStarTable(t testing.TB) *entity.StarTable {
	t.Helper()

	data, err := os.ReadFile(starTablePath)
	require.NoError(t, err)

	table, err := entity.ParseStarTable(data)
	require.NoError(t, err)

	return table
}

func testUseTab(t testing.TB) *UseTab {
	t.Helper()

	return NewUseTab(DefaultRules(), testStarTable(t), testCountFont(t))
}

// wantStars is the star slots the fixture holds.
func wantStars(file *useTabFile) map[int]int {
	want := map[int]int{}

	for i := range file.Slots {
		if file.Slots[i].Star {
			want[file.Slots[i].Index] = file.Slots[i].Count
		}
	}

	return want
}

func starsOf(look valobj.StarLook) map[int]int {
	got := map[int]int{}

	for i := range look.Slots {
		got[look.Slots[i].Index] = look.Slots[i].Count
	}

	return got
}

func TestUseTabReadsTheFixtures(t *testing.T) {
	file := loadUseTabFile(t)
	want := wantStars(file)
	items := map[int]string{}

	for i := range file.Slots {
		items[file.Slots[i].Index] = file.Slots[i].Item
	}

	for i := range file.Frames {
		t.Run(file.Frames[i], func(t *testing.T) {
			u := testUseTab(t)
			frame := loadUseTabFrame(t, file, file.Frames[i])

			// Twice: the second read starts from the first one's hints.
			for range 2 {
				look := u.Read(frame, file.box(), false)
				require.Equal(t, valobj.LookOK, look.Status, look.Why)
				assert.Equal(t, want, starsOf(look))
				assert.Equal(t, file.Total, look.Total)

				for k := range look.Slots {
					assert.Equal(t, items[look.Slots[k].Index], look.Slots[k].Kind, "slot %d", look.Slots[k].Index)
				}
			}
		})
	}
}

func TestUseTabOnlyTheInventoryBox(t *testing.T) {
	file := loadUseTabFile(t)
	u := testUseTab(t)
	frame := loadUseTabFrame(t, file, file.Frames[0])

	shop := file.box()
	shop.LineWidth = shopLineWidth

	look := u.Read(frame, shop, false)
	assert.Equal(t, valobj.LookNotFound, look.Status)
	assert.Equal(t, starWhyBox, look.Why)

	assert.Equal(t, valobj.LookNotFound, u.Read(nil, file.box(), false).Status)
}

func TestUseTabNoGridNoRead(t *testing.T) {
	file := loadUseTabFile(t)
	u := testUseTab(t)
	frame := loadUseTabFrame(t, file, file.Frames[0])

	// The box moved far from where the grid is: no gutters there.
	box := file.box()
	box.Rect.X += 17
	box.Rect.Y += 13

	look := u.Read(frame, box, false)
	assert.Equal(t, valobj.LookNotFound, look.Status)
}

// paint fills r of the frame with one colour (blue, green, red).
func paint(f *valobj.Frame, r valobj.Rect, bgr [3]uint8) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			px := f.Pix[y*f.Stride+x*4:]
			px[0], px[1], px[2] = bgr[0], bgr[1], bgr[2]
		}
	}
}

// designRect is a rect given in design pixels from the grid's origin, in
// the frame's whole pixels.
func designRect(origin valobj.PointF, scale float64, d [4]float64) valobj.Rect {
	x0, y0 := roundHalfEven(origin.X+d[0]*scale), roundHalfEven(origin.Y+d[1]*scale)
	x1, y1 := roundHalfEven(origin.X+d[2]*scale), roundHalfEven(origin.Y+d[3]*scale)

	return valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func TestUseTabAnotherTabIsNotFound(t *testing.T) {
	file := loadUseTabFile(t)
	u := testUseTab(t)
	frame := pixel.Copy(loadUseTabFrame(t, file, file.Frames[0]))
	grid, ok := u.Grid(frame, file.box())
	require.True(t, ok)

	// The Use tab drawn as the others are, grey: another tab is open.
	paint(frame, designRect(grid.Origin, file.box().Scale, u.rules.Tab), [3]uint8{175, 172, 172})

	look := u.Read(frame, file.box(), false)
	assert.Equal(t, valobj.LookNotFound, look.Status)
	assert.Equal(t, starWhyTab, look.Why)
}

func TestUseTabScrolledIsNotFound(t *testing.T) {
	file := loadUseTabFile(t)
	u := testUseTab(t)
	frame := pixel.Copy(loadUseTabFrame(t, file, file.Frames[0]))
	grid, ok := u.Grid(frame, file.box())
	require.True(t, ok)

	// No thumb at the top of the scroll bar.
	paint(frame, designRect(grid.Origin, file.box().Scale, u.rules.Thumb), [3]uint8{230, 230, 230})

	look := u.Read(frame, file.box(), false)
	assert.Equal(t, valobj.LookNotFound, look.Status)
	assert.Equal(t, starWhyScrolled, look.Why)
}

func TestUseTabCoveredStarIsUnclear(t *testing.T) {
	file := loadUseTabFile(t)
	u := testUseTab(t)
	frame := pixel.Copy(loadUseTabFrame(t, file, file.Frames[0]))
	grid, ok := u.Grid(frame, file.box())
	require.True(t, ok)

	// Half of a star slot under a window's grey: nobody can tell.
	rect := u.SlotRect(grid.Origin, file.box().Scale, 5)
	rect.W /= 2
	paint(frame, rect, [3]uint8{90, 90, 90})

	look := u.Read(frame, file.box(), false)
	assert.Equal(t, valobj.LookUnclear, look.Status)
	assert.Equal(t, 0, look.Total)
}

func TestUseTabHiddenCountIsUnclear(t *testing.T) {
	file := loadUseTabFile(t)
	u := testUseTab(t)
	frame := pixel.Copy(loadUseTabFrame(t, file, file.Frames[0]))
	grid, ok := u.Grid(frame, file.box())
	require.True(t, ok)

	// Something over the gutter right of a star slot: a last digit could
	// be hidden there.
	scale := file.box().Scale
	rect := u.SlotRect(grid.Origin, scale, 6)
	gutter := valobj.Rect{X: rect.X + rect.W - 2, Y: rect.Y, W: roundHalfEven((u.rules.PitchX-u.rules.SlotW)*scale) + 3, H: rect.H}
	paint(frame, gutter, [3]uint8{60, 60, 60})

	look := u.Read(frame, file.box(), false)
	assert.Equal(t, valobj.LookUnclear, look.Status)
}

func TestUseTabRecolouredFoodIsStillNoStar(t *testing.T) {
	file := loadUseTabFile(t)
	u := testUseTab(t)
	frame := pixel.Copy(loadUseTabFrame(t, file, file.Frames[0]))
	grid, ok := u.Grid(frame, file.box())
	require.True(t, ok)

	// The meat in slot 17 with its blue and red swapped: a food the table
	// has never seen, far from every star.
	rect := u.SlotRect(grid.Origin, file.box().Scale, 17)

	for y := rect.Y; y < rect.Y+rect.H; y++ {
		for x := rect.X; x < rect.X+rect.W; x++ {
			px := frame.Pix[y*frame.Stride+x*4:]
			px[0], px[2] = px[2], px[0]
		}
	}

	m, sure := u.Match(frame, rect, file.box().Scale, grid.Gain, false)
	require.True(t, sure)
	assert.Equal(t, -1, m.Index)
	assert.Greater(t, m.Star, u.rules.StarFar)

	look := u.Read(frame, file.box(), false)
	require.Equal(t, valobj.LookOK, look.Status, look.Why)
	assert.Equal(t, file.Total, look.Total)
}

func TestUseTabUnknownIconNearAStarIsUnclear(t *testing.T) {
	file := loadUseTabFile(t)
	frame := loadUseTabFrame(t, file, file.Frames[0])

	// A table without Wolbi Throwing Stars: its slots are near the other stars
	// but not near enough to be one of them, so the look cannot be sure.
	full := testStarTable(t)
	table := &entity.StarTable{}

	for i := range full.Items {
		if full.Items[i].Name != "Wolbi Throwing Stars" {
			table.Items = append(table.Items, full.Items[i])
		}
	}

	u := NewUseTab(DefaultRules(), table, testCountFont(t))
	look := u.Read(frame, file.box(), false)
	assert.Equal(t, valobj.LookUnclear, look.Status)
	assert.Equal(t, starWhySlot, look.Why)
}

func TestUseTabThinnedTellsAsTheRepeatedPicture(t *testing.T) {
	// A check of thinning only, not of a UI scale of 1: the 2x picture,
	// with the box where it is in it, places the grid where its thinned
	// form does and tells every slot alike. Its counts are another
	// matter: the game draws them on its own pixel grid, which repeating
	// the pixels does not keep, so the reader gets the thinned picture
	// (Screen thins it) and never thins again itself.
	file := loadUseTabFile(t)
	n := file.Repeat
	raw := loadFrame(t, useTabDir+file.Frames[0])
	thin := loadUseTabFrame(t, file, file.Frames[0])
	u := testUseTab(t)

	box := file.box()
	big := box
	big.Rect = valobj.Rect{X: box.Rect.X * n, Y: box.Rect.Y * n, W: box.Rect.W * n, H: box.Rect.H * n}
	big.Scale = box.Scale * float64(n)

	small, ok := u.Grid(thin, box)
	require.True(t, ok)

	large, ok := u.Grid(raw, big)
	require.True(t, ok)

	assert.InDelta(t, small.Origin.X*float64(n), large.Origin.X, float64(n))
	assert.InDelta(t, small.Origin.Y*float64(n), large.Origin.Y, float64(n))

	for i := range u.rules.Columns * u.rules.Rows {
		a, sure := u.Match(thin, u.SlotRect(small.Origin, box.Scale, i), box.Scale, small.Gain, false)
		require.True(t, sure, "slot %d", i)

		b, sure := u.Match(raw, u.SlotRect(large.Origin, big.Scale, i), big.Scale, large.Gain, false)
		require.True(t, sure, "slot %d", i)

		assert.Equal(t, a.Index, b.Index, "slot %d", i)
	}

	look := u.Read(thin, box, false)
	require.Equal(t, valobj.LookOK, look.Status, look.Why)
	assert.Equal(t, file.Total, look.Total)
}

// TestStarTableMatchesTheFixtures checks that assets/star_table.json holds
// the fingerprints the fixtures give, item by item. With MSCT_WRITE_STARS=1
// it writes the table from them instead (writeStarTable): every throwing
// star with its reference prints, then every distinct print of every item
// the fixtures show.
func TestStarTableMatchesTheFixtures(t *testing.T) {
	file := loadUseTabFile(t)

	// Any table will do to make prints: they do not depend on it.
	blank := &entity.StarTable{Items: []entity.StarItem{{Name: "any", Seen: [][]float32{make([]float32, entity.PotionFingerprintLen)}}}}
	u := NewUseTab(DefaultRules(), blank, testCountFont(t))
	box := file.box()

	var all []starTablePrint

	// gh3 and gh4 are gh1's pixels again.
	names := []string{"usetab_gh1.png", "usetab_gh2.png"}

	for n := range names {
		name := names[n]
		frame := loadUseTabFrame(t, file, name)
		grid, ok := u.Grid(frame, box)
		require.True(t, ok, name)

		for i := range file.Slots {
			s := &file.Slots[i]
			fp, ok := u.Print(frame, u.SlotRect(grid.Origin, box.Scale, s.Index), box.Scale, grid.Gain)
			require.True(t, ok, "%s slot %d", name, s.Index)

			all = append(all, starTablePrint{item: s.Item, star: s.Star, fp: fp})
		}
	}

	if os.Getenv(writeStarsEnv) == "1" {
		writeStarTable(t, u, all)
	}

	table := testStarTable(t)
	byName := map[string]*entity.StarItem{}

	for i := range table.Items {
		byName[table.Items[i].Name] = &table.Items[i]
	}

	for i := range all {
		p := &all[i]
		item, ok := byName[p.item]
		require.True(t, ok, p.item)

		if p.star {
			assert.Equal(t, entity.StarThrowing, item.Kind, p.item)
		} else {
			assert.Equal(t, entity.StarDecoy, item.Kind, p.item)
		}

		best := math.Inf(1)
		for k := range item.Seen {
			best = min(best, float64(u.icons.distance(p.fp, item.Seen[k])))
		}

		assert.LessOrEqual(t, best, starTableRowTol, p.item)
	}
}

// starTablePrint is a fixture slot's fingerprint and what the slot holds.
type starTablePrint struct {
	item string
	star bool
	fp   []float32
}

// writeStarTable writes assets/star_table.json: every throwing star of the
// game (starIcons) by item ID, with the distinct prints the fixtures show of
// it and its reference prints (made from the icons when
// assets/throwingstars/ is here, else kept from the shipped table), then the
// decoys the fixtures show, in the order they appear.
func writeStarTable(t *testing.T, u *UseTab, all []starTablePrint) {
	t.Helper()

	type row = []float64

	type item struct {
		Name         string `json:"name"`
		ItemID       int    `json:"item_id"`
		Kind         string `json:"kind"`
		Seen         []row  `json:"seen"`
		SeenFiltered []row  `json:"seen_filtered"`
		Reference    []row  `json:"reference,omitempty"`
		prints       [][]float32
	}

	rounded := func(fp []float32) row {
		r := make(row, len(fp))
		for k := range fp {
			r[k] = math.Round(float64(fp[k])*refRound) / refRound
		}

		return r
	}

	var refs map[int][][]float32
	if haveStarIcons() {
		refs = allReferencePrints(t)
	} else {
		refs = map[int][][]float32{}
		shipped := testStarTable(t)

		for i := range shipped.Items {
			if shipped.Items[i].ItemID > 0 {
				refs[shipped.Items[i].ItemID] = shipped.Items[i].Reference
			}
		}
	}

	var items []*item

	index := map[string]*item{}
	icons := starIcons()

	for i := range icons {
		it := &item{Name: icons[i].name, ItemID: icons[i].id, Kind: "star", Seen: []row{}, SeenFiltered: []row{}}
		ref := refs[icons[i].id]
		require.NotEmpty(t, ref, "no reference prints for %s", icons[i].name)

		for k := range ref {
			it.Reference = append(it.Reference, rounded(ref[k]))
		}

		index[it.Name] = it
		items = append(items, it)
	}

	for i := range all {
		p := &all[i]

		it, ok := index[p.item]
		if !ok {
			require.False(t, p.star, "%s is a star the table does not list", p.item)

			it = &item{Name: p.item, Kind: "decoy", SeenFiltered: []row{}}
			index[p.item] = it
			items = append(items, it)
		}

		same := false
		for k := range it.prints {
			same = same || u.icons.distance(p.fp, it.prints[k]) <= starTableRowTol/2
		}

		if same {
			continue
		}

		it.prints = append(it.prints, p.fp)
		it.Seen = append(it.Seen, rounded(p.fp))
	}

	var b strings.Builder

	b.WriteString("{\"items\": [\n")

	for i := range items {
		data, err := json.Marshal(items[i])
		require.NoError(t, err)
		b.Write(data)

		if i < len(items)-1 {
			b.WriteString(",")
		}

		b.WriteString("\n")
	}

	b.WriteString("]}\n")

	require.NoError(t, os.WriteFile(starTablePath, []byte(b.String()), 0o644))
}
