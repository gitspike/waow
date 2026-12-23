# Method: how to judge a player or a pull

## No assumptions: every claim needs log numbers
- Give the number, what it is compared with, and the kill. Example: "Starfire 8.4 casts per minute; the 3 top players 12–14; Anara kill".
- If the log cannot show something, say so. Examples: why a player stopped casting, what they were assigned, which talents they have, how a spell works in this flavor. Name the data that would settle it.
- Do not give guide or class knowledge as advice unless top players' logs show the same.
- Check a surprising result against a second data source before you report it.

Why: a buff table can miss a form or stance that a player took before the pull. Example from 2026-12-22: a Balance Druid's buff table showed Moonkin Form on 4 of 13 kills, but the Moonkin Aura that the druid gave to the raid was in the log on all 13. A "not used" finding from the buff table alone was wrong.

## Benchmark against real data, not guides
- Judge a player against the top-ranked players of the same class and spec, on the same boss (`compare`).
- Judge a pull against kills of the same boss by other raids (`fight`).
- Use guides only to name mechanics.

Why: guide text and Classic knowledge were wrong for Forever more than once. Examples from 2026-12-20:
- Top Fury Warriors use Death Wish late on Amethrax, not on the pull.
- Other raids kill the Sonya Avatar about 12 s faster than a hand estimate said was possible.

## Compare rates, not totals
- Top kills are often much shorter than the player's kill. All numbers are per minute or % of the fight (`internal/analysis/profile.go`).
- Expected cooldown uses = top median casts per minute × the player's fight length.

## Read findings with care
- Findings are sorted by a fixed severity score (`internal/analysis/compare.go`, `compareFindings`). It is a hint, not a measured DPS gain.
- Buff labels: `self` (own spell or consumable), `raid` (given by others), `proc` (talents, enchants) (`internal/analysis/compare.go`, `Owner`). Only `self` buffs give strong findings.
- The tool does not know what an item or consumable does. Example: Rumsey Rum Black Label gives Stamina, not rage. Check before you advise.
- Read the game notes of the flavor (`waow flavors --notes <flavor>`) before you give class advice.

## Read a death from the first hit, not the last
- The killing blow is often small. Look at the time since health was last high (`waow deaths`, `internal/analysis/deaths.go`). 90% to dead in 2 s leaves time for one heal; 12 s with little healing is another problem.
- Count only the first four deaths of a pull for patterns. After that the pull is lost and everybody dies.
- The log has no cooldowns, no line of sight and no assignments. The review marks these as estimates or leaves them out. Keep that when you tell the user.

## Give the easy fixes first
Order advice by gain for effort: deaths and avoidable damage, then missed cooldowns, then rotation and uptime, then consumables and explosives.
