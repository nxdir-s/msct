package domain

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The star table's reference prints are made from the throwing stars' item
// icons, which the owner saved in assets/throwingstars/<item ID>.png. Those
// pictures are game art: they are measurement input only, git-ignored and
// never shipped, so the tests that need them skip when the folder is not
// there.
//
// Each icon is drawn the way the inventory shows it, measured on the
// fixtures (usetab_gh1: the four known kinds' icons drawn this way match
// their slots to 1.4 to 1.8 grey levels, root mean square, above the
// count): on the game's 1024 x 768 design area, alpha-blended onto a 32 x 32
// plate of StarRules.Plate in the gutters' GutterWhite, its bottom edge on
// the plate's bottom edge and centred across (a half pixel to the right),
// with a typical count, "700", in the potion_count font's outline drawn over
// the bottom left, the cell's top left 20 design pixels below the plate's;
// then the whole design area is enlarged bilinearly to the fixtures' UI
// scale, as the game does. A slot's phase on the screen's pixel grid moves
// its print: from one print, some placements were 0.38 away (past
// StarMax), so each icon is printed at four sub-pixel placements
// (refPhases), which keep every placement tried within 0.24.
const (
	starIconDir   string  = "../../../assets/throwingstars/"
	refPlateSize  int     = 32
	refPad        int     = 8
	refCount      string  = "700"
	refCountX     int     = 0
	refCountY     int     = 20
	refRound      float64 = 1e4
	refShippedTol float64 = 1.5 / refRound
	refSeenMax    float64 = 0.20
	refCanvas     int     = 70
)

// starIcon is one throwing star of the game: its item ID, which names its
// icon, and its name, as the icons' public archive gives them.
type starIcon struct {
	id   int
	name string
}

// starIcons is every throwing star of MapleStory Classic, by item ID.
func starIcons() []starIcon {
	return []starIcon{
		{2070000, "Subi Throwing Stars"},
		{2070001, "Wolbi Throwing Stars"},
		{2070002, "Mokbi Throwing Stars"},
		{2070003, "Kumbi Throwing Stars"},
		{2070004, "Tobi Throwing Stars"},
		{2070005, "Steely Throwing Knives"},
		{2070006, "Ilbi Throwing Stars"},
		{2070007, "Hwabi Throwing Stars"},
		{2070008, "Snowball"},
		{2070009, "Wooden Top"},
		{2070010, "Icicle"},
	}
}

// refPhases is where, in frame pixels right of and below the slot's whole
// pixel rectangle, the plate's top left corner is put for each reference
// print.
func refPhases() [][2]float64 {
	return [][2]float64{{0, 0}, {0.5, 0}, {0, 0.5}, {0.5, 0.5}}
}

// haveStarIcons is true when the icons are there to measure.
func haveStarIcons() bool {
	_, err := os.Stat(starIconDir + strconv.Itoa(starIcons()[0].id) + ".png")

	return err == nil
}

// loadStarIcon reads an icon with its alpha kept.
func loadStarIcon(t testing.TB, id int) *image.NRGBA {
	t.Helper()

	file, err := os.Open(starIconDir + strconv.Itoa(id) + ".png")
	require.NoError(t, err)

	defer func() {
		assert.NoError(t, file.Close())
	}()

	img, err := png.Decode(file)
	require.NoError(t, err)

	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))

	for y := range b.Dy() {
		for x := range b.Dx() {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}

	return out
}

// refSlot is a slot in design pixels: blue, green, red per pixel, the plate
// refPad pixels in from the top left.
type refSlot struct {
	n   int
	pix [][3]float64
}

// designSlot is the icon drawn on a bare plate with the count text over it.
func designSlot(r StarRules, icon *image.NRGBA, font *entity.GlyphFont, text string) refSlot {
	n := refPlateSize + 2*refPad
	s := refSlot{n: n, pix: make([][3]float64, n*n)}

	for y := range n {
		for x := range n {
			v := [3]float64{r.GutterWhite, r.GutterWhite, r.GutterWhite}
			if x >= refPad && x < refPad+refPlateSize && y >= refPad && y < refPad+refPlateSize {
				v = [3]float64{float64(r.Plate[0]), float64(r.Plate[1]), float64(r.Plate[2])}
			}

			s.pix[y*n+x] = v
		}
	}

	b := icon.Bounds()
	left, top := refPad+(refPlateSize+1-b.Dx())/2, refPad+refPlateSize-b.Dy()

	for y := range b.Dy() {
		for x := range b.Dx() {
			s.blend(left+x, top+y, icon.NRGBAAt(x, y))
		}
	}

	s.count(font, text, refPad+refCountX, refPad+refCountY)

	return s
}

// blend puts c over the slot's pixel (x, y) by its alpha.
func (s *refSlot) blend(x, y int, c color.NRGBA) {
	if x < 0 || y < 0 || x >= s.n || y >= s.n {
		return
	}

	a := float64(c.A) / 255
	v := &s.pix[y*s.n+x]
	v[0] = float64(c.B)*a + v[0]*(1-a)
	v[1] = float64(c.G)*a + v[1]*(1-a)
	v[2] = float64(c.R)*a + v[2]*(1-a)
}

// count draws text in the font with its outline, the first cell's top left
// at (x, y): a cell starts one pixel left of and above its fill.
func (s *refSlot) count(font *entity.GlyphFont, text string, x, y int) {
	for _, ch := range text {
		g := font.Glyphs[ch]
		h := len(g.Rows)

		fill := func(gx, gy int) bool {
			return gx >= 0 && gy >= 0 && gx < g.Width && gy < h && g.Rows[gy][gx] == 1
		}

		for gy := -1; gy <= h; gy++ {
			for gx := -1; gx <= g.Width; gx++ {
				px, py := x+1+gx, y+1+gy
				if px < 0 || py < 0 || px >= s.n || py >= s.n {
					continue
				}

				switch {
				case fill(gx, gy):
					c := font.Fill[gy]
					s.pix[py*s.n+px] = [3]float64{float64(c[0]), float64(c[1]), float64(c[2])}
				case fill(gx-1, gy) || fill(gx+1, gy) || fill(gx, gy-1) || fill(gx, gy+1):
					c := font.Outline
					s.pix[py*s.n+px] = [3]float64{float64(c[0]), float64(c[1]), float64(c[2])}
				}
			}
		}

		x += g.Advance
	}
}

// at is the slot's pixel (x, y), the nearest edge pixel outside it.
func (s *refSlot) at(x, y int) [3]float64 {
	return s.pix[max(0, min(s.n-1, y))*s.n+max(0, min(s.n-1, x))]
}

// render is the slot enlarged bilinearly by scale (pixel centres aligned)
// into a w x h frame, the plate's top left at (fx, fy) frame pixels.
func (s *refSlot) render(scale, fx, fy float64, w, h int) *valobj.Frame {
	f := &valobj.Frame{Width: w, Height: h, Stride: w * 4, Pix: make([]uint8, w*h*4)}

	for y := range h {
		v := (float64(y)+0.5-fy)/scale + float64(refPad) - 0.5
		y0 := int(math.Floor(v))
		ay := v - float64(y0)

		for x := range w {
			u := (float64(x)+0.5-fx)/scale + float64(refPad) - 0.5
			x0 := int(math.Floor(u))
			ax := u - float64(x0)
			p00, p10, p01, p11 := s.at(x0, y0), s.at(x0+1, y0), s.at(x0, y0+1), s.at(x0+1, y0+1)
			px := f.Pix[y*f.Stride+x*4:]

			for k := range 3 {
				px[k] = uint8(math.Round((p00[k]*(1-ax)+p10[k]*ax)*(1-ay) + (p01[k]*(1-ax)+p11[k]*ax)*ay))
			}

			px[3] = 0xff
		}
	}

	return f
}

// referencePrints is the icon's reference prints at the UI scale, one per
// phase, rounded as the table writes them.
func referencePrints(t testing.TB, u *UseTab, icon *image.NRGBA, scale float64, font *entity.GlyphFont) [][]float32 {
	t.Helper()

	slot := designSlot(u.rules, icon, font, refCount)
	rect := valobj.Rect{X: refPad, Y: refPad, W: roundHalfEven(u.rules.SlotW * scale), H: roundHalfEven(u.rules.SlotH * scale)}
	phases := refPhases()
	out := make([][]float32, 0, len(phases))

	for i := range phases {
		f := slot.render(scale, float64(rect.X)+phases[i][0], float64(rect.Y)+phases[i][1], refCanvas, refCanvas)
		fp, ok := u.Print(f, rect, scale, 1)
		require.True(t, ok, "phase %v", phases[i])

		row := make([]float32, len(fp))
		for k := range fp {
			row[k] = float32(math.Round(float64(fp[k])*refRound) / refRound)
		}

		out = append(out, row)
	}

	return out
}

// allReferencePrints is every star icon's reference prints by item ID, made
// at the fixtures' UI scale.
func allReferencePrints(t testing.TB) map[int][][]float32 {
	t.Helper()

	file := loadUseTabFile(t)
	font := testCountFont(t)
	u := testUseTab(t)
	icons := starIcons()
	out := map[int][][]float32{}

	for i := range icons {
		out[icons[i].id] = referencePrints(t, u, loadStarIcon(t, icons[i].id), file.box().Scale, font)
	}

	return out
}

// TestStarReferencesMatchTheIcons checks that the shipped table's reference
// prints are what the icons give today. It needs assets/throwingstars/,
// which is not committed; MSCT_WRITE_STARS=1 (TestStarTableMatchesTheFixtures)
// writes them.
func TestStarReferencesMatchTheIcons(t *testing.T) {
	if !haveStarIcons() {
		t.Skip("assets/throwingstars/ is not here: the reference prints are checked against the shipped table only")
	}

	refs := allReferencePrints(t)
	table := testStarTable(t)
	icons := starIcons()

	for i := range icons {
		var item *entity.StarItem

		for k := range table.Items {
			if table.Items[k].ItemID == icons[i].id {
				item = &table.Items[k]
			}
		}

		require.NotNil(t, item, icons[i].name)
		assert.Equal(t, icons[i].name, item.Name)

		want := refs[icons[i].id]
		require.Len(t, item.Reference, len(want), icons[i].name)

		for r := range want {
			for k := range want[r] {
				assert.InDelta(t, want[r][k], item.Reference[r][k], refShippedTol, "%s print %d number %d", icons[i].name, r, k)
			}
		}
	}
}

// TestStarReferencesStandApart holds the shipped reference prints to what
// was checked when they were made: a kind's reference prints are close to
// the prints seen on its real slots, and every reference print is clearly
// far (StarFar) from every slot of the fixtures that holds no star.
func TestStarReferencesStandApart(t *testing.T) {
	file := loadUseTabFile(t)
	table := testStarTable(t)
	u := testUseTab(t)
	box := file.box()
	r := u.rules

	for i := range table.Items {
		it := &table.Items[i]
		if it.Kind != entity.StarThrowing {
			continue
		}

		require.NotEmpty(t, it.Reference, it.Name)

		for k := range it.Seen {
			best := math.Inf(1)
			for j := range it.Reference {
				best = min(best, float64(u.icons.distance(it.Reference[j], it.Seen[k])))
			}

			assert.LessOrEqual(t, best, refSeenMax, "%s seen print %d", it.Name, k)
		}
	}

	names := []string{"usetab_gh1.png", "usetab_gh2.png"}

	for n := range names {
		frame := loadUseTabFrame(t, file, names[n])
		grid, ok := u.Grid(frame, box)
		require.True(t, ok)

		for s := range file.Slots {
			slot := &file.Slots[s]
			if slot.Star {
				continue
			}

			fp, ok := u.Print(frame, u.SlotRect(grid.Origin, box.Scale, slot.Index), box.Scale, grid.Gain)
			require.True(t, ok)

			for i := range table.Items {
				for j := range table.Items[i].Reference {
					d := float64(u.icons.distance(table.Items[i].Reference[j], fp))
					assert.Greater(t, d, r.StarFar, "%s slot %d (%s) near %s", names[n], slot.Index, slot.Item, table.Items[i].Name)
				}
			}
		}
	}
}

// TestUseTabTellsEveryStarIcon draws every throwing star's icon on a slot
// as the reference prints are made, at placements and with counts they were
// not made at, and checks that the reader takes each for its own kind.
func TestUseTabTellsEveryStarIcon(t *testing.T) {
	if !haveStarIcons() {
		t.Skip("assets/throwingstars/ is not here")
	}

	file := loadUseTabFile(t)
	font := testCountFont(t)
	u := testUseTab(t)
	scale := file.box().Scale
	icons := starIcons()
	rect := valobj.Rect{X: refPad, Y: refPad, W: roundHalfEven(u.rules.SlotW * scale), H: roundHalfEven(u.rules.SlotH * scale)}
	phases := [][2]float64{{0.25, 0.25}, {0.15, 0.45}, {-0.25, 0.3}, {0.4, -0.2}}
	counts := []string{"0", "1", "70", "500", "800"}

	for i := range icons {
		icon := loadStarIcon(t, icons[i].id)

		for c := range counts {
			slot := designSlot(u.rules, icon, font, counts[c])

			for p := range phases {
				f := slot.render(scale, float64(rect.X)+phases[p][0], float64(rect.Y)+phases[p][1], refCanvas, refCanvas)
				m, sure := u.Match(f, rect, scale, 1, false)
				require.True(t, sure, "%s count %s phase %v: star %.3f decoy %.3f", icons[i].name, counts[c], phases[p], m.Star, m.Decoy)
				require.GreaterOrEqual(t, m.Index, 0, "%s count %s phase %v", icons[i].name, counts[c], phases[p])
				assert.Equal(t, icons[i].name, u.table.Items[m.Index].Name, "count %s phase %v", counts[c], phases[p])
			}
		}
	}
}
