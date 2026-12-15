package overlay

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/assets"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// someItems is a potion table's worth of made-up items to price: n of
// them, the fourth one no NPC sells.
func someItems(n int) []entity.PotionItem {
	names := [3]string{"Red Potion", "Blue Potion", "White Potion"}
	items := make([]entity.PotionItem, n)

	for i := range items {
		items[i] = entity.PotionItem{Name: names[i%len(names)], Kind: entity.PotionConsumable, Unpriced: i == 3}

		if i >= len(names) {
			items[i].Name += " " + strconv.Itoa(i)
		}
	}

	return items
}

// prices opens the price editor over items, with stored as the prices the
// player set before.
func prices(t *testing.T, items []entity.PotionItem, stored map[string]int64) *uiUnderTest {
	t.Helper()

	x := newUIUnderTest(t, func(api *fakeAPI) {
		api.items = items
		api.settings.PotionPrices = stored
	})

	x.click(idSettings)
	x.click(idPrices)
	require.Equal(t, ViewPrices, x.u.st.view)

	return x
}

// fieldText is what the field called id shows on screen.
func (x *uiUnderTest) fieldText(id string) string {
	x.t.Helper()

	for i := range x.u.scene.Fields {
		if x.u.scene.Fields[i].ID == id {
			return x.u.scene.Fields[i].Text()
		}
	}

	require.Fail(x.t, "no field "+id, "there is %v", x.d.IDs())

	return ""
}

// typePrice clicks the price field called id, empties it and types text,
// without Enter.
func (x *uiUnderTest) typePrice(id, text string) {
	x.t.Helper()

	x.click(id)
	x.d.Key(kit.KeyEnd)

	for range priceMax {
		x.d.Key(kit.KeyBackspace)
	}

	x.d.Type(text)
}

// The potions switch in the settings stores the setting, read-modify-write.
func TestUIPotionsSwitch(t *testing.T) {
	x := newUIUnderTest(t, nil)
	x.click(idSettings)

	// Something the API stored by itself in the meantime is kept.
	x.api.settings.GameOwner = "Some Game"

	x.click(idPotions)
	assert.False(t, x.lastSaved().PotionsOn)
	assert.Equal(t, "Some Game", x.lastSaved().GameOwner)
	assert.False(t, x.u.st.settings.PotionsOn)
	assert.False(t, toggleByID(t, x.u.scene, idPotions).On)

	x.click(idPotions)
	assert.True(t, x.lastSaved().PotionsOn)
	assert.True(t, toggleByID(t, x.u.scene, idPotions).On)
	assert.Len(t, x.api.saved, 2)
}

// The throwing stars switch in the settings stores the setting the same
// way.
func TestUIStarsSwitch(t *testing.T) {
	x := newUIUnderTest(t, nil)
	x.click(idSettings)

	x.api.settings.GameOwner = "Some Game"

	x.click(idStars)
	assert.False(t, x.lastSaved().StarsOn)
	assert.Equal(t, "Some Game", x.lastSaved().GameOwner)
	assert.False(t, toggleByID(t, x.u.scene, idStars).On)

	x.click(idStars)
	assert.True(t, x.lastSaved().StarsOn)
	assert.True(t, toggleByID(t, x.u.scene, idStars).On)
	assert.Len(t, x.api.saved, 2)
}

// The price editor lists the items with the prices the player set, takes a
// typed price at Enter, an empty field for the default, and leaves what is
// stored when the text is no price.
func TestUIPriceEditor(t *testing.T) {
	x := prices(t, someItems(3), map[string]int64{"Blue Potion": 160})

	assert.Contains(t, x.api.calls, "potion-items")
	assert.Equal(t, "", x.fieldText("price:0"))
	assert.Equal(t, "160", x.fieldText("price:1"))
	assert.Empty(t, x.api.saved, "opening the editor stores nothing")

	// A price, typed with its commas.
	x.typePrice("price:0", "1,200")
	assert.Equal(t, "1,200", x.fieldText("price:0"))
	assert.Empty(t, x.api.saved, "nothing is stored while it is typed")

	x.d.Key(kit.KeyEnter)
	assert.Equal(t, map[string]int64{"Red Potion": 1200, "Blue Potion": 160}, x.lastSaved().PotionPrices)
	assert.Equal(t, "1,200", x.fieldText("price:0"))

	// Typed without commas, it is shown with them.
	x.typePrice("price:2", "12500")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, int64(12500), x.lastSaved().PotionPrices["White Potion"])
	assert.Equal(t, "12,500", x.fieldText("price:2"))

	// The same price again stores nothing.
	saves := len(x.api.saved)
	x.typePrice("price:2", "12,500")
	x.d.Key(kit.KeyEnter)
	assert.Len(t, x.api.saved, saves)

	// An empty field is the default: the price of the player's own goes.
	x.typePrice("price:1", "")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, map[string]int64{"Red Potion": 1200, "White Potion": 12500}, x.lastSaved().PotionPrices)
	assert.Equal(t, "", x.fieldText("price:1"))

	// An empty field that had no price stores nothing.
	saves = len(x.api.saved)
	x.click("price:1")
	x.d.Key(kit.KeyEnter)
	assert.Len(t, x.api.saved, saves)

	// 0 is a price: free.
	x.typePrice("price:1", "0")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, int64(0), x.lastSaved().PotionPrices["Blue Potion"])
	assert.Equal(t, "0", x.fieldText("price:1"))
	assert.Empty(t, x.u.st.notice)

	// Text that is no price is not stored: the stored price stays, and the
	// field shows it again.
	bad := []string{"a lot", "12k", "-50", "1.5", ",", "12345678901", "1,234,567,8901", "123456789012345678901234"}

	for i := range bad {
		saves = len(x.api.saved)
		x.typePrice("price:0", bad[i])
		x.d.Key(kit.KeyEnter)

		assert.Len(t, x.api.saved, saves, "%q is no price", bad[i])
		assert.Equal(t, "1,200", x.fieldText("price:0"), "%q", bad[i])
		assert.Equal(t, int64(1200), x.api.settings.PotionPrices["Red Potion"], "%q", bad[i])
		assert.Equal(t, textBadPrice, x.u.st.notice, "%q", bad[i])
	}

	assert.Contains(t, strings.Join(labelTexts(x.u.scene), " "), "A price is a whole number of mesos of up to 10 digits")

	// Ten digits is the most, with or without commas; a good price clears
	// the notice.
	x.typePrice("price:0", "9,999,999,999")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, int64(9_999_999_999), x.lastSaved().PotionPrices["Red Potion"])
	assert.Empty(t, x.u.st.notice)

	// What was stored before a save keeps its own map.
	first := x.api.saved[0].PotionPrices
	assert.Equal(t, map[string]int64{"Red Potion": 1200, "Blue Potion": 160}, first)
}

// A price being typed is taken when the field is left: by a click on
// another field, by Back, and when the window closes. Escape in the field
// takes the typing back.
func TestUIPriceEditorLeaving(t *testing.T) {
	x := prices(t, someItems(3), nil)

	x.typePrice("price:0", "50")
	x.click("price:1")
	assert.Equal(t, map[string]int64{"Red Potion": 50}, x.lastSaved().PotionPrices, "another field was clicked")
	assert.True(t, x.u.st.prices[1].field.Focused())

	x.d.Type("160")
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, "", x.fieldText("price:1"), "Escape takes the typing back")
	assert.Equal(t, map[string]int64{"Red Potion": 50}, x.lastSaved().PotionPrices)
	assert.Equal(t, ViewPrices, x.u.st.view, "Escape in a field stays in the editor")

	x.typePrice("price:2", "320")
	x.click(idDone)
	assert.Equal(t, map[string]int64{"Red Potion": 50, "White Potion": 320}, x.lastSaved().PotionPrices, "Back takes it")
	assert.Equal(t, ViewSettings, x.u.st.view, "Back goes to the settings")

	// Escape outside a field goes back to the settings too.
	x.click(idPrices)
	assert.Equal(t, "320", x.fieldText("price:2"), "the editor shows what is stored")

	x.d.Key(kit.KeyEscape)
	assert.Equal(t, ViewSettings, x.u.st.view)

	// Text that is no price as the editor is left: said in the settings,
	// and no more once they are left too.
	x.click(idPrices)
	x.typePrice("price:0", "lots")
	x.click(idDone)
	assert.Equal(t, ViewSettings, x.u.st.view)
	assert.Equal(t, textBadPrice, x.u.st.notice)
	assert.Equal(t, int64(50), x.api.settings.PotionPrices["Red Potion"])

	x.click(idDone)
	assert.Empty(t, x.u.st.notice)

	// Closing the window takes the price being typed.
	x.click(idSettings)
	x.click(idPrices)
	x.typePrice("price:1", "175")
	x.u.closing(context.Background(), 0, 0, false)
	assert.Equal(t, int64(175), x.lastSaved().PotionPrices["Blue Potion"])
}

// Fifty-one items scroll a row a notch, never past either end; the price
// being typed is taken before its row may leave the view.
func TestUIPriceEditorScrolls(t *testing.T) {
	x := prices(t, someItems(51), nil)

	require.Len(t, x.u.scene.Fields, priceRows)
	assert.Equal(t, "price:0", x.u.scene.Fields[0].ID)

	x.d.Scroll(1)
	assert.Equal(t, "price:0", x.u.scene.Fields[0].ID, "not past the top")

	x.typePrice("price:3", "42")
	x.d.Scroll(-2)
	assert.Equal(t, "price:2", x.u.scene.Fields[0].ID)
	assert.Equal(t, int64(42), x.lastSaved().PotionPrices["Red Potion 3"])
	assert.Equal(t, -1, x.u.focusedPrice())

	x.d.Scroll(-100)
	assert.Equal(t, "price:41", x.u.scene.Fields[0].ID, "not past the end")
	assert.Equal(t, "price:50", x.u.scene.Fields[priceRows-1].ID)

	x.typePrice("price:50", "7")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, int64(7), x.lastSaved().PotionPrices["White Potion 50"])

	// Opened again, the editor starts at the top.
	x.click(idDone)
	x.click(idPrices)
	assert.Equal(t, "price:0", x.u.scene.Fields[0].ID)
}

// The editor says when the list cannot be read or a price cannot be
// stored.
func TestUIPriceEditorFailures(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) { api.itemsErr = &valobj.ErrPlatform{Op: "reading the potion table"} })
	x.click(idSettings)
	x.click(idPrices)

	assert.Equal(t, "Could not read the list of items.", x.u.st.notice)
	assert.Empty(t, x.u.scene.Fields)
	assert.Contains(t, labelTexts(x.u.scene), "Could not read the list of items.")

	x = prices(t, someItems(3), nil)
	x.api.err = &valobj.ErrPlatform{Op: "saving"}

	x.typePrice("price:0", "50")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, "Could not save your settings.", x.u.st.notice)
	assert.Empty(t, x.api.settings.PotionPrices)
}

func TestParsePrice(t *testing.T) {
	good := map[string]int64{"0": 0, "50": 50, "1,200": 1200, " 1200 ": 1200, "1,2,0,0": 1200, "9999999999": 9_999_999_999, "007": 7}

	for text, want := range good {
		got, ok := parsePrice(text)
		assert.True(t, ok, text)
		assert.Equal(t, want, got, text)
	}

	bad := []string{"", ",", " ", "-1", "+1", "1.0", "1e3", "12345678901", "１２", "1 200"}

	for i := range bad {
		_, ok := parsePrice(bad[i])
		assert.False(t, ok, bad[i])
	}
}

// rowLabel is the label on the same line as label whose text is text, or
// an empty label.
func rowLabel(scene *Scene, of kit.Label, text string) kit.Label {
	for i := range scene.Labels {
		l := &scene.Labels[i]
		if l.Text == text && l.Rect.Y < of.Rect.Bottom() && l.Rect.Bottom() > of.Rect.Y {
			return *l
		}
	}

	return kit.Label{}
}

// Phase 16: the price editor over the shipped table lists every item whose
// uses are counted: Pet Food (which no NPC sells) and the Return Scroll,
// and not the throwing stars, which the Use tab counts.
func TestPricesPanelListsEveryCountedItem(t *testing.T) {
	data, err := assets.FS.ReadFile("potion_table.json")
	require.NoError(t, err)

	table, err := entity.ParsePotionTable(data)
	require.NoError(t, err)

	items := table.Counted()
	rows := make([]priceRow, len(items))
	at := map[string]int{}

	for i := range items {
		rows[i].item = items[i]
		rows[i].field = kit.TextField{Max: priceMax}
		at[items[i].Name] = i
	}

	require.Contains(t, at, "Pet Food")
	require.Contains(t, at, "Return Scroll - Nearest Town")
	assert.NotContains(t, at, "Subi Throwing Stars")

	fonts := testFonts(t)
	st := state{view: ViewPrices, card: NewCard(tracking()), settings: entity.DefaultSettings(), prices: rows}

	// Pet Food's row: its name, and no NPC sells it.
	st.offset = float64(at["Pet Food"]) * priceRowH
	scene := Layout(fonts, kit.DefaultTheme(), &st)
	pet := labelWith(t, scene, "Pet Food")
	assert.Equal(t, textNoNPC, rowLabel(scene, pet, textNoNPC).Text, "Pet Food is shown as no NPC")

	// The Return Scroll's row.
	st.offset = float64(at["Return Scroll - Nearest Town"]) * priceRowH
	labelWith(t, Layout(fonts, kit.DefaultTheme(), &st), "Return Scroll")

	// No row anywhere in the list is a throwing star.
	for i := range rows {
		st.offset = float64(i) * priceRowH
		assert.NotContains(t, strings.Join(labelTexts(Layout(fonts, kit.DefaultTheme(), &st)), " "), "Throwing Stars")
	}
}
