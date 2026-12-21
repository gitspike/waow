# Method: how to judge a player or a pull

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

## Give the easy fixes first
Order advice by gain for effort: deaths and avoidable damage, then missed cooldowns, then rotation and uptime, then consumables and explosives.
