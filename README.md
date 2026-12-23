# waow: World of Warcraft raid log analyzer

`waow` reads raid logs from [Warcraft Logs](https://www.warcraftlogs.com) and tells you what to fix.

- **compare**: your boss kill against the top players of your class and spec.
- **roster**: the parses of every raider on every kill, and a comparison of the weakest ones inside your points budget.
- **fight**: why your raid does not kill a boss: every pull, benchmarked against other raids' kills.
- **watch**: a live coach. Short feedback after each pull of a live log.

It works for every WoW flavor on Warcraft Logs: retail, Classic progression, Fresh, Season of Discovery and WoW: Forever.

## Philosophy: bring your own keys, bring your own model
- **Your keys.** You make your own free Warcraft Logs API client. There is no server and no shared account. Your API budget is yours.
- **Your model.** `waow` never calls a language model. It computes findings with fixed rules and prints Markdown and JSON. Any agent or model can run it: Claude Code, Codex, Gemini CLI, or a local model through MCP (`waow mcp`).
- **Your data.** Credentials, cache, reports and notes live in your own folder (the tool home), not in this repo.

## Install
One binary, no runtime. Download the zip for your system from the releases page, or build it:
```sh
go install github.com/gitspike/waow/cmd/waow@latest
# or, from a clone:
go build -o waow ./cmd/waow
```
`waow --version` (or `waow version`) prints the version and asks GitHub whether a newer one exists. Only the build's commit hash is sent to api.github.com. Skip the check with `waow version --no-check` or `WAOW_NO_UPDATE_CHECK=1`.

## Setup
1. Make a Warcraft Logs API client at https://www.warcraftlogs.com/api/clients/ (redirect URL `http://localhost`, not public).
2. For WoW: Forever only: opt the client in at https://forever.warcraftlogs.com/profile.
3. Make a tool home and fill it in:
   ```sh
   waow init ~/waow --git
   ```
   - `~/waow/.env`: `WCL_CLIENT_ID=` and `WCL_CLIENT_SECRET=`. Keep them private.
   - `~/waow/profile.json`: your flavor, region, server and characters. Use the key `main` for your main character.
   - Everything else in the tool home is yours to organize. `init` gitignores `.env`, `cache/`, `reports/` and `scratch/`, so only what you choose to keep (for example notes) goes into git.
4. Run commands from the tool home, or set `WAOW_HOME=~/waow`.

## Commands
```sh
waow compare main --boss Bandalar                 # latest kill vs top 10 of your spec
waow compare main --boss Bandalar --kill best --top 15
waow compare "Some Healer" --boss Chillhowl --metric hps
waow zone    main --zone "Barrow Deeps" --top 5   # every boss of a raid
waow roster  "<log link>"                         # all raiders: parses and a plan with its points
waow roster  "<log link>" --worst 3 --run         # run the plan, leave 150 points
waow roster  "<log link>" --player Ann,Bob --worst 0 --run --wait
waow overview main                                # parses per boss
waow fight   "https://www.warcraftlogs.com/reports/CODE?fight=43"
waow fight   CODE --boss Sonya --pull best --refs 5 --ref-metric speed
waow watch   "<live log link>" --player main      # live coach
waow replay                                       # prototype: local page to fetch and play pulls on a map
waow replay  CODE:43                              # one pull as an HTML file that plays anywhere
waow replay  CODE:43 --with top2                  # next to the second fastest kill, on one timeline
waow deaths  CODE --boss Sonya                    # prototype: why players died, over all pulls
waow points                                       # API budget left this hour
waow flavors                                      # known flavors and their sites
waow flavors --notes forever                      # game notes of one flavor
waow mcp                                          # MCP server for any model
```
Add `--json` to any analysis command for the result as JSON (schema name in the `schema` field, for example `waow.compare/1`). Add `--out <folder>` (or `--out <file>.md`) to write the report somewhere other than `<tool home>/reports/`, for example a scratch folder for one analysis.

The flavor comes from the log link, else `--flavor`, else the character or the default in `profile.json`. Narrow rankings with `--difficulty`, `--size` and `--partition` (for example retail Mythic, or a Classic phase).

## Use with a model
- **MCP:** add `waow mcp` as a stdio MCP server in your agent. Tools: `waow_compare`, `waow_zone`, `waow_roster`, `waow_fight`, `waow_overview`, `waow_points`, `waow_flavors`, `waow_flavor_notes`. Set `WAOW_HOME` in the server environment.
- **Shell agents:** `skills/wow-coach/SKILL.md` tells an agent how to run `waow` and explain the results.
- **Method:** `docs/method.md`.

## Flavor packs
`flavors/<flavor>/flavor.json` holds what the API does not give: the site, ranking defaults and buff words. `notes.md` holds game facts that change how to read a log. Add or change a pack in `<tool home>/flavors/<flavor>/` without rebuilding.

## Costs and limits
- Warcraft Logs gives each API client a budget of points per hour (1,000 on the clients we tested). Check with `waow points`.
- Cost is about 1 point per data table. One top player costs about 5–6 points, one raider of your log 2, plus about 5–7 once per fight. So a fresh `compare` costs about 25 points with 3 top players and 60–70 with 10. A fresh `fight` with 5 kills costs about 100. `watch` costs about 2 points per poll.
- `compare`, `zone` and `roster` use the same top players for 3 weeks, so later runs read them from the cache. `--new-refs` picks them again.
- Damage taken and deaths of the top players are not read by default. `--full-refs` reads them for about 3 more points per top player.
- `roster` first reads all parses: about 60 points for 13 kills, kept for a day.
- Reports are cached with no expiry, so a second run is almost free. Rankings expire after 2–6 hours.
- Use the API only. Do not scrape the Warcraft Logs web pages.

## Develop
```sh
go test ./...
go vet ./...
```
Layout: `cmd/waow` (CLI, MCP), `internal/wcl` (API client, cache), `internal/data` (queries), `internal/analysis` (profiles, findings, fight, watch), `internal/render` (Markdown), `internal/app` (jobs shared by CLI and MCP), `internal/home`, `internal/flavor`, `flavors/`.

## About this project
- **Built with AI.** Most of the code and docs were written with an AI coding assistant (Claude Code), under human direction and review. Treat it like any other code you did not write: read it before you rely on it.
- **A hobby project.** It is worked on in spare time, when there is time. There is no guarantee of support, fixes, releases or answers to issues.
- **Contributions.** Pull requests and issues are welcome, but they may not be reviewed or merged.
- **Forks welcome.** The license is MIT. Fork it, change it and make it your own.

## License
MIT. See `LICENSE`. The binary contains code from other projects; their licenses are in `THIRD_PARTY_NOTICES.md` (regenerate with `scripts/notices.sh` after a dependency change).

waow is not made by or affiliated with Warcraft Logs or Blizzard Entertainment. World of Warcraft is a trademark of Blizzard Entertainment.
