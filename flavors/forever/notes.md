---
checked: 2026-12-20
game_build: 1.60.1 (Warrior page of foreverchanges.pro, 2026-12-18)
---

# WoW: Forever game notes

Game facts that change how to read a log. Forever classes differ from Classic. Check the date: patches change these facts.

Facts found on the web on 2026-12-20. Web guides were not all in agreement. The data from top players is the better reference.

## The game
| Fact | Source |
|------|--------|
| Blizzard's official "Classic+". Announced 2026-09-12 at BlizzCon. Launched 2026-11-04. | https://blizzardwatch.com/2026/09/12/world-warcraft-forever-long-speculated-classic-plus-unveiled-will-launch-worldwide-november-4-2026/ |
| Level cap 60. New zones, dungeons, two new raids, the Skyborne race. Both factions have Paladin and Shaman buffs. | https://www.icy-veins.com/wow-forever/news/warcraft-forever-releases-november-4-beta-starts-september-17/, https://foreverguide.net/classes/warrior/ |
| Raids opened 2026-12-09: Barrow Deeps (exactly 10 players, 8 bosses), Hyjal Summit (exactly 20, 13 bosses; not the TBC raid), Onyxia's Lair (40). | https://www.method.gg/wow-forever/wow-forever-raids-a-look-at-barrow-deeps-hyjal-summit-and-onyxias-lair |
| Warcraft Logs servers are named by type: PvP, Normal, Roleplay, Roleplay PvP, per region. | Forever API `worldData.regions` query, 2026-12-20 |

## Warrior (Fury) changes against Classic
Source: https://foreverchanges.pro/class/warrior (build 1.60.1, 2026-12-18) and https://foreverguide.net/classes/warrior/.

| Ability | Forever |
|---------|---------|
| Death Wish | +20% physical damage, Fear immunity, +5% damage taken, 30 s. Logs show reuse after about 180 s. |
| Recklessness | +100% crit for 15 s, +20% damage taken, 30 min cooldown |
| Battle Shout | +12 attack power (Classic: 20), 3 min |
| Bloodthirst | 6 s cooldown (from logs). No heal. +10% movement speed for 10 s. |
| Reckless Swings (new talent) | Next 4 swings give +5 rage each, 8 s. One source says it costs 25% of base health. |
| Flurry | 3 ranks, up to +30% attack speed for 3 swings |
| Enrage | Can trigger from any damage taken |
| Sunder Armor | Unchanged: 15 rage, 5 stacks, 30 s |
| Victory Rush (new) | 30 s cooldown, heals 10% of max health, after a kill |
| Will to Survive | Human racial: removes stuns, 3 min |

Unclear: `Heaven's Blessing`. It appears in logs next to Death Wish and Recklessness. No web source found.

## Consumables seen in top-player logs
| Item | Effect | Source |
|------|--------|--------|
| Rumsey Rum Black Label | Stamina (Classic: +15 for 15 min). No rage. | https://warcraft.wiki.gg/wiki/Rumsey_Rum_(brand) |
| Mighty Rage Potion | Rage and Strength | unclear for Forever: no Forever source checked |

### Hyjal Summit, Bandalar: buffs of the 10 top Fury Warriors (2026-12-20)
Source: a `compare` report on Bandalar, 2026-12-20, buff table without the report filter.

| Buff | Top players with it |
|------|---------------------|
| Elixir of the Mongoose, Well Fed | 10 of 10 |
| Juju Power | 10 of 10 |
| Winterfall Firewater | 9 of 10 |
| Rage of Ages | 9 of 10 |
| Rumsey Rum Black Label | 8 of 10 |
| Greater Arcane Elixir | 2 of 10 |
| Any flask | 1 of 10 (Flask of Natural Precision, 45% uptime) |

- Top Fury Warriors do not use a flask on this boss. Flask of the Titans: 0 of 10.
- The report hides buffs with a low top median, so flasks do not show in the report table.
- `Rage of Ages` is a consumable. `buff_owner` (`waow/compare.py:84`) labels it "proc/talent".

### Hyjal Summit, The Wild King: buffs of the 10 top Fury Warriors (2026-12-20)
Source: top 10 Fury Warrior rankings, read with `build_profile` (`waow/profile.py:9`). Median DPS 1105.

| Buff or cast | Top players with it |
|--------------|---------------------|
| Elixir of the Mongoose, Well Fed | 10 of 10 |
| Winterfall Firewater | 9 of 10 |
| Juju Power | 8 of 10 |
| Rumsey Rum Black Label | 5 of 10 |
| Elixir of the Phalanx | 3 of 10 |
| Flask of Natural Aggression | 2 of 10 |
| Troll's Blood Elixir | 2 of 10 |
| Rage of Ages | 1 of 10 |
| Mighty Rage and Rend (casts) | 10 of 10 |
| Goblin Sapper Charge / Dense Dynamite (casts) | 8 / 6 of 10 |

- Rend damage, top 10 Fury Warriors: median 0.6% of damage on Bandalar (about 9 DPS), 1.2% on The Wild King (about 13 DPS). Max 2.5%. Why top players cast it anyway: probably `Bloodthrill` (see below).
- `Bloodthrill` (new, Arms tier 5, 2 ranks): main-hand hits on a target with your Rend have a 20% chance to enable Overpower. Sources: https://gamer-guides.com/warcraft-forever/warrior-talents-changes/ (tooltip), https://metabot.gg/en/wow-forever/abilities/warrior-rend (tier). Rend itself is unchanged from Classic: 147 damage over 21 s, 10 rage.
- Log check, The Wild King, top 10: 0.4–5.1% of damage from Overpower (median 3.0%). About half of Overpower casts come within 21 s of a Rend. Bandalar: Overpower median 0.7%.
- Unclear: if top Fury Warriors take `Bloodthrill`. The tool does not read talents. A common Fury build has 18 Arms points; tier 5 may need 20.
- Rage at stance swap, The Wild King, top 10, 53 swaps to Battle Stance before Overpower: rage at the swap is never above 25. 64% of swaps show exactly 25. Rage at the cast before the swap: median 36. Median loss: about 17 rage per swap. The 25 cap matches 10 base + 15 from Improved Tactical Mastery (https://kami-labs.fr/en/wow-forever/guerrier-wow-forever-sorts-et-talents-modifies/). Data: Casts events with `includeResources:true`; rage `amount` is in tenths. The tool does not read this field.

