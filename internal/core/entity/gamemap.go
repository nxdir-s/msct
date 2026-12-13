package entity

// GameMap is one line of the game's list of map names: the name as the game
// spells it, and whether the map is a town, where nobody farms.
type GameMap struct {
	Name string
	Town bool
}

// DefaultMaps is the list of map names msct ships: none.
//
// A full list, every map name of the game with its towns marked, would come
// from meowdb.com. That site asks for permission before a whole catalogue
// is republished, so msct does not carry the list
// (assets/NOTICE.md). domain.Maps works with an empty one: a map name is
// used as it was read, and only when every try at reading it agrees; no map
// is known to be a town; and a name read a letter off is not set right.
func DefaultMaps() []GameMap {
	return nil
}

// DefaultJobs is the class names as the status bar shows them (old-style,
// as in Classic World), job line by job line.
func DefaultJobs() []string {
	return []string{
		"Beginner",
		"Swordman", "Fighter", "Crusader", "Hero", "Page", "White Knight", "Paladin",
		"Spearman", "Dragon Knight", "Dark Knight",
		"Magician", "Wizard (Fire,Poison)", "Mage (Fire,Poison)", "Arch Mage (Fire,Poison)",
		"Wizard (Ice,Lightning)", "Mage (Ice,Lightning)", "Arch Mage (Ice,Lightning)",
		"Cleric", "Priest", "Bishop",
		"Archer", "Hunter", "Ranger", "Bowmaster", "Crossbowman", "Sniper", "Marksman",
		"Rogue", "Assassin", "Hermit", "Night Lord", "Bandit", "Chief Bandit", "Shadower",
		"Pirate", "Brawler", "Marauder", "Buccaneer", "Gunslinger", "Outlaw", "Corsair",
		"Warrior", "Bowman", "Thief",
	}
}
