package entity

import "encoding/json"

// potionTableAsset names the file ParsePotionTable reads.
const potionTableAsset string = "potion_table.json"

// PotionCategoryStar is the category of a throwing star in the potion
// table.
const PotionCategoryStar string = "Throwing Star"

// potionStarIDBlock is a throwing star's item ID divided by 10000: every
// star is 2070000-2070010.
const potionStarIDBlock int = 207

// PotionFingerprintLen is how many numbers an icon fingerprint has: two per
// hue bin (12), three about the dark, grey and ink share, and one per shape
// cell (18).
const PotionFingerprintLen int = 45

// PotionKind is what an item of the potion table is.
type PotionKind uint8

const (
	// PotionConsumable is a potion or a food: its uses are counted.
	PotionConsumable PotionKind = iota
	// PotionSkill is a skill icon seen on the bar, kept so that a skill
	// is never taken for a potion.
	PotionSkill
	// PotionOther is an item that sits on the bar and is not drunk (a
	// return scroll, throwing stars, pet food): told apart, and counted,
	// except throwing stars (see Counted).
	PotionOther
)

// PotionItem is one thing that can sit on the potion bar: its name, what it
// is, its price and the fingerprints of its icon (a few numbers about its
// colours and shape: no game art is kept).
//
// The table's prices are zero, and stay zero: real prices would come from
// a catalogue that is not shipped (assets/NOTICE.md). The player types
// their own in Settings.
type PotionItem struct {
	Name     string
	ItemID   int
	Kind     PotionKind
	Category string
	// Price is the item's price in mesos as shipped (zero), and Unpriced
	// true for an item no NPC sells.
	Price    int64
	Unpriced bool
	// Fingerprint is the icon drawn on a keyboard slot and Controller the
	// same on a controller slot (Fingerprint where the table has none);
	// either is nil for an item without them.
	Fingerprint []float32
	Controller  []float32
	// Seen, SeenController, SeenFiltered and SeenControllerFiltered are
	// fingerprints measured on real slots of each style, plain and under
	// the game's "Default Ratio (Filter Applied)".
	Seen                   [][]float32
	SeenController         [][]float32
	SeenFiltered           [][]float32
	SeenControllerFiltered [][]float32
}

// PotionTable is the items of assets/potion_table.json, in its order, and
// the names one item is also shown under.
type PotionTable struct {
	Items []PotionItem
	// Aliases maps a name to the name to use instead ("Roger's Apple" is
	// an Apple).
	Aliases map[string]string
}

// potionItemFile mirrors one item of assets/potion_table.json.
type potionItemFile struct {
	Name                   string      `json:"name"`
	ItemID                 int         `json:"item_id"`
	Kind                   string      `json:"kind"`
	Category               string      `json:"category"`
	Price                  int64       `json:"price"`
	Unpriced               bool        `json:"unpriced"`
	Fingerprint            []float32   `json:"fingerprint"`
	FingerprintController  []float32   `json:"fingerprint_controller"`
	Seen                   [][]float32 `json:"seen"`
	SeenController         [][]float32 `json:"seen_controller"`
	SeenFiltered           [][]float32 `json:"seen_filtered"`
	SeenControllerFiltered [][]float32 `json:"seen_controller_filtered"`
}

// potionTableFile mirrors assets/potion_table.json.
type potionTableFile struct {
	Items   []potionItemFile  `json:"items"`
	Aliases map[string]string `json:"aliases"`
}

// ParsePotionTable reads the bytes of assets/potion_table.json. It returns
// *ErrBadAsset when the file does not parse, holds no items, an item has no
// name or an unknown kind, or a fingerprint is not PotionFingerprintLen
// numbers long: the reader compares fingerprints number by number without
// checking again.
func ParsePotionTable(data []byte) (*PotionTable, error) {
	var file potionTableFile

	if err := json.Unmarshal(data, &file); err != nil {
		return nil, &ErrBadAsset{Asset: potionTableAsset, Reason: "not valid JSON", Err: err}
	}

	if len(file.Items) == 0 {
		return nil, &ErrBadAsset{Asset: potionTableAsset, Reason: "no items"}
	}

	table := &PotionTable{Items: make([]PotionItem, 0, len(file.Items)), Aliases: map[string]string{}}

	for name, to := range file.Aliases {
		table.Aliases[name] = to
	}

	for i := range file.Items {
		f := &file.Items[i]

		if len(f.Name) == 0 {
			return nil, &ErrBadAsset{Asset: potionTableAsset, Reason: "an item has no name"}
		}

		item := PotionItem{
			Name:                   f.Name,
			ItemID:                 f.ItemID,
			Category:               f.Category,
			Price:                  f.Price,
			Unpriced:               f.Unpriced,
			Fingerprint:            f.Fingerprint,
			Controller:             f.FingerprintController,
			Seen:                   f.Seen,
			SeenController:         f.SeenController,
			SeenFiltered:           f.SeenFiltered,
			SeenControllerFiltered: f.SeenControllerFiltered,
		}

		switch f.Kind {
		case "consumable", "":
			item.Kind = PotionConsumable
		case "skill":
			item.Kind = PotionSkill
		case "other", "other_ignore":
			item.Kind = PotionOther
		default:
			return nil, &ErrBadAsset{Asset: potionTableAsset, Reason: "item '" + f.Name + "' has an unknown kind '" + f.Kind + "'"}
		}

		if !fingerprintSized(item.Fingerprint) || !fingerprintSized(item.Controller) {
			return nil, &ErrBadAsset{Asset: potionTableAsset, Reason: "item '" + f.Name + "' has a fingerprint of the wrong length"}
		}

		sets := [][][]float32{item.Seen, item.SeenController, item.SeenFiltered, item.SeenControllerFiltered}

		for k := range sets {
			for j := range sets[k] {
				if len(sets[k][j]) != PotionFingerprintLen {
					return nil, &ErrBadAsset{Asset: potionTableAsset, Reason: "item '" + f.Name + "' has a fingerprint of the wrong length"}
				}
			}
		}

		table.Items = append(table.Items, item)
	}

	return table, nil
}

// fingerprintSized is true for no fingerprint, or one of the right length.
func fingerprintSized(fp []float32) bool {
	return len(fp) == 0 || len(fp) == PotionFingerprintLen
}

// Counted is true for an item whose uses the quick-slot tracker counts:
// every potion and food, and every other item except a throwing star. A
// throwing star (category PotionCategoryStar, or an item ID 207xxxx) is
// counted by the inventory's Use tab (Phase 14), so counting it on the bar
// too would count it twice. A skill is never counted.
func (it *PotionItem) Counted() bool {
	switch it.Kind {
	case PotionConsumable:
		return true
	case PotionOther:
		return !it.throwingStar()
	default:
		return false
	}
}

// throwingStar is true for a throwing star, told by its category or by its
// item ID.
func (it *PotionItem) throwingStar() bool {
	return it.Category == PotionCategoryStar || it.ItemID/10000 == potionStarIDBlock
}

// Counted is the table's items whose uses are counted (PotionItem.Counted),
// in its order: the items whose price the player may set.
func (t *PotionTable) Counted() []PotionItem {
	out := make([]PotionItem, 0, len(t.Items))

	for i := range t.Items {
		if t.Items[i].Counted() {
			out = append(out, t.Items[i])
		}
	}

	return out
}
