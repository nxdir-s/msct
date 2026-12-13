package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nxdir-s/msct/internal/core/entity"
)

// mapEntry is one map of the list: its name as msct writes names, its key,
// whether it is a town, and the numbers in its name.
type mapEntry struct {
	name    string
	key     string
	town    bool
	numbers []string
}

// Maps is the game's own map names: it spells a map the way the game does
// and knows the towns, where nobody farms. It helps; it is no gate: a name
// that is not in it (an event map, a new map) is used as it was read.
//
// The list is injected. Production gives it entity.DefaultMaps(), which is
// empty, because msct does not ship a map list (assets/NOTICE.md): every
// name is then "not on the list".
//
// Maps holds no state after it is built and may be used from any
// goroutine. It implements ports.Maps.
type Maps struct {
	rules   MapsRules
	entries []mapEntry
	// byKey is the place in entries of the map with each key. Of two maps
	// with one key the later one of the list stands.
	byKey map[string]int
}

// NewMaps builds the list from rules.Maps and the game's maps. A name that
// cleans to nothing is left out.
func NewMaps(rules Rules, list []entity.GameMap) *Maps {
	m := &Maps{rules: rules.Maps, byKey: make(map[string]int, len(list))}

	for i := range list {
		// As msct writes names (no commas).
		style := m.Clean(list[i].Name)
		if len(style) == 0 {
			continue
		}

		key := mapKey(list[i].Name)
		m.entries = append(m.entries, mapEntry{name: style, key: key, town: list[i].Town, numbers: mapNumbers(style)})
		m.byKey[key] = len(m.entries) - 1
	}

	return m
}

// Len is how many maps the list holds.
func (m *Maps) Len() int {
	return len(m.entries)
}

// Find is the list's map for a name as read. It is false when the name is
// not on the list and no map is its one clear match: a letter misread (two
// in a long name), with the same numbers. Two names about as close, or one
// too far, are left alone.
func (m *Maps) Find(read string) (entity.GameMap, bool) {
	key := mapKey(read)

	if at, ok := m.byKey[key]; ok {
		return entity.GameMap{Name: m.entries[at].name, Town: m.entries[at].town}, true
	}

	numbers := mapNumbers(read)
	best, bestAt, second := -1, -1, -1

	for i := range m.entries {
		e := &m.entries[i]

		if !sameStrings(e.numbers, numbers) || absInt(len(e.key)-len(key)) > m.rules.LengthSlack {
			continue
		}

		d := editDistance(key, e.key)

		switch {
		case best < 0 || d < best:
			if best >= 0 {
				second = best
			}

			best, bestAt = d, i
		case second < 0 || d < second:
			second = d
		}
	}

	allowed := m.rules.Allowed
	if len(key) >= m.rules.LongKey {
		allowed = m.rules.AllowedLong
	}

	if best < 0 || best > allowed || (second >= 0 && second-best < m.rules.ClearBy) {
		return entity.GameMap{}, false
	}

	return entity.GameMap{Name: m.entries[bestAt].name, Town: m.entries[bestAt].town}, true
}

// Snap is the game's spelling of a map name as read, or the name as it is
// when it is not on the list.
func (m *Maps) Snap(name string) string {
	if found, ok := m.Find(name); ok {
		return found.Name
	}

	return name
}

// IsTown is true for one of the game's towns. A name that is not on the list
// is none.
func (m *Maps) IsTown(name string) bool {
	at, ok := m.byKey[mapKey(name)]

	return ok && m.entries[at].town
}

// Clean is a map name as a text recognizer gave it, put the way msct writes
// names: only the characters a map name has, single spaces, and the slips a
// recognizer makes on Roman numerals and ordinals set right ("Rocky Road Il"
// is "Rocky Road II", "ist Accompaniment" is "1st Accompaniment"). A name
// shorter than Rules.Maps.MinName is no name: the answer is empty.
func (m *Maps) Clean(text string) string {
	// A lone "I" (as in "... I") reads as "|".
	runes := []rune(strings.ReplaceAll(text, "|", "I"))

	// ...or as "!", "[" or "]" when it stands alone at the end.
	last := len(runes) - 1
	for last >= 0 && unicode.IsSpace(runes[last]) {
		last--
	}

	if last >= 1 && strings.ContainsRune("![]", runes[last]) && unicode.IsSpace(runes[last-1]) {
		runes[last] = 'I'
	}

	for i := range runes {
		if !mapNameRune(runes[i]) {
			runes[i] = ' '
		}
	}

	name := strings.Trim(strings.Join(strings.Fields(string(runes)), " "), " .:-")

	// Roman numerals read as l's, 1's and i's ("Vil" is VII).
	name = fixRoman(name)

	words := strings.Split(name, " ")

	for i := range words {
		words[i] = fixOrdinal(words[i])
	}

	name = strings.Join(words, " ")

	if len([]rune(name)) < m.rules.MinName {
		return ""
	}

	return name
}

// mapNameRune is true for a character a map name may hold.
func mapNameRune(r rune) bool {
	switch {
	case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		return true
	default:
		return strings.ContainsRune(" '<>:.&()-", r)
	}
}

// fixOrdinal sets a misread ordinal right: "ist" and "lst" are "1st", "Znd"
// is "2nd", "Srd", "Brd" and "5rd" are "3rd". Any other word comes back as
// it is.
func fixOrdinal(word string) string {
	if len(word) != 3 {
		return word
	}

	switch {
	case strings.ContainsRune("IiLl", rune(word[0])) && word[1:] == "st":
		return "1st"
	case strings.ContainsRune("Zz", rune(word[0])) && word[1:] == "nd":
		return "2nd"
	case strings.ContainsRune("SsBb5", rune(word[0])) && word[1:] == "rd":
		return "3rd"
	default:
		return word
	}
}

// fixRoman sets right a last word that is a Roman numeral misread ("Vil" is
// VII, "lV" is IV, "il" is II, "V1" is VI). Plain numbers ("Free Market 11")
// and ordinary words are left alone.
func fixRoman(name string) string {
	at := strings.LastIndexFunc(name, unicode.IsSpace)
	if at < 0 {
		return name
	}

	// The space may be longer than one byte.
	_, size := utf8.DecodeRuneInString(name[at:])
	token := name[at+size:]

	if len(token) < 1 || len(token) > 6 {
		return name
	}

	letters := false
	numeral := make([]byte, 0, len(token))

	for i := range len(token) {
		c := token[i]

		switch {
		case strings.IndexByte("liI1|!", c) >= 0:
			numeral = append(numeral, 'I')
		case c == 'v' || c == 'V':
			numeral = append(numeral, 'V')
		case c == 'x' || c == 'X':
			numeral = append(numeral, 'X')
		default:
			return name
		}

		if c != '1' {
			letters = true
		}
	}

	if !letters || !isRoman(string(numeral)) {
		// Only digits: a number. Or no numeral at all.
		return name
	}

	return name[:at+size] + string(numeral)
}

// isRoman is true for a Roman numeral from I to XXIX, written the usual way.
func isRoman(numeral string) bool {
	if len(numeral) == 0 {
		return false
	}

	rest := numeral
	for i := 0; i < 2 && strings.HasPrefix(rest, "X"); i++ {
		rest = rest[1:]
	}

	switch rest {
	case "IX", "IV", "", "I", "II", "III", "V", "VI", "VII", "VIII":
		return true
	default:
		return false
	}
}

// mapKey is a name with only its letters and digits, in lower case: names
// that differ in punctuation are the same map.
func mapKey(name string) string {
	key := make([]byte, 0, len(name))

	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			key = append(key, byte(r))
		}
	}

	return string(key)
}

// mapNumbers is the Roman numerals and the numbers in a map name: the words
// made of I, V and X alone, or of digits alone. Maps that differ in these
// are different maps.
func mapNumbers(name string) []string {
	var out []string

	words := strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
	})

	for i := range words {
		if len(strings.Trim(words[i], "IVX")) == 0 || len(strings.TrimFunc(words[i], unicode.IsDigit)) == 0 {
			out = append(out, words[i])
		}
	}

	return out
}

// sameStrings is true when a and b hold the same strings in the same order.
func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// editDistance is how many characters must be put in, taken out or changed
// to make a into b.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	row := make([]int, len(rb)+1)

	for j := range prev {
		prev[j] = j
	}

	for i := range ra {
		row[0] = i + 1

		for j := range rb {
			cost := 1
			if ra[i] == rb[j] {
				cost = 0
			}

			row[j+1] = min(prev[j+1]+1, row[j]+1, prev[j]+cost)
		}

		prev, row = row, prev
	}

	return prev[len(rb)]
}

// matchRatio is how alike two strings are, from 0 to 1: twice the number of
// characters in their matching blocks over the length of both. The blocks
// are found as Python's difflib.SequenceMatcher finds them (the longest
// common block first, the earliest of several, then the same on both sides
// of it), so the answer is SequenceMatcher(None, a, b).ratio(), which class
// names and the log's map names are decided by. The strings here are far
// shorter than the 200 characters from which difflib starts leaving common
// characters out.
func matchRatio(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)

	if len(ra)+len(rb) == 0 {
		return 1
	}

	return 2 * float64(matchingRunes(ra, rb)) / float64(len(ra)+len(rb))
}

// matchingRunes is the number of characters in the matching blocks of a
// and b.
func matchingRunes(a, b []rune) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}

	// The longest block that is in both, the one that starts earliest in
	// a, and of those the one earliest in b: runs[j] is the length of the
	// common run that ends at a[i] and b[j].
	bestA, bestB, bestLen := 0, 0, 0
	runs := make([]int, len(b)+1)

	for i := range a {
		// From the right, so that runs[j] still holds the row above.
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] != b[j] {
				runs[j+1] = 0

				continue
			}

			n := runs[j] + 1
			runs[j+1] = n

			startA, startB := i-n+1, j-n+1

			if n > bestLen || (n == bestLen && (startA < bestA || (startA == bestA && startB < bestB))) {
				bestA, bestB, bestLen = startA, startB, n
			}
		}
	}

	if bestLen == 0 {
		return 0
	}

	return bestLen + matchingRunes(a[:bestA], b[:bestB]) + matchingRunes(a[bestA+bestLen:], b[bestB+bestLen:])
}
