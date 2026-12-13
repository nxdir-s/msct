package overlay

import (
	"context"
	"strconv"
	"strings"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

const (
	// pricePrefix starts the ID of a price field: "price:3" is the field of
	// the fourth item.
	pricePrefix string = "price:"

	// priceDigits is the most digits a price has, and priceMax the most
	// characters its field takes: more than the digits with their commas,
	// so that too long a number is turned down rather than cut to ten
	// digits.
	priceDigits int = 10
	priceMax    int = 20

	// priceRowH is the height of one row of the price editor and
	// priceRows how many rows it shows before it scrolls; priceFieldW is
	// the width of a price field, and priceShopW and priceShopMax the
	// least and the most room of the default price beside it.
	priceRowH    float64 = 34
	priceRows    int     = 10
	priceFieldW  float64 = 84
	priceShopW   float64 = 46
	priceShopMax float64 = 90

	// textNoNPC is the default price of an item no NPC sells.
	textNoNPC string = "no NPC"

	textPricesHint string = "Mesos each, as you pay for them. Leave a box empty for the default; a dash means msct has none."
	textNoPotions  string = "The list of potions could not be read, so there is nothing to price."
	textBadPrice   string = "A price is a whole number of mesos of up to 10 digits, such as 1,200. The last price was kept."
)

// priceRow is one row of the price editor: an item that can be drunk, and
// the field that holds the player's own price for it, empty for none.
type priceRow struct {
	item  entity.PotionItem
	field kit.TextField
}

// shopText is what the price editor says an item costs when the player has
// set no price: "no NPC" for an item no shop sells, the shipped price, or a
// dash where there is none (the table's prices are not shipped).
func shopText(item *entity.PotionItem) string {
	switch {
	case item.Unpriced:
		return textNoNPC
	case item.Price > 0:
		return groupDigits(item.Price)
	default:
		return dash
	}
}

// ownText is the player's price for name as its field shows it, empty when
// there is none.
func ownText(prices map[string]int64, name string) string {
	price, ok := prices[name]
	if !ok {
		return ""
	}

	return groupDigits(price)
}

// parsePrice reads a price typed into the editor: digits, with commas
// anywhere among them, at most priceDigits of them. It is false for
// anything else, which is not a price (yet).
func parsePrice(text string) (int64, bool) {
	digits := strings.ReplaceAll(strings.TrimSpace(text), ",", "")
	if len(digits) == 0 || len(digits) > priceDigits {
		return 0, false
	}

	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, false
		}
	}

	price, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, false
	}

	return price, true
}

// withPrice is prices with name at price, as a new map: the settings of now
// and those just read may share theirs.
func withPrice(prices map[string]int64, name string, price int64) map[string]int64 {
	out := make(map[string]int64, len(prices)+1)

	for k, v := range prices {
		out[k] = v
	}

	out[name] = price

	return out
}

// withoutPrice is prices without name, as a new map.
func withoutPrice(prices map[string]int64, name string) map[string]int64 {
	out := make(map[string]int64, len(prices))

	for k, v := range prices {
		if k != name {
			out[k] = v
		}
	}

	return out
}

// firstPrice is the first row of the price editor in view for a list of n
// rows scrolled by offset points at Size 100%: always a whole row, so a
// field is never cut.
func firstPrice(offset float64, n int) int {
	most := max(0, n-priceRows)

	return min(most, max(0, int(offset/priceRowH+0.5)))
}

// loadPrices reads the items the player may price, each with its field
// holding the price stored for it.
func (u *ui) loadPrices(ctx context.Context) {
	u.st.prices = nil
	u.stale = true

	if u.st.notice == textBadPrice {
		// Said about the last visit.
		u.st.notice = ""
	}

	items, err := u.api.PotionItems(ctx)
	if err != nil {
		u.complain(ctx, "Could not read the list of potions.", err)

		return
	}

	rows := make([]priceRow, len(items))

	for i := range items {
		rows[i].item = items[i]
		rows[i].field = kit.TextField{Max: priceMax}
		rows[i].field.SetText(ownText(u.st.settings.PotionPrices, items[i].Name))
	}

	u.st.prices = rows
}

// priceIndex is the row whose field is called id, or -1.
func (u *ui) priceIndex(id string) int {
	rest, ok := strings.CutPrefix(id, pricePrefix)
	if !ok {
		return -1
	}

	i, err := strconv.Atoi(rest)
	if err != nil || i < 0 || i >= len(u.st.prices) {
		return -1
	}

	return i
}

// focusedPrice is the row whose field has the keyboard, or -1.
func (u *ui) focusedPrice() int {
	for i := range u.st.prices {
		if u.st.prices[i].field.Focused() {
			return i
		}
	}

	return -1
}

// priceOf is the row whose field is field, or -1.
func (u *ui) priceOf(field *kit.TextField) int {
	for i := range u.st.prices {
		if &u.st.prices[i].field == field {
			return i
		}
	}

	return -1
}

// commitPrice takes what is in row i's field for the item's price: empty
// is the default (no price of the player's own), a whole number of up to
// ten digits, commas allowed, is the player's price, and anything else is
// not saved: the stored price stays, and the field shows it again.
func (u *ui) commitPrice(ctx context.Context, i int) {
	if i < 0 || i >= len(u.st.prices) {
		return
	}

	row := &u.st.prices[i]
	row.field.Blur()
	u.stale = true

	name := row.item.Name
	stored, has := u.st.settings.PotionPrices[name]
	text := strings.TrimSpace(row.field.Text())

	if len(text) == 0 {
		row.field.SetText("")

		if has {
			u.st.notice = ""
			u.save(ctx, func(s *entity.Settings) { s.PotionPrices = withoutPrice(s.PotionPrices, name) })
		}

		return
	}

	price, ok := parsePrice(text)
	if !ok {
		row.field.SetText(ownText(u.st.settings.PotionPrices, name))
		u.st.notice = textBadPrice

		return
	}

	row.field.SetText(groupDigits(price))

	if has && stored == price {
		return
	}

	u.st.notice = ""
	u.save(ctx, func(s *entity.Settings) { s.PotionPrices = withPrice(s.PotionPrices, name, price) })
}

// leavePrices takes the keyboard from the price field that has it, and its
// text for the price.
func (u *ui) leavePrices(ctx context.Context) {
	if i := u.focusedPrice(); i >= 0 {
		u.commitPrice(ctx, i)
	}
}

// scrollPrices moves the price editor's rows by turn notches of the wheel,
// a row a notch. The price being typed is taken first: its row may leave
// the view.
func (u *ui) scrollPrices(ctx context.Context, turn float64) {
	u.leavePrices(ctx)

	most := float64(max(0, len(u.st.prices)-priceRows)) * priceRowH
	u.st.offset = min(most, max(0, u.st.offset-turn*priceRowH))
	u.stale = true
}

// pricesPanel lays out the price editor: one row for each item that can be
// drunk, with what it costs by default and a field for the player's own
// price, ten rows at a time with a thumb that says where they are: the
// "Potion prices" window.
func (b *builder) pricesPanel() {
	b.scene.W = panelW
	b.heading(panelW, "Potion prices", "Back")

	y := b.paragraph(side+3, headH, inner-6, textPricesHint, b.theme.Faint) + 6
	rows := b.st.prices

	if len(rows) == 0 {
		b.panel(kit.Rect{X: side, Y: y, W: inner, H: 2 * listRowH}, 10)
		b.paragraph(side+16, y+20, inner-32, textNoPotions, b.theme.Dim)
		y += 2 * listRowH
	} else {
		nameFont := kit.Font{Weight: kit.SemiBold, Size: 12}
		shopFont := kit.Font{Weight: kit.Regular, Size: 11.5}

		// The default prices take the room the widest of them needs, up to
		// a limit; the names take the rest.
		shopW := priceShopW
		for i := range rows {
			shopW = max(shopW, b.width(shopText(&rows[i].item), shopFont))
		}

		shopW = min(shopW, priceShopMax)

		fieldX := side + inner - 14 - priceFieldW
		shopRight := fieldX - 10
		nameX := side + 14
		nameRoom := shopRight - shopW - 8 - nameX

		capFont := kit.Font{Weight: kit.SemiBold, Size: 9}
		heads := [3]kit.Label{
			b.label(nameX, y, b.elide("ITEM", capFont, nameRoom), capFont, b.theme.Dim),
			b.label(0, y, b.elide("DEFAULT", capFont, shopRight-nameX-b.width("ITEM", capFont)-8), capFont, b.theme.Dim).RightAligned(shopRight),
			b.label(fieldX+2, y, b.elide("YOUR PRICE", capFont, priceFieldW-2), capFont, b.theme.Dim),
		}

		bottom := y

		for i := range heads {
			b.put(heads[i])
			bottom = max(bottom, heads[i].Rect.Bottom())
		}

		y = max(y+15, bottom+4)

		shown := min(priceRows, len(rows))
		top := firstPrice(b.st.offset, len(rows))
		h := float64(shown) * priceRowH

		b.panel(kit.Rect{X: side, Y: y, W: inner, H: h}, 12)

		for k := range shown {
			i := top + k
			row := &rows[i]
			mid := y + float64(k)*priceRowH + priceRowH/2

			if k > 0 {
				b.hairline(side+12, mid-priceRowH/2, side+inner-12, mid-priceRowH/2)
			}

			b.put(b.label(nameX, 0, b.elide(row.item.Name, nameFont, nameRoom), nameFont, b.theme.Text).Centered(mid))
			b.put(b.label(0, 0, b.elide(shopText(&row.item), shopFont, shopW), shopFont, b.theme.Dim).RightAligned(shopRight).Centered(mid))

			field := row.field
			field.Rect = kit.Rect{X: fieldX, Y: mid - 13, W: priceFieldW, H: 26}
			field.ID = pricePrefix + strconv.Itoa(i)
			field.Font = kit.Font{Weight: kit.Bold, Size: 12}
			b.scene.Fields = append(b.scene.Fields, field)
		}

		// A thumb at the right edge says how much of the list is in view
		// and where.
		if len(rows) > shown {
			thumbH := max(16, h*float64(shown)/float64(len(rows)))
			thumbY := y + 4 + (h-8-thumbH)*float64(top)/float64(len(rows)-shown)
			b.scene.Panels = append(b.scene.Panels, kit.Panel{Rect: kit.Rect{X: side + inner - 7, Y: thumbY, W: 3, H: thumbH}, Radius: 1.5,
				Fill: b.theme.Faint, Border: b.theme.Faint})
		}

		y += h
	}

	if len(b.st.notice) != 0 {
		y = b.paragraph(side+3, y+8, inner-6, b.st.notice, b.theme.Warn) - 4
	}

	b.scene.H = y + side
}
