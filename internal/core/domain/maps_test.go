package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/ports"
)

// Names of the tests' own map list. They are made up: msct does not ship
// the game's list (assets/NOTICE.md), and the rules are the same for any
// name.
const (
	mapsTestMeadow2 string = "Mushroom Meadow II"
	mapsTestMeadow3 string = "Mushroom Meadow III"
	mapsTestShaft1  string = "Old Quarry: Shaft 1"
	mapsTestShaft2  string = "Old Quarry: Shaft 2"
	// A long name: its key has 34 characters.
	mapsTestPines string = "The Hollow Beneath the Whispering Pines"
	// A name whose key has exactly the 24 characters from which a name is
	// long.
	mapsTestSteps  string = "Granite Steps of the Old King"
	mapsTestTown   string = "Lanternport"
	mapsTestAlley  string = "Lanternport Back Alley"
	mapsTestMarket string = "Lantern Market <3>"
	mapsTestGrove  string = "Fennel Grove"
	mapsTestGrave  string = "Fennel Grave"
	mapsTestBonus  string = "1st Rehearsal <Bonus>"
	// The list writes this one with a comma, msct without.
	mapsTestCoastListed string = "Amber Coast, West II"
	mapsTestCoast       string = "Amber Coast West II"
)

// mapsTestList is a small list of made-up maps: numbered near-duplicates,
// two long names, two towns, a pair one letter apart.
func mapsTestList() []entity.GameMap {
	return []entity.GameMap{
		{Name: mapsTestMeadow2},
		{Name: mapsTestMeadow3},
		{Name: mapsTestShaft1},
		{Name: mapsTestShaft2},
		{Name: mapsTestPines},
		{Name: mapsTestSteps},
		{Name: mapsTestTown, Town: true},
		{Name: mapsTestAlley},
		{Name: mapsTestMarket, Town: true},
		{Name: mapsTestGrove},
		{Name: mapsTestGrave},
		{Name: mapsTestBonus},
		{Name: mapsTestCoastListed},
	}
}

// mapsTestMaps is the tests' list under the default rules.
func mapsTestMaps() *Maps {
	return NewMaps(DefaultRules(), mapsTestList())
}

// mapsTestCase is one name as read and what is to come of it.
type mapsTestCase struct {
	read string
	want string
}

func TestMapsIsThePort(t *testing.T) {
	var maps ports.Maps = mapsTestMaps()

	assert.Equal(t, len(mapsTestList()), maps.Len())
}

func TestMapsDefaultRules(t *testing.T) {
	// A listed key more than 2 letters longer or shorter is not looked at;
	// 1 letter may be off, 2 from a key of 24; the best must beat the
	// second by 1; a cleaned name has at least 3 characters.
	assert.Equal(t, MapsRules{Allowed: 1, AllowedLong: 2, LongKey: 24, LengthSlack: 2, ClearBy: 1, MinName: 3}, DefaultRules().Maps)
}

func TestMapsCleanRomanNumerals(t *testing.T) {
	maps := mapsTestMaps()

	// "Il" at the end is read as "II", the OCR slips, and Roman numerals
	// misread by OCR. These names are test inputs, not a shipped map list.
	cases := []mapsTestCase{
		{read: "Rocky Road Il", want: "Rocky Road II"},
		{read: "ist Accompaniment <Bonus>", want: "1st Accompaniment <Bonus>"},
		{read: "1st Accompaniment <Bonus>", want: "1st Accompaniment <Bonus>"},
		{read: "The Land of Wild Boar Il", want: "The Land of Wild Boar II"},
		{read: "Rocky Road lI", want: "Rocky Road II"},
		{read: "Tree Dungeon Monkey Forest II", want: "Tree Dungeon Monkey Forest II"},
		{read: "Ant Tunnel l", want: "Ant Tunnel I"},
		{read: "Tree Dungeon Forest Up North Vil", want: "Tree Dungeon Forest Up North VII"},
		{read: "Tree Dungeon Forest Up North Vill", want: "Tree Dungeon Forest Up North VIII"},
		{read: "Ant Tunnel lV", want: "Ant Tunnel IV"},
		{read: "Ant Tunnel il", want: "Ant Tunnel II"},
		{read: "Rocky Road iil", want: "Rocky Road III"},
		{read: "Free Market 11", want: "Free Market 11"},
		{read: "Maple Mill", want: "Maple Mill"},
		{read: "Cave VX", want: "Cave VX"},

		// The same slips on made-up names.
		{read: "Mushroom Meadow Il", want: mapsTestMeadow2},
		{read: "Mushroom Meadow ll", want: mapsTestMeadow2},
		{read: "Mushroom Meadow I1", want: mapsTestMeadow2},
		{read: "Mushroom Meadow 1I", want: mapsTestMeadow2},
		{read: "Mushroom Meadow Ill", want: mapsTestMeadow3},
		{read: "Mushroom Meadow l", want: "Mushroom Meadow I"},
		{read: "Mushroom Meadow i", want: "Mushroom Meadow I"},
		// A lone "I" reads as "|", or as "!", "[" or "]" at the end.
		{read: "Mushroom Meadow |", want: "Mushroom Meadow I"},
		{read: "Mushroom Meadow ||", want: mapsTestMeadow2},
		{read: "Mushroom Meadow I|", want: mapsTestMeadow2},
		{read: "Mushroom Meadow !", want: "Mushroom Meadow I"},
		{read: "Mushroom Meadow [", want: "Mushroom Meadow I"},
		{read: "Mushroom Meadow ]", want: "Mushroom Meadow I"},
		{read: "Mushroom Meadow ] \n", want: "Mushroom Meadow I"},
		// ...but only when it stands alone, after a space at the end.
		{read: "Mushroom Meadow!", want: "Mushroom Meadow"},
		{read: "Mushroom ! Meadow", want: "Mushroom Meadow"},
		// "1" alone is a number, not a numeral (only digits: a number).
		{read: "Old Quarry: Shaft 1", want: mapsTestShaft1},
		{read: "Old Quarry: Shaft 11", want: "Old Quarry: Shaft 11"},
		// A digit next to a letter of a numeral is one.
		{read: "Mushroom Meadow V1", want: "Mushroom Meadow VI"},
		{read: "Mushroom Meadow 1V", want: "Mushroom Meadow IV"},
		{read: "Mushroom Meadow x", want: "Mushroom Meadow X"},
		{read: "Mushroom Meadow lX", want: "Mushroom Meadow IX"},
	}

	for i := range cases {
		assert.Equal(t, cases[i].want, maps.Clean(cases[i].read), "%q", cases[i].read)
	}
}

func TestMapsFixRoman(t *testing.T) {
	// A last word of up to six of "IVXivxl1|!" after a space is read as a
	// numeral when it makes one of up to XXIX.
	cases := []mapsTestCase{
		{read: "Road Vil", want: "Road VII"},
		{read: "Road lV", want: "Road IV"},
		{read: "Road il", want: "Road II"},
		{read: "Road V1", want: "Road VI"},
		{read: "Road !", want: "Road I"},
		{read: "Road |||", want: "Road III"},
		{read: "Road xxix", want: "Road XXIX"},
		{read: "Road XXVIII", want: "Road XXVIII"},
		{read: "Road xiv", want: "Road XIV"},
		{read: "Road\tvi", want: "Road\tVI"},
		{read: "Deep Road vi", want: "Deep Road VI"},

		// No numeral: left as it is.
		{read: "Road XXX", want: "Road XXX"},
		{read: "Road IIII", want: "Road IIII"},
		{read: "Road VX", want: "Road VX"},
		{read: "Road IVI", want: "Road IVI"},
		{read: "Road VV", want: "Road VV"},
		// Only digits: a number.
		{read: "Road 1", want: "Road 1"},
		{read: "Road 11", want: "Road 11"},
		{read: "Road 111", want: "Road 111"},
		// Another letter in the word: a word. A capital "L" is none of
		// the token's letters.
		{read: "Maple Mill", want: "Maple Mill"},
		{read: "Road IL", want: "Road IL"},
		{read: "Road Lil", want: "Road Lil"},
		{read: "Road V2", want: "Road V2"},
		// More than six characters.
		{read: "Road lllllll", want: "Road lllllll"},
		// Not the last word, or the only one.
		{read: "Vil Road", want: "Vil Road"},
		{read: "Vil", want: "Vil"},
		{read: "il", want: "il"},
		{read: "", want: ""},
		{read: "Road ", want: "Road "},
	}

	for i := range cases {
		assert.Equal(t, cases[i].want, fixRoman(cases[i].read), "%q", cases[i].read)
	}
}

func TestMapsIsRoman(t *testing.T) {
	numerals := []string{
		"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X",
		"XI", "XIV", "XV", "XIX", "XX", "XXIV", "XXVIII", "XXIX",
	}

	for i := range numerals {
		assert.True(t, isRoman(numerals[i]), numerals[i])
	}

	others := []string{"", "IIII", "VV", "VX", "IVI", "IXI", "XXX", "XXXI", "IIV", "IL", "VIIII", "XIXI"}

	for i := range others {
		assert.False(t, isRoman(others[i]), others[i])
	}
}

func TestMapsCleanOrdinals(t *testing.T) {
	maps := mapsTestMaps()

	// "ist", "Ist", "lst" and "Lst" as a word are "1st", "Znd" "2nd", and
	// "Srd", "Brd", "5rd" "3rd".
	cases := []mapsTestCase{
		{read: "ist Rehearsal <Bonus>", want: mapsTestBonus},
		{read: "Ist Rehearsal <Bonus>", want: mapsTestBonus},
		{read: "lst Rehearsal <Bonus>", want: mapsTestBonus},
		{read: "Lst Rehearsal <Bonus>", want: mapsTestBonus},
		{read: "1st Rehearsal <Bonus>", want: mapsTestBonus},
		{read: "Znd Rehearsal", want: "2nd Rehearsal"},
		{read: "znd Rehearsal", want: "2nd Rehearsal"},
		{read: "Srd Rehearsal", want: "3rd Rehearsal"},
		{read: "srd Rehearsal", want: "3rd Rehearsal"},
		{read: "Brd Rehearsal", want: "3rd Rehearsal"},
		{read: "brd Rehearsal", want: "3rd Rehearsal"},
		{read: "5rd Rehearsal", want: "3rd Rehearsal"},
		{read: "Rehearsal Hall ist Floor", want: "Rehearsal Hall 1st Floor"},
		{read: "Rehearsal Hall Znd", want: "Rehearsal Hall 2nd"},
		// Only a whole word is an ordinal.
		{read: "Mist Valley", want: "Mist Valley"},
		{read: "List of Names", want: "List of Names"},
		{read: "Bird Rock", want: "Bird Rock"},
		{read: "Sand Dune", want: "Sand Dune"},
		{read: "Rehearsal istanbul", want: "Rehearsal istanbul"},
		{read: "The 2nd Hall", want: "The 2nd Hall"},
	}

	for i := range cases {
		assert.Equal(t, cases[i].want, maps.Clean(cases[i].read), "%q", cases[i].read)
	}
}

func TestMapsCleanCharactersAndSpaces(t *testing.T) {
	maps := mapsTestMaps()

	// Anything but letters, digits and " '<>:.&()-" becomes a space, spaces
	// are single, and " .:-" is stripped from both ends.
	cases := []mapsTestCase{
		{read: "  Old   Quarry:  Shaft 2 \n", want: mapsTestShaft2},
		{read: ".-: Old Quarry: Shaft 2 :-.", want: mapsTestShaft2},
		{read: "Old\tQuarry:\nShaft 2", want: mapsTestShaft2},
		{read: "Old_Quarry: Shaft 2", want: mapsTestShaft2},
		{read: "Amber Coast, West II", want: mapsTestCoast},
		{read: "Amber Coast,West II", want: mapsTestCoast},
		{read: "Lantern Market <3>", want: mapsTestMarket},
		{read: "Miner's Rest & Co. (East-Side)", want: "Miner's Rest & Co. (East-Side)"},
		{read: "Café Road", want: "Caf Road"},
		{read: "“Fennel Grove”", want: mapsTestGrove},
		{read: "Fennel Grove*#@", want: mapsTestGrove},
		{read: "Fennel Grove...", want: mapsTestGrove},
	}

	for i := range cases {
		assert.Equal(t, cases[i].want, maps.Clean(cases[i].read), "%q", cases[i].read)
	}
}

func TestMapsCleanTooShortIsNoName(t *testing.T) {
	maps := mapsTestMaps()

	nothing := []string{"", " ", "ab", "a ", " ab ", ".:-", "!!", "\n", "a.", "--ab--", "éééé"}

	for i := range nothing {
		assert.Empty(t, maps.Clean(nothing[i]), "%q", nothing[i])
	}

	assert.Equal(t, "abc", maps.Clean("abc"))
	assert.Equal(t, "a b", maps.Clean("a b"))
	assert.Equal(t, "a I", maps.Clean("a l"))

	rules := DefaultRules()
	rules.Maps.MinName = 5

	longer := NewMaps(rules, nil)

	assert.Empty(t, longer.Clean("abcd"))
	assert.Equal(t, "abcde", longer.Clean("abcde"))
}

func TestMapsKey(t *testing.T) {
	// A key is only letters and digits, lower case.
	assert.Equal(t, "oldquarryshaft1", mapKey(mapsTestShaft1))
	assert.Equal(t, "lanternmarket3", mapKey(mapsTestMarket))
	assert.Equal(t, "ambercoastwestii", mapKey(mapsTestCoastListed))
	assert.Equal(t, mapKey(mapsTestCoastListed), mapKey(mapsTestCoast))
	assert.Equal(t, "1strehearsalbonus", mapKey(mapsTestBonus))
	assert.Empty(t, mapKey(""))
	assert.Empty(t, mapKey(" <>:.&()-'"))
	assert.Len(t, mapKey(mapsTestSteps), DefaultRules().Maps.LongKey)
	assert.Len(t, mapKey(mapsTestPines), 34)
}

func TestMapsNumbers(t *testing.T) {
	// The numbers of a name: every word of I, V and X, or of digits.
	assert.Equal(t, []string{"II"}, mapNumbers(mapsTestMeadow2))
	assert.Equal(t, []string{"III"}, mapNumbers(mapsTestMeadow3))
	assert.Equal(t, []string{"1"}, mapNumbers(mapsTestShaft1))
	assert.Equal(t, []string{"3"}, mapNumbers(mapsTestMarket))
	assert.Equal(t, []string{"12", "IV"}, mapNumbers("Area 12: Sector IV"))
	assert.Equal(t, []string{"IV", "12"}, mapNumbers("Sector IV (Area 12)"))
	assert.Equal(t, []string{"X"}, mapNumbers("Lanternpart X"))
	assert.Equal(t, []string{"V"}, mapNumbers("V's Den"))
	assert.Equal(t, []string{"I"}, mapNumbers("I"))

	// Not a word of its own, or not capitals: no number.
	assert.Empty(t, mapNumbers(mapsTestPines))
	assert.Empty(t, mapNumbers(mapsTestBonus))
	assert.Empty(t, mapNumbers("Mushroom Meadow"))
	assert.Empty(t, mapNumbers("Mushroom Meadow ii"))
	assert.Empty(t, mapNumbers("Road X1"))
	assert.Empty(t, mapNumbers("Road 1X"))
	assert.Empty(t, mapNumbers("Road A1"))
	assert.Empty(t, mapNumbers("Road I_I"))
	assert.Empty(t, mapNumbers(""))
}

func TestMapsEditDistance(t *testing.T) {
	assert.Equal(t, 0, editDistance("", ""))
	assert.Equal(t, 0, editDistance("meadow", "meadow"))
	assert.Equal(t, 3, editDistance("", "abc"))
	assert.Equal(t, 3, editDistance("abc", ""))
	assert.Equal(t, 1, editDistance("meadow", "meadaw"))
	assert.Equal(t, 1, editDistance("meadow", "meadw"))
	assert.Equal(t, 1, editDistance("meadow", "meaddow"))
	assert.Equal(t, 2, editDistance("ab", "ba"))
	assert.Equal(t, 3, editDistance("kitten", "sitting"))
	assert.Equal(t, 3, editDistance("sitting", "kitten"))
	assert.Equal(t, 1, editDistance(mapKey(mapsTestGrove), mapKey(mapsTestGrave)))
}

func TestMapsFindExactName(t *testing.T) {
	maps := mapsTestMaps()
	list := mapsTestList()

	for i := range list {
		found, ok := maps.Find(list[i].Name)

		require.True(t, ok, list[i].Name)
		assert.Equal(t, maps.Clean(list[i].Name), found.Name)
		assert.Equal(t, list[i].Town, found.Town, list[i].Name)
	}

	// Names that differ in punctuation, spaces or case are the same map,
	// in the list's spelling as msct writes it (no commas).
	cases := []mapsTestCase{
		{read: "old quarry shaft 1", want: mapsTestShaft1},
		{read: "Old Quarry Shaft 1", want: mapsTestShaft1},
		{read: "OLD QUARRY: SHAFT 2", want: mapsTestShaft2},
		{read: "OldQuarry:Shaft2", want: mapsTestShaft2},
		{read: "Lantern Market 3", want: mapsTestMarket},
		{read: mapsTestCoastListed, want: mapsTestCoast},
		{read: mapsTestCoast, want: mapsTestCoast},
		{read: "mushroom meadow ii", want: mapsTestMeadow2},
		{read: "1st Rehearsal Bonus", want: mapsTestBonus},
	}

	for i := range cases {
		found, ok := maps.Find(cases[i].read)

		require.True(t, ok, cases[i].read)
		assert.Equal(t, cases[i].want, found.Name, cases[i].read)
		assert.Equal(t, cases[i].want, maps.Snap(cases[i].read), cases[i].read)
	}
}

func TestMapsSnapOneLetterOff(t *testing.T) {
	maps := mapsTestMaps()

	cases := []mapsTestCase{
		// A letter changed, dropped or added.
		{read: "Mushroon Meadow II", want: mapsTestMeadow2},
		{read: "Mushrom Meadow II", want: mapsTestMeadow2},
		{read: "Mushrooom Meadow II", want: mapsTestMeadow2},
		{read: "Mushroon Meadow III", want: mapsTestMeadow3},
		{read: "Old Quarrv: Shaft 1", want: mapsTestShaft1},
		{read: "Old Quarrv Shaft 2", want: mapsTestShaft2},
		{read: "Lanternpart", want: mapsTestTown},
		{read: "Lanternport Back Aley", want: mapsTestAlley},
		{read: "Lantern Narket <3>", want: mapsTestMarket},
		{read: "1st Rehearsol <Bonus>", want: mapsTestBonus},
		{read: "Amber Coost West II", want: mapsTestCoast},
		// A long name too.
		{read: "The Hollow Beneath the Whispering Pinas", want: mapsTestPines},
	}

	for i := range cases {
		found, ok := maps.Find(cases[i].read)

		require.True(t, ok, cases[i].read)
		assert.Equal(t, cases[i].want, found.Name, cases[i].read)
		assert.Equal(t, cases[i].want, maps.Snap(cases[i].read), cases[i].read)
	}

	found, ok := maps.Find("Lanternpart")

	require.True(t, ok)
	assert.True(t, found.Town, "the town's flag comes with the snapped name")
}

func TestMapsSnapAfterClean(t *testing.T) {
	maps := mapsTestMaps()

	// OCR slips like "ist" for "1st" and "Il" for "II" are put right: a
	// name is cleaned, then snapped.
	cases := []mapsTestCase{
		{read: "ist Rehearsal <Bonus>", want: mapsTestBonus},
		{read: "1st Rehearsal <Bonus>", want: mapsTestBonus},
		{read: "Mushroom Meadow Il", want: mapsTestMeadow2},
		{read: "Mushroom Meadow lI", want: mapsTestMeadow2},
		{read: "Mushroon Meadow Il", want: mapsTestMeadow2},
		{read: "Mushroom Meadow Ill", want: mapsTestMeadow3},
		{read: "Amber Coast, West Il", want: mapsTestCoast},
		{read: "Old Quarry Shaft 2.", want: mapsTestShaft2},
	}

	for i := range cases {
		assert.Equal(t, cases[i].want, maps.Snap(maps.Clean(cases[i].read)), "%q", cases[i].read)
	}
}

func TestMapsNumbersMustMatch(t *testing.T) {
	maps := mapsTestMaps()

	// A different Roman numeral is a different map (not snapped), a short,
	// unclear name is not forced onto a map, and in a split vote "Deep
	// Valley" is not "Deep Valley I". The key of each of these is one or two letters from a
	// listed map's.
	kept := []string{
		"Mushroom Meadow I",
		"Mushroom Meadow IV",
		"Mushroom Meadow V",
		"Mushroom Meadow",
		"Mushroom Meadow 2",
		"Old Quarry: Shaft 3",
		"Old Quarry: Shaft 12",
		"Old Quarry: Shaft",
		"Old Quarry: Shaft I",
		"Lanternpart X",
		"Lanternport 2",
		"Lantern Market <4>",
		"Lantern Market",
	}

	for i := range kept {
		_, ok := maps.Find(kept[i])

		assert.False(t, ok, kept[i])
		assert.Equal(t, kept[i], maps.Snap(kept[i]))
	}

	// The near-duplicates are never taken for each other.
	assert.Equal(t, mapsTestMeadow2, maps.Snap(mapsTestMeadow2))
	assert.Equal(t, mapsTestMeadow3, maps.Snap(mapsTestMeadow3))
	assert.Equal(t, mapsTestShaft1, maps.Snap(mapsTestShaft1))
	assert.Equal(t, mapsTestShaft2, maps.Snap(mapsTestShaft2))
	assert.Equal(t, 1, editDistance(mapKey(mapsTestShaft1), mapKey(mapsTestShaft2)))
	assert.Equal(t, 1, editDistance(mapKey(mapsTestMeadow2), mapKey(mapsTestMeadow3)))
}

func TestMapsSnapTwoLettersOnlyInLongNames(t *testing.T) {
	maps := mapsTestMaps()
	rules := DefaultRules().Maps

	// Two letters off a short name: left alone.
	short := []string{
		"Mushroon Meadaw II",
		"Mushrom Meadw II",
		"Old Quarrv: Shoft 1",
		"Lanternpart Back Aley",
		"Lantarnpart",
	}

	for i := range short {
		require.Less(t, len(mapKey(short[i])), rules.LongKey, short[i])

		_, ok := maps.Find(short[i])

		assert.False(t, ok, short[i])
		assert.Equal(t, short[i], maps.Snap(short[i]))
	}

	// Two letters off a name whose key as read has 24 characters or more.
	long := []mapsTestCase{
		{read: "The Hollow Beneoth the Whispering Pinas", want: mapsTestPines},
		{read: "The Hollow Beneth the Whisperin Pines", want: mapsTestPines},
		{read: "The Holloww Beneath the Whispering Piines", want: mapsTestPines},
		{read: "Gramite Steps of the Old Kimg", want: mapsTestSteps},
		{read: "Gramite Steps of the Old Kinng", want: mapsTestSteps},
	}

	for i := range long {
		require.GreaterOrEqual(t, len(mapKey(long[i].read)), rules.LongKey, long[i].read)
		require.Equal(t, 2, editDistance(mapKey(long[i].read), mapKey(long[i].want)), long[i].read)

		assert.Equal(t, long[i].want, maps.Snap(long[i].read), long[i].read)
	}

	// It is the length of the key as read that counts (2 letters off from
	// 24 characters): with a letter dropped the key has 23.
	shorter := "Gramite Steps of the Old Kig"

	require.Len(t, mapKey(shorter), rules.LongKey-1)
	require.Equal(t, 2, editDistance(mapKey(shorter), mapKey(mapsTestSteps)))
	assert.Equal(t, shorter, maps.Snap(shorter))

	// Three letters off is too far for any name.
	far := []string{
		"The Hollaw Beneoth the Whispering Pinas",
		"Gramite Stebs of the Old Kimg",
	}

	for i := range far {
		require.GreaterOrEqual(t, len(mapKey(far[i])), rules.LongKey, far[i])

		_, ok := maps.Find(far[i])

		assert.False(t, ok, far[i])
		assert.Equal(t, far[i], maps.Snap(far[i]))
	}
}

func TestMapsSnapNeedsOneClearMatch(t *testing.T) {
	maps := mapsTestMaps()

	// One letter from "Fennel Grove" and from "Fennel Grave": neither.
	_, ok := maps.Find("Fennel Grxve")

	assert.False(t, ok)
	assert.Equal(t, "Fennel Grxve", maps.Snap("Fennel Grxve"))

	// The names themselves are on the list.
	assert.Equal(t, mapsTestGrove, maps.Snap(mapsTestGrove))
	assert.Equal(t, mapsTestGrave, maps.Snap(mapsTestGrave))
	assert.Equal(t, mapsTestGrove, maps.Snap("fennel grove"))

	// Whichever comes first in the list.
	forward := NewMaps(DefaultRules(), []entity.GameMap{{Name: mapsTestGrove}, {Name: mapsTestGrave}})
	backward := NewMaps(DefaultRules(), []entity.GameMap{{Name: mapsTestGrave}, {Name: mapsTestGrove}})

	assert.Equal(t, "Fennel Grxve", forward.Snap("Fennel Grxve"))
	assert.Equal(t, "Fennel Grxve", backward.Snap("Fennel Grxve"))

	// With only one of them listed the same read is its clear match.
	alone := NewMaps(DefaultRules(), []entity.GameMap{{Name: mapsTestGrave}})

	assert.Equal(t, mapsTestGrave, alone.Snap("Fennel Grxve"))
}

func TestMapsSnapTakesTheCloserOfTwo(t *testing.T) {
	// One letter from the Pines, two from the Vines: the Pines are the
	// clear match ("second - best[0] >= 1"), in either order of the list.
	const (
		vines string = "The Hollow Beneath the Whispering Vines"
		read  string = "The Hollow Beneath the Whispering Pinas"
	)

	require.Equal(t, 1, editDistance(mapKey(read), mapKey(mapsTestPines)))
	require.Equal(t, 2, editDistance(mapKey(read), mapKey(vines)))

	forward := NewMaps(DefaultRules(), []entity.GameMap{{Name: mapsTestPines}, {Name: vines}})
	backward := NewMaps(DefaultRules(), []entity.GameMap{{Name: vines}, {Name: mapsTestPines}})

	assert.Equal(t, mapsTestPines, forward.Snap(read))
	assert.Equal(t, mapsTestPines, backward.Snap(read))

	// Asked to be clear by two, it is not.
	rules := DefaultRules()
	rules.Maps.ClearBy = 2

	assert.Equal(t, read, NewMaps(rules, []entity.GameMap{{Name: mapsTestPines}, {Name: vines}}).Snap(read))
	assert.Equal(t, read, NewMaps(rules, []entity.GameMap{{Name: vines}, {Name: mapsTestPines}}).Snap(read))
	assert.Equal(t, mapsTestPines, NewMaps(rules, []entity.GameMap{{Name: mapsTestPines}}).Snap(read))
}

func TestMapsSnapComparesOnlyNamesOfLikeLength(t *testing.T) {
	// A listed key more than 2 letters longer or shorter is not looked at, even
	// when more letters may be off.
	const read string = "Fennel Grovexyz"

	rules := DefaultRules()
	rules.Maps.Allowed = 5

	require.Equal(t, 3, editDistance(mapKey(read), mapKey(mapsTestGrove)))

	assert.Equal(t, read, NewMaps(rules, []entity.GameMap{{Name: mapsTestGrove}}).Snap(read))
	assert.Equal(t, mapsTestGrove, NewMaps(rules, []entity.GameMap{{Name: mapsTestGrove}}).Snap("Fennel Grovexy"))

	rules.Maps.LengthSlack = 3

	assert.Equal(t, mapsTestGrove, NewMaps(rules, []entity.GameMap{{Name: mapsTestGrove}}).Snap(read))
}

func TestMapsUnlistedNameIsKept(t *testing.T) {
	maps := mapsTestMaps()

	// A map that is not on the list (an event map) is kept as read.
	kept := []string{"Halloween Event Field", "Harvest Festival Field", "Somewhere Else", ""}

	for i := range kept {
		_, ok := maps.Find(kept[i])

		assert.False(t, ok, kept[i])
		assert.Equal(t, kept[i], maps.Snap(kept[i]))
	}
}

func TestMapsTowns(t *testing.T) {
	maps := mapsTestMaps()

	// Towns are known, a hunting map with a town's name in it is not a
	// town, and an unknown name is not either.
	assert.True(t, maps.IsTown(mapsTestTown))
	assert.True(t, maps.IsTown(mapsTestMarket))
	assert.True(t, maps.IsTown("lanternport"))
	assert.True(t, maps.IsTown("Lantern Market 3"))

	assert.False(t, maps.IsTown(mapsTestAlley))
	assert.False(t, maps.IsTown(mapsTestMeadow2))
	assert.False(t, maps.IsTown("Halloween Event Field"))
	assert.False(t, maps.IsTown(""))
	// IsTown looks the key up; it does not snap.
	assert.False(t, maps.IsTown("Lanternpart"))
	assert.False(t, maps.IsTown("Lantern Market <4>"))
}

func TestMapsEmptyList(t *testing.T) {
	// What msct ships: entity.DefaultMaps() is empty.
	require.Empty(t, entity.DefaultMaps())

	lists := [][]entity.GameMap{nil, {}, entity.DefaultMaps()}

	for i := range lists {
		maps := NewMaps(DefaultRules(), lists[i])

		assert.Equal(t, 0, maps.Len())

		names := []string{mapsTestMeadow2, "Mushroon Meadow II", mapsTestTown, "Halloween Event Field", ""}

		for j := range names {
			found, ok := maps.Find(names[j])

			assert.False(t, ok, names[j])
			assert.Equal(t, entity.GameMap{}, found)
			assert.Equal(t, names[j], maps.Snap(names[j]))
			assert.False(t, maps.IsTown(names[j]), names[j])
		}

		// The name is still cleaned, and kept as cleaned.
		assert.Equal(t, mapsTestMeadow2, maps.Clean("Mushroom Meadow Il"))
		assert.Equal(t, mapsTestMeadow2, maps.Snap(maps.Clean(" Mushroom Meadow Il\n")))
		assert.Equal(t, "Mushroon Meadow II", maps.Snap(maps.Clean("Mushroon Meadow lI")))
		assert.Equal(t, mapsTestBonus, maps.Snap(maps.Clean("ist Rehearsal <Bonus>")))
	}
}

func TestMapsListIsCleanedWhenBuilt(t *testing.T) {
	// Every listed name is cleaned when the list is built, a name that cleans
	// to nothing is dropped, and of two with the same key the later is kept.
	maps := NewMaps(DefaultRules(), []entity.GameMap{
		{Name: "??"},
		{Name: ""},
		{Name: "ab"},
		{Name: "  Twin   Rock  "},
		{Name: "Lone Pine", Town: false},
		{Name: "Lone-Pine", Town: true},
	})

	assert.Equal(t, 3, maps.Len(), "names that clean to nothing are left out")

	found, ok := maps.Find("twin rock")

	require.True(t, ok)
	assert.Equal(t, entity.GameMap{Name: "Twin Rock"}, found)

	// Of two maps with one key the later one stands.
	found, ok = maps.Find("Lone Pine")

	require.True(t, ok)
	assert.Equal(t, entity.GameMap{Name: "Lone-Pine", Town: true}, found)
	assert.True(t, maps.IsTown("lonepine"))

	_, ok = maps.Find("ab")
	assert.False(t, ok)
}

func TestMapsListIsNotKept(t *testing.T) {
	list := mapsTestList()
	maps := NewMaps(DefaultRules(), list)

	list[0].Name = "Something Else"
	list[6].Town = false

	assert.Equal(t, mapsTestMeadow2, maps.Snap("Mushroon Meadow II"))
	assert.True(t, maps.IsTown(mapsTestTown))
}

func TestMapsMatchRatio(t *testing.T) {
	// Python's difflib.SequenceMatcher(None, a, b).ratio() for the same
	// strings. "tide" and "diet" are the documentation's example of the
	// answer changing with the order.
	assert.InDelta(t, 0.25, matchRatio("tide", "diet"), 1e-12)
	assert.InDelta(t, 0.5, matchRatio("diet", "tide"), 1e-12)
	assert.InDelta(t, 0.75, matchRatio("abcd", "bcde"), 1e-12)
	assert.InDelta(t, 0.8333333333333334, matchRatio("bandlt", "bandit"), 1e-12)
	assert.InDelta(t, 0.8, matchRatio("roque", "rogue"), 1e-12)
	assert.InDelta(t, 0.6666666666666666, matchRatio("bandit", "chief bandit"), 1e-12)
	// A misread map name is matched to the known one ("Ketning City").
	assert.InDelta(t, 0.9166666666666666, matchRatio("ketning city", "kerning city"), 1e-12)
	assert.InDelta(t, 1.0, matchRatio("bandit", "bandit"), 1e-12)
	assert.InDelta(t, 1.0, matchRatio("", ""), 1e-12)
	assert.InDelta(t, 0.0, matchRatio("abc", ""), 1e-12)
	assert.InDelta(t, 0.0, matchRatio("", "abc"), 1e-12)
	assert.InDelta(t, 0.0, matchRatio("xyzzy", "bandit"), 1e-12)

	// Strings of few different letters, where many blocks are as long and
	// which one is taken first decides the answer (values from difflib).
	assert.InDelta(t, 0.4444444444444444, matchRatio("aaaaabaaa", "babbbbaab"), 1e-12)
	assert.InDelta(t, 0.7058823529411765, matchRatio("abbbababbb", "aaababb"), 1e-12)
	assert.InDelta(t, 0.6666666666666666, matchRatio("bbbabbbbb", "bbaabbabaabb"), 1e-12)
	assert.InDelta(t, 0.375, matchRatio("aacbcbb", "abccccaca"), 1e-12)
	assert.InDelta(t, 0.32, matchRatio("dbfgcda", "a afecebghhcecahbg"), 1e-12)
	assert.InDelta(t, 0.24242424242424243, matchRatio("hhhbedhhdebh  cec", "agdd fbaaedaggc "), 1e-12)
}
