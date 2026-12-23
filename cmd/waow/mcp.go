package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/gitspike/waow/internal/app"
	"github.com/gitspike/waow/internal/buildinfo"
	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/flavor"
	"github.com/gitspike/waow/internal/home"
)

// The MCP server gives any model (bring your own model) the same jobs as the CLI. Answers are
// short by default: key numbers and findings. Set full=true for the whole JSON result.

type flavorIn struct {
	Flavor string `json:"flavor,omitempty" jsonschema:"WoW flavor: retail, classic, fresh, sod or forever. Default: from the log link or profile.json"`
}

type compareIn struct {
	Character string  `json:"character" jsonschema:"character name, or a profile alias such as main"`
	Boss      string  `json:"boss" jsonschema:"boss name; part of the name is enough"`
	Kill      string  `json:"kill,omitempty" jsonschema:"latest (default), best, an index, or REPORTCODE:FIGHTID"`
	Top       int     `json:"top,omitempty" jsonschema:"how many top players to compare with (default 10)"`
	Spec      string  `json:"spec,omitempty" jsonschema:"override the spec (default: the spec of the kill)"`
	Metric    string  `json:"metric,omitempty" jsonschema:"dps (default) or hps"`
	Server    string  `json:"server,omitempty" jsonschema:"server slug (default from profile.json)"`
	Region    string  `json:"region,omitempty" jsonschema:"EU, US, KR, TW or CN (default from profile.json)"`
	Window    float64 `json:"window,omitempty" jsonschema:"prefer top kills within this share of the kill length (default 0.35)"`
	Full      bool    `json:"full,omitempty" jsonschema:"return the whole JSON result, not only the summary"`
	Out       string  `json:"out,omitempty" jsonschema:"write the report to this folder, or to this file if it ends in .md; for example a scratch folder of the current analysis (default: <tool home>/reports)"`
	flavorIn
}

type zoneIn struct {
	Character string `json:"character" jsonschema:"character name, or a profile alias such as main"`
	Zone      string `json:"zone" jsonschema:"raid name"`
	Top       int    `json:"top,omitempty" jsonschema:"how many top players to compare with (default 5)"`
	Metric    string `json:"metric,omitempty" jsonschema:"dps (default) or hps"`
	Out       string `json:"out,omitempty" jsonschema:"write the report to this folder, or to this file if it ends in .md; for example a scratch folder of the current analysis (default: <tool home>/reports)"`
	flavorIn
}

type rosterIn struct {
	Report  string   `json:"report" jsonschema:"Warcraft Logs report link or code"`
	Players []string `json:"players,omitempty" jsonschema:"only these raiders; part of the name is enough (default: all but tanks)"`
	Boss    string   `json:"boss,omitempty" jsonschema:"only this boss"`
	Worst   int      `json:"worst,omitempty" jsonschema:"bosses per player, lowest parse first (default 3)"`
	Top     int      `json:"top,omitempty" jsonschema:"how many top players to compare with (default 3)"`
	Run     bool     `json:"run,omitempty" jsonschema:"run the comparisons; without it you get the parses, the plan and its estimated points"`
	Reserve *float64 `json:"reserve,omitempty" jsonschema:"points to leave unused this hour (default 150)"`
	Out     string   `json:"out,omitempty" jsonschema:"write the reports to this folder (default: <tool home>/reports)"`
	flavorIn
}

type fightIn struct {
	Report    string `json:"report" jsonschema:"Warcraft Logs report link or code; fight=N in the link picks the pull"`
	Boss      string `json:"boss,omitempty" jsonschema:"boss name (optional if the link has fight=N)"`
	Pull      string `json:"pull,omitempty" jsonschema:"best (default), latest, or a fight ID"`
	Refs      int    `json:"refs,omitempty" jsonschema:"number of reference kills (default 5)"`
	RefMetric string `json:"ref_metric,omitempty" jsonschema:"execution (cleanest kills, default) or speed (fastest kills)"`
	Full      bool   `json:"full,omitempty" jsonschema:"return the whole JSON result, not only the summary"`
	Out       string `json:"out,omitempty" jsonschema:"write the report to this folder, or to this file if it ends in .md; for example a scratch folder of the current analysis (default: <tool home>/reports)"`
	flavorIn
}

type overviewIn struct {
	Character string `json:"character" jsonschema:"character name, or a profile alias such as main"`
	Metric    string `json:"metric,omitempty" jsonschema:"dps (default) or hps"`
	flavorIn
}

type notesIn struct {
	Flavor string `json:"flavor" jsonschema:"flavor key: retail, classic, fresh, sod or forever"`
}

func textResult(v any) (*mcp.CallToolResult, any, error) {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
}

func errResult(err error) (*mcp.CallToolResult, any, error) {
	r := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
	r.IsError = true
	return r, nil, nil
}

func plain(fs []string) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = strings.ReplaceAll(f, "**", "")
	}
	return out
}

func compareSummary(r *app.CompareResult) map[string]any {
	c, me := r.Comparison, r.Comparison.Me
	var fs []string
	for _, f := range c.Findings {
		fs = append(fs, f.Text)
	}
	pct := 0.0
	if c.Amount.Median != 0 {
		pct = 100 * me.Amount / c.Amount.Median
	}
	return map[string]any{
		"schema": r.Schema, "boss": me.Boss, "character": me.Name, "spec": r.Context.Spec, "class": r.Context.ClassName,
		"metric": r.Context.Metric, "amount": int(me.Amount), "top_median": int(c.Amount.Median), "percent_of_top": int(pct + 0.5),
		"parse": r.Context.Parse, "kill_length_s": int(me.Duration), "compared_with": fmt.Sprintf("%d top players: %s", c.N, r.Context.Selection),
		"findings": plain(fs), "report_file": r.Report,
	}
}

func mcpEnv(fl, link, character string) (*app.Env, error) {
	e, err := app.Setup(fl, link, character, data.RankingFilter{})
	if err != nil {
		return nil, err
	}
	return e, nil
}

func newMCPServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "waow", Version: buildinfo.Read(version).String()}, &mcp.ServerOptions{
		Instructions: "waow analyzes World of Warcraft raid logs from Warcraft Logs with the user's own API keys. " +
			"Make no assumptions: back every claim with numbers from the logs (the value, what it is compared with, and the kill). " +
			"If the log cannot show something, such as a cause, an intent, a talent or a game rule, say so and name the data that would settle it. " +
			"Check a surprising result against a second data source before you report it. " +
			"Judge players against top players of the same spec and pulls against real kills, not against guides. " +
			"For a wipe or a death, use waow_deaths and give the user the watch links of the moments you name. " +
			"Give the easy fixes first: deaths and avoidable damage, missed cooldowns, rotation, then consumables. " +
			"Read the flavor's game notes (waow_flavor_notes) before giving class advice. Mind the API budget (waow_points).",
	})

	mcp.AddTool(s, &mcp.Tool{Name: "waow_compare", Description: "Compare one character's boss kill with the top players of the same class and spec. Returns the biggest differences."},
		func(ctx context.Context, req *mcp.CallToolRequest, in compareIn) (*mcp.CallToolResult, any, error) {
			e, err := mcpEnv(in.Flavor, "", in.Character)
			if err != nil {
				return errResult(err)
			}
			e.Out = in.Out
			o := app.CompareOpts{Name: in.Character, Boss: in.Boss, Kill: in.Kill, Top: in.Top, Spec: in.Spec, Metric: in.Metric,
				Server: in.Server, Region: in.Region, Window: in.Window}
			if o.Kill == "" {
				o.Kill = "latest"
			}
			if o.Top == 0 {
				o.Top = 10
			}
			if o.Metric == "" {
				o.Metric = "dps"
			}
			if o.Window == 0 {
				o.Window = 0.35
			}
			r, err := e.Compare(o)
			if err != nil {
				return errResult(err)
			}
			if in.Full {
				return textResult(r)
			}
			return textResult(compareSummary(r))
		})

	mcp.AddTool(s, &mcp.Tool{Name: "waow_zone", Description: "Run waow_compare for every boss of a raid. Returns one summary per boss."},
		func(ctx context.Context, req *mcp.CallToolRequest, in zoneIn) (*mcp.CallToolResult, any, error) {
			e, err := mcpEnv(in.Flavor, "", in.Character)
			if err != nil {
				return errResult(err)
			}
			e.Out = in.Out
			o := app.CompareOpts{Name: in.Character, Kill: "latest", Top: in.Top, Metric: in.Metric, Window: 0.35}
			if o.Top == 0 {
				o.Top = 5
			}
			if o.Metric == "" {
				o.Metric = "dps"
			}
			r, err := e.Zone(o, in.Zone)
			if err != nil {
				return errResult(err)
			}
			var sums []map[string]any
			for _, x := range r.Results {
				sums = append(sums, compareSummary(x))
			}
			return textResult(map[string]any{"schema": r.Schema, "zone": r.Zone, "bosses": sums, "missing": r.Missing})
		})

	mcp.AddTool(s, &mcp.Tool{Name: "waow_roster", Description: "Start here to review a whole raid: parses of every raider on every kill of a report, and a plan of the comparisons worth running with estimated API points. Set run=true to run them inside the points budget; run it again after the hourly reset for the rest."},
		func(ctx context.Context, req *mcp.CallToolRequest, in rosterIn) (*mcp.CallToolResult, any, error) {
			e, err := mcpEnv(in.Flavor, in.Report, "")
			if err != nil {
				return errResult(err)
			}
			e.Out = in.Out
			o := app.RosterOpts{Report: in.Report, Players: in.Players, Boss: in.Boss, Worst: in.Worst, Run: in.Run, Reserve: 150,
				CompareOpts: app.CompareOpts{Top: in.Top, Window: 0.35}}
			if in.Reserve != nil {
				o.Reserve = *in.Reserve
			}
			if o.Worst == 0 {
				o.Worst = 3
			}
			if o.Top == 0 {
				o.Top = 3
			}
			r, err := e.Roster(o)
			if err != nil {
				return errResult(err)
			}
			out := map[string]any{"schema": r.Schema, "report": r.Code, "parses": app.RosterTable(r), "jobs_left": r.Left, "failed": r.Failed}
			if in.Run {
				var sums []map[string]any
				for _, x := range r.Results {
					sums = append(sums, compareSummary(x))
				}
				out["comparisons"] = sums
			} else {
				out["plan"], out["estimated_points"] = r.Plan, r.Estimated
			}
			return textResult(out)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "waow_fight", Description: "Why a raid does not kill a boss: every pull of the boss in a report, and one pull benchmarked against other raids' kills."},
		func(ctx context.Context, req *mcp.CallToolRequest, in fightIn) (*mcp.CallToolResult, any, error) {
			e, err := mcpEnv(in.Flavor, in.Report, "")
			if err != nil {
				return errResult(err)
			}
			e.Out = in.Out
			o := app.FightOpts{Report: in.Report, Boss: in.Boss, Pull: in.Pull, Refs: in.Refs, RefMetric: in.RefMetric}
			if o.Refs == 0 {
				o.Refs = 5
			}
			if o.RefMetric == "" {
				o.RefMetric = "execution"
			}
			r, err := e.Fight(o)
			if err != nil {
				return errResult(err)
			}
			if in.Full {
				return textResult(r)
			}
			var fs []string
			for _, f := range r.Findings {
				fs = append(fs, f.Text)
			}
			var night []string
			for _, n := range r.Night {
				st := "kill"
				if !n.Kill && n.BossPct != nil {
					st = fmt.Sprintf("wipe at %.0f%%", *n.BossPct)
				} else if !n.Kill {
					st = "wipe"
				}
				night = append(night, fmt.Sprintf("pull %d (fight %d): %s, %.0f s, %d deaths", n.N, n.FightID, st, n.Duration, len(n.Deaths)))
			}
			return textResult(map[string]any{"schema": r.Schema, "boss": r.Encounter.Name, "report": r.Code,
				"analysed_pull": r.Pull.FightID, "pick": r.PickLabel, "reference_kills": r.Kills.N,
				"night": night, "findings": plain(fs), "report_file": r.Report})
		})

	mcp.AddTool(s, &mcp.Tool{Name: "waow_overview", Description: "A character's ranked kills and parses per boss, for all raids."},
		func(ctx context.Context, req *mcp.CallToolRequest, in overviewIn) (*mcp.CallToolResult, any, error) {
			e, err := mcpEnv(in.Flavor, "", in.Character)
			if err != nil {
				return errResult(err)
			}
			m := in.Metric
			if m == "" {
				m = "dps"
			}
			r, err := e.Overview(in.Character, "", "", m)
			if err != nil {
				return errResult(err)
			}
			return textResult(r)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "waow_points", Description: "Warcraft Logs API points used and left this hour. Check before a large run."},
		func(ctx context.Context, req *mcp.CallToolRequest, in flavorIn) (*mcp.CallToolResult, any, error) {
			e, err := mcpEnv(in.Flavor, "", "")
			if err != nil {
				return errResult(err)
			}
			p, err := e.Points()
			if err != nil {
				return errResult(err)
			}
			return textResult(p)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "waow_flavors", Description: "List the WoW flavors (game versions) waow knows, with their Warcraft Logs sites."},
		func(ctx context.Context, req *mcp.CallToolRequest, in struct{}) (*mcp.CallToolResult, any, error) {
			all, err := flavor.All(home.Find().Flavors)
			if err != nil {
				return errResult(err)
			}
			return textResult(app.FlavorList(all))
		})

	mcp.AddTool(s, &mcp.Tool{Name: "waow_flavor_notes", Description: "Game notes of one flavor: class changes and other facts that change how to read a log. Read before giving class advice."},
		func(ctx context.Context, req *mcp.CallToolRequest, in notesIn) (*mcp.CallToolResult, any, error) {
			all, err := flavor.All(home.Find().Flavors)
			if err != nil {
				return errResult(err)
			}
			f, err := flavor.Get(all, in.Flavor)
			if err != nil {
				return errResult(err)
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: f.Notes}}}, nil, nil
		})

	addReplayTools(s, replayPort)
	return s
}

func mcpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run an MCP server on stdin/stdout, so any model or agent can use waow",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			log.SetOutput(io.Discard)
			return newMCPServer().Run(context.Background(), &mcp.StdioTransport{})
		},
	}
}
