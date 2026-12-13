package entity

import "encoding/json"

// starTableAsset names the file ParseStarTable reads.
const starTableAsset string = "star_table.json"

// StarKind is what an item of the star table is.
type StarKind uint8

const (
	// StarThrowing is a kind of throwing star: its slots are counted.
	StarThrowing StarKind = iota
	// StarDecoy is another Use item seen beside the stars, kept so that it
	// is never taken for one.
	StarDecoy
)

// StarItem is one thing the inventory's Use tab holds: its name, whether it
// is a throwing star, and fingerprints of its icon (a few numbers about its
// colours and shape, the potion bar's kind of fingerprint: no game art is
// kept), measured on real inventory slots, made from the item's icon drawn
// on a slot, or both.
type StarItem struct {
	Name string
	// ItemID is the game's item number, 0 when it is not known for sure.
	ItemID int
	Kind   StarKind
	// Seen holds the fingerprints measured on real slots, SeenFiltered
	// those under the game's "Default Ratio (Filter Applied)"; either may
	// be empty.
	Seen         [][]float32
	SeenFiltered [][]float32
	// Reference holds the fingerprints made from the item's icon drawn on a
	// slot as the inventory shows one, at a few sub-pixel placements; they
	// are less certain than seen ones. May be empty.
	Reference [][]float32
}

// StarTable is the items of assets/star_table.json, in its order.
type StarTable struct {
	Items []StarItem
}

// starItemFile mirrors one item of assets/star_table.json.
type starItemFile struct {
	Name         string      `json:"name"`
	ItemID       int         `json:"item_id"`
	Kind         string      `json:"kind"`
	Seen         [][]float32 `json:"seen"`
	SeenFiltered [][]float32 `json:"seen_filtered"`
	Reference    [][]float32 `json:"reference"`
}

// starTableFile mirrors assets/star_table.json.
type starTableFile struct {
	Items []starItemFile `json:"items"`
}

// ParseStarTable reads the bytes of assets/star_table.json. It returns
// *ErrBadAsset when the file does not parse, holds no star, an item has no
// name, a negative item ID, an unknown kind or no fingerprint at all (seen,
// seen filtered or reference), or a fingerprint is not
// PotionFingerprintLen numbers long: the reader compares fingerprints number
// by number without checking again.
func ParseStarTable(data []byte) (*StarTable, error) {
	var file starTableFile

	if err := json.Unmarshal(data, &file); err != nil {
		return nil, &ErrBadAsset{Asset: starTableAsset, Reason: "not valid JSON", Err: err}
	}

	table := &StarTable{Items: make([]StarItem, 0, len(file.Items))}
	stars := 0

	for i := range file.Items {
		f := &file.Items[i]

		if len(f.Name) == 0 {
			return nil, &ErrBadAsset{Asset: starTableAsset, Reason: "an item has no name"}
		}

		if f.ItemID < 0 {
			return nil, &ErrBadAsset{Asset: starTableAsset, Reason: "item '" + f.Name + "' has a negative item ID"}
		}

		item := StarItem{Name: f.Name, ItemID: f.ItemID, Seen: f.Seen, SeenFiltered: f.SeenFiltered, Reference: f.Reference}

		switch f.Kind {
		case "star":
			item.Kind = StarThrowing
			stars++
		case "decoy":
			item.Kind = StarDecoy
		default:
			return nil, &ErrBadAsset{Asset: starTableAsset, Reason: "item '" + f.Name + "' has an unknown kind '" + f.Kind + "'"}
		}

		if len(item.Seen)+len(item.SeenFiltered)+len(item.Reference) == 0 {
			return nil, &ErrBadAsset{Asset: starTableAsset, Reason: "item '" + f.Name + "' has no fingerprint"}
		}

		sets := [][][]float32{item.Seen, item.SeenFiltered, item.Reference}

		for k := range sets {
			for j := range sets[k] {
				if len(sets[k][j]) != PotionFingerprintLen {
					return nil, &ErrBadAsset{Asset: starTableAsset, Reason: "item '" + f.Name + "' has a fingerprint of the wrong length"}
				}
			}
		}

		table.Items = append(table.Items, item)
	}

	if stars == 0 {
		return nil, &ErrBadAsset{Asset: starTableAsset, Reason: "no throwing star"}
	}

	return table, nil
}
