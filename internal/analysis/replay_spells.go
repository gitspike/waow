package analysis

import "strings"

// The API does not say which spells are defensive, or how large an area is. These lists use
// spell names without the rank, and are the same for all flavors.

var defensives = nameSet(
	// Warrior, Paladin
	"Shield Wall", "Last Stand", "Shield Block", "Enraged Regeneration", "Rallying Cry", "Spell Reflection", "Die by the Sword",
	"Divine Shield", "Divine Protection", "Holy Shield", "Lay on Hands", "Ardent Defender", "Guardian of Ancient Kings",
	"Blessing of Protection", "Hand of Protection", "Blessing of Sacrifice", "Hand of Sacrifice", "Divine Sacrifice", "Templar's Bulwark",
	// Priest, Mage, Warlock
	"Power Word: Shield", "Pain Suppression", "Guardian Spirit", "Dispersion", "Desperate Prayer", "Fade", "Power Word: Barrier",
	"Ice Block", "Ice Barrier", "Mana Shield", "Fire Ward", "Frost Ward", "Shadow Ward", "Sacrifice", "Unending Resolve",
	// Druid, Rogue, Hunter, Shaman, Death Knight
	"Barkskin", "Frenzied Regeneration", "Survival Instincts", "Ironbark", "Evasion", "Vanish", "Cloak of Shadows", "Feint", "Cheat Death",
	"Feign Death", "Deterrence", "Aspect of the Turtle", "Shamanistic Rage", "Astral Shift", "Stoneclaw Totem", "Earth Shield", "Grounding Totem",
	"Icebound Fortitude", "Anti-Magic Shell", "Vampiric Blood", "Bone Shield",
	// races and items
	"Stoneform", "Shadowmeld", "Greater Stoneshield", "Limited Invulnerability Potion", "Invulnerability", "Contingency Plan",
)

func isDefensive(name string) bool {
	return defensives[name] || strings.HasSuffix(name, "Healthstone") || strings.HasSuffix(name, "Healing Potion") ||
		name == "Wildvine Potion" || strings.HasSuffix(name, "Protection Potion")
}

var taunts = nameSet("Taunt", "Growl", "Mocking Blow", "Challenging Shout", "Challenging Roar", "Hand of Reckoning", "Righteous Defense", "Dark Command", "Death Grip", "Provoke")

type areaKind int

const (
	areaPulse  areaKind = iota // once around the caster
	areaGround                 // stays where the caster stood
	areaTotem                  // around the summoned totem
	areaAura                   // around the caster while the buff of the same name is on
)

type area struct {
	kind   areaKind
	yards  int
	millis int64
}

// areas around a caster or totem: the location is in the log, the radius is not. The radii are
// the usual ones from the spell texts; talents can make them larger. Spells aimed at the
// ground (Blizzard, Flamestrike, ...) are left out: the log has no location for them.
var areas = map[string]area{
	"Consecration":     {areaGround, 8, 8000},
	"Magma Totem":      {areaTotem, 8, 20000},
	"Hellfire":         {areaAura, 10, 15000},
	"Arcane Explosion": {areaPulse, 10, 600},
	"Frost Nova":       {areaPulse, 10, 600},
	"Blast Wave":       {areaPulse, 10, 600},
	"Holy Nova":        {areaPulse, 10, 600},
	"Thunder Clap":     {areaPulse, 8, 600},
	"Whirlwind":        {areaPulse, 8, 600},
	"Psychic Scream":   {areaPulse, 8, 600},
	"Howl of Terror":   {areaPulse, 10, 600},
}

func nameSet(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

// baseName removes the rank that some logs add: "Consecration (Rank 5)" -> "Consecration".
func baseName(n string) string {
	if i := strings.LastIndex(n, " (Rank "); i > 0 {
		return n[:i]
	}
	return n
}
