package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gitspike/waow/internal/app"
)

type deathsIn struct {
	Report string `json:"report" jsonschema:"Warcraft Logs report link, report code, or CODE:FIGHTID"`
	Boss   string `json:"boss,omitempty" jsonschema:"boss name; part of the name is enough (optional if the link has fight=N)"`
	Player string `json:"player,omitempty" jsonschema:"only the deaths of this player; part of the name is enough"`
	All    bool   `json:"all,omitempty" jsonschema:"also give the deaths after the first four of a pull; a lost pull kills everybody, so they say little"`
	flavorIn
}

type replayIn struct {
	Report string `json:"report" jsonschema:"Warcraft Logs report link with fight=N, or CODE:FIGHTID"`
	Second int    `json:"second,omitempty" jsonschema:"start the replay at this second of the pull"`
	Player string `json:"player,omitempty" jsonschema:"select this player: the page shows the log of damage, healing and defensives; part of the name is enough"`
	flavorIn
}

const linkNote = "Links open on the user's computer, while this chat or `waow replay` runs."

func clock(ms int64) string { return fmt.Sprintf("%d:%02d", ms/60000, ms/1000%60) }

func has(name, part string) bool {
	return strings.Contains(strings.ToLower(name), strings.ToLower(part))
}

func replayLink(base, code string, fight int, second int64, unit int) string {
	s := fmt.Sprintf("%s/replay/%s/%d#t=%d", base, code, fight, max(0, second))
	if unit >= 0 {
		s += fmt.Sprintf("&u=%d", unit)
	}
	return s
}

func deathsSummary(r *app.DeathsResult, base string, in deathsIn) map[string]any {
	pulls, deaths, left := []string{}, []map[string]any{}, 0
	for _, p := range r.Pulls {
		end := "kill"
		if !p.Kill {
			end = "wipe"
			if p.BossPct != nil {
				end = fmt.Sprintf("wipe at %.0f%%", *p.BossPct)
			}
		}
		var tanks []string
		for _, t := range p.Tanks {
			tanks = append(tanks, fmt.Sprintf("%s on %s (%d%% of swings)", t.Boss, t.Player, t.Pct))
		}
		pulls = append(pulls, fmt.Sprintf("fight %d: %s, %s, %d deaths; %s", p.FightID, clock(p.Duration), end, p.Deaths, strings.Join(tanks, ", ")))
	}
	for _, d := range r.Deaths {
		if in.Player != "" && !has(d.Name, in.Player) {
			continue
		}
		if d.Late && !in.All {
			left++
			continue
		}
		deaths = append(deaths, map[string]any{"fight": d.FightID, "time": clock(d.T), "order": d.Order, "player": d.Name, "role": d.Role,
			"killed_by": strings.TrimSpace(d.Ability + " / " + d.Killer), "type": d.Verdict, "facts": d.Facts,
			"watch": replayLink(base, r.Code, d.FightID, d.T/1000-10, d.Unit)})
	}
	return map[string]any{"schema": r.Schema, "boss": r.Boss, "report": r.Code, "patterns": r.Patterns, "pulls": pulls, "deaths": deaths,
		"late_deaths_left_out": left, "review_page": base + "/deaths/" + r.Code + "?boss=" + url.QueryEscape(r.Boss), "link_note": linkNote}
}

func addReplayTools(s *mcp.Server, port int) {
	page := &replayPage{port: port, open: func(link string) (*app.Env, error) { return mcpEnv("", link, "") }}

	mcp.AddTool(s, &mcp.Tool{Name: "waow_deaths", Description: "Why players died, over all pulls of a boss in a report: what comes back in the pulls, who tanked each boss, and for each death the hits, healers, defensives and cooldowns, with a link that plays the moment. Use it for \"why did we wipe?\" and \"why did I die?\". About 6 API points for each pull that is not saved yet."},
		func(ctx context.Context, req *mcp.CallToolRequest, in deathsIn) (*mcp.CallToolResult, any, error) {
			code, fight, err := app.ParseKill(in.Report)
			if err != nil {
				return errResult(err)
			}
			e, err := mcpEnv(in.Flavor, in.Report, "")
			if err != nil {
				return errResult(err)
			}
			r, err := e.Deaths(code, fight, in.Boss)
			if err != nil {
				return errResult(err)
			}
			base, err := page.url("/deaths/" + r.Code + "?boss=" + url.QueryEscape(r.Boss))
			if err != nil {
				return errResult(err)
			}
			return textResult(deathsSummary(r, base, in))
		})

	mcp.AddTool(s, &mcp.Tool{Name: "waow_replay", Description: "Show a pull to the user as a map that plays: positions, spells, adds, who each enemy hits, and a log per player. Returns a link, and the moments of the pull (deaths, waves of adds, interrupts, tank swaps, adds on players who are not tanks). About 6 API points if the pull is not saved yet."},
		func(ctx context.Context, req *mcp.CallToolRequest, in replayIn) (*mcp.CallToolResult, any, error) {
			code, fight, err := app.ParseKill(in.Report)
			if err != nil {
				return errResult(err)
			}
			e, err := mcpEnv(in.Flavor, in.Report, "")
			if err != nil {
				return errResult(err)
			}
			r, err := e.ReplayModel(code, fight)
			if err != nil {
				return errResult(err)
			}
			unit := -1
			for i, u := range r.Units {
				if in.Player != "" && u.Kind == "player" && has(u.Name, in.Player) {
					unit = i
					break
				}
			}
			if in.Player != "" && unit < 0 {
				return errResult(fmt.Errorf("no player %q in fight %d", in.Player, r.FightID))
			}
			base, err := page.url(fmt.Sprintf("/replay/%s/%d", r.Code, r.FightID))
			if err != nil {
				return errResult(err)
			}
			moments := []string{}
			for _, m := range r.Moments {
				moments = append(moments, clock(m.T)+" "+m.Kind+": "+m.Text)
			}
			return textResult(map[string]any{"schema": "waow.replay/1", "boss": r.Boss, "fight": r.FightID, "length": clock(r.Duration), "kill": r.Kill,
				"watch": replayLink(base, r.Code, r.FightID, int64(in.Second), unit), "moments": moments, "link_note": linkNote})
		})
}
