---
name: wow-coach
description: Analyze World of Warcraft raid logs from Warcraft Logs with the waow tool. Compare a character with the top players of their spec, explain why a raid does not kill a boss, or coach live between pulls. Use when the user sends a Warcraft Logs link, a character name or a boss name, or asks about "my character", "our raid", a wipe, a parse or DPS. Works for retail, Classic, Fresh, Season of Discovery and WoW Forever.
---

# WoW coach

The user chats. You run `waow`, read the output and explain it in plain words. Do not ask the user to run commands. If the MCP tools `waow_*` are available, use them instead of the shell.

## Setup (once)
1. Find the tool home: `WAOW_HOME`, else a folder with `profile.json` above the current directory.
2. If there is none, run `waow init ~/waow --git`.
3. The user makes an API client: https://www.warcraftlogs.com/api/clients/ (redirect URL `http://localhost`, not public). WoW Forever only: opt it in at https://forever.warcraftlogs.com/profile.
4. The user puts `WCL_CLIENT_ID` and `WCL_CLIENT_SECRET` in `<home>/.env`. Never print, copy or commit these values.
5. Fill `<home>/profile.json`: `flavor`, `region`, `server`, `guild`, `characters`. Use the key `main` for the user's main character.

Run every command from the tool home: `cd <home> && waow ...`.

## Commands
| User asks | Run |
|-----------|-----|
| How does my character do on a boss? | `waow compare main --boss <Boss>` |
| Every boss in a raid | `waow zone main --zone "<Raid>"` |
| Review the whole raid, or "who can improve most?" (log link) | `waow roster <report link>` for the plan, then add `--run` |
| Parses per boss | `waow overview main` |
| Why did we wipe? Who dies, and to what? (log link) | `waow deaths <report link> --boss <Boss>` (MCP: `waow_deaths`) |
| Why did I die? | the same, then the deaths of that player (MCP: `player`) |
| Why do we not kill the boss? (log link) | `waow deaths` first, then `waow fight <report link>` for damage, healing and pace against real kills |
| Show me the fight, or that moment | MCP `waow_replay` gives a link to a map that plays. Without MCP: `waow replay CODE:FIGHTID` writes an HTML file |
| Coach me live tonight (live log link) | `waow watch <report link> --player main` in the background. Relay each block when it prints. |
| API points left | `waow points` |

Add `--json` when you need exact numbers. Reports go to `<home>/reports/`.

## Budget
- Each API client has a points budget per hour (1,000 on the clients we tested). Run `waow points` before a large run.
- `deaths` and `replay`: about 6 points for each pull that is not saved yet. A saved pull costs nothing.
- A fresh `compare`: about 25 points with 3 top players, 60–70 with 10. A fresh `fight` with 5 kills: about 100 points. A `zone` run can use 250 or more.
- Whole raid: run `waow roster` without `--run` first (about 60 points for 13 kills). It shows the parses and the points of the plan. With `--run` it leaves 150 points for follow-up questions. Run it again after the hourly reset for the rest, or use `--wait` in the background.
- One player in depth: 2 or 3 weak bosses with `--top 10` tell more than all bosses with 3.
- Report data is cached with no expiry. A second run is almost free.
- `watch` costs about 2 points per poll (90 s default), so about 80 points per hour.
- Warcraft Logs web pages show a human check to automated browsers. Use the API only. Do not try to get around the check.

## How to judge
Read `docs/method.md` and the flavor's game notes (`waow flavors --notes <flavor>`) first. Short form: compare with top players and real kills, not guides. Give the easy fixes first.

**No assumptions.** Back every claim with numbers from the logs: the value, what it is compared with, and the kill. If the log cannot show something (a cause, an intent, a talent, a game rule), say so and name the data that would settle it. Check a surprising result against a second data source before you report it.

## Deaths
- Start with what comes back over the pulls, then the first death of a pull. Later deaths are often only the result of the first.
- Name the moment, the numbers and the health after each hit. Give the `watch` link of each death you talk about, so the user can see it.
- "Probably ready" is an estimate from the time between two uses in these pulls. Say so. Ask the player before you call it a mistake.
- "Within 40 yd" is distance only: line of sight is not in the log. A healer with an unfinished cast and no target can have been healing the player.
- A difference between the wipes and the kill, such as another tank on a boss, is not proof of a cause. Say what changed, and what else changed.

## Working files
The tool home has no fixed layout beyond what waow needs. Organize the rest to fit the analysis.

| Folder | What | Git |
|--------|------|-----|
| `reports/` | waow's default report output | ignored |
| `scratch/` | your working space. One folder per analysis thread, named to fit (for example `scratch/sonya-progression/`, `scratch/my-fury-rotation/`). Put reports there with `--out scratch/<thread>` (MCP: `out`), plus your own working notes. | ignored |
| `notes/` (or any name the user prefers) | conclusions worth keeping across sessions | tracked |

- Start a new scratch folder for a new question; reuse the folder when the user continues the same thread.
- Keep conclusions short and move them to the kept notes only when they still matter next week.
- Cite the log link in kept notes, not a report path: reports and scratch are local and can be deleted.
- If the tool home uses git, commit kept notes. Never commit `.env`, `cache/`, `reports/` or `scratch/`.
