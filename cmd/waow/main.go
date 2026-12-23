// Command waow analyzes World of Warcraft raid logs from Warcraft Logs.
//
// Bring your own keys: each user makes their own Warcraft Logs API client.
// Bring your own model: waow never calls a language model. It prints findings and JSON that
// any agent or model can read (see `waow mcp` for an MCP server).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/app"
	"github.com/gitspike/waow/internal/buildinfo"
	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/flavor"
	"github.com/gitspike/waow/internal/home"
)

// version can be set with -ldflags "-X main.version=..."; otherwise it is read from the
// build info Go records in the binary (internal/buildinfo).
var version = "dev"

func versionCmd() *cobra.Command {
	var noCheck bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the version and check GitHub for a newer one",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			printVersion(noCheck || os.Getenv("WAOW_NO_UPDATE_CHECK") != "")
		},
	}
	cmd.Flags().BoolVar(&noCheck, "no-check", false, "do not ask GitHub for a newer version")
	return cmd
}

func printVersion(noCheck bool) {
	in := buildinfo.Read(version)
	fmt.Printf("waow %s\n", in)
	if noCheck {
		return
	}
	fmt.Println(buildinfo.Check(context.Background(), in, "main").Message(in, "main"))
}

type common struct {
	flavor     string
	json       bool
	difficulty int
	size       int
	partition  int
	out        string
}

func (c *common) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&c.flavor, "flavor", "", "WoW flavor: retail, classic, fresh, sod, forever (default: from the log link or profile.json)")
	cmd.Flags().BoolVar(&c.json, "json", false, "print the result as JSON (for agents and scripts)")
	cmd.Flags().IntVar(&c.difficulty, "difficulty", 0, "rankings: raid difficulty ID (for example retail Mythic = 5)")
	cmd.Flags().IntVar(&c.size, "size", 0, "rankings: raid size (for example 10 or 25)")
	cmd.Flags().IntVar(&c.partition, "partition", 0, "rankings: partition (phase) ID")
	cmd.Flags().StringVar(&c.out, "out", "", "write the report to this folder, or to this file if it ends in .md (default: <tool home>/reports)")
}

func (c *common) filter() data.RankingFilter {
	var f data.RankingFilter
	if c.difficulty != 0 {
		f.Difficulty = &c.difficulty
	}
	if c.size != 0 {
		f.Size = &c.size
	}
	if c.partition != 0 {
		f.Partition = &c.partition
	}
	return f
}

func (c *common) env(link, character string) (*app.Env, error) {
	e, err := app.Setup(c.flavor, link, character, c.filter())
	if err != nil {
		return nil, err
	}
	e.Log = func(format string, a ...any) { fmt.Fprintf(os.Stderr, format, a...) }
	e.Out = c.out
	return e, nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func footer(e *app.Env, jsonMode bool) {
	p, err := e.Points()
	if err != nil {
		return
	}
	out := os.Stdout
	if jsonMode {
		out = os.Stderr
	}
	fmt.Fprintf(out, "\nAPI: %d uncached calls · %.0f/%.0f points used this hour\n", e.C.NetworkCalls, p.PointsSpentThisHour, p.LimitPerHour)
}

func printSummary(r *app.CompareResult) {
	res, me := r.Comparison, r.Comparison.Me
	fmt.Printf("\n== %s: %.0f %s (parse %d) vs top median %.0f → %.0f%%  [%d top players: %s]\n", me.Boss, me.Amount,
		strings.ToUpper(r.Context.Metric), r.Context.Parse, res.Amount.Median, 100*me.Amount/res.Amount.Median, res.N, r.Context.Selection)
	for i, f := range res.Findings {
		if i >= 6 {
			break
		}
		fmt.Printf("  %d. %s\n", i+1, f.Plain())
	}
	fmt.Printf("  report: %s\n", r.Report)
}

func charCmd(use, short string, needBoss, needZone bool) *cobra.Command {
	var c common
	var o app.CompareOpts
	var zone string
	cmd := &cobra.Command{
		Use:   use + " <character or alias>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Name = args[0]
			e, err := c.env("", o.Name)
			if err != nil {
				return err
			}
			switch {
			case use == "overview":
				r, err := e.Overview(o.Name, o.Server, o.Region, o.Metric)
				if err != nil {
					return err
				}
				if c.json {
					printJSON(r)
				} else {
					printOverview(r)
				}
			case needBoss:
				r, err := e.Compare(o)
				if err != nil {
					return err
				}
				if c.json {
					printJSON(r)
				} else {
					printSummary(r)
				}
			case needZone:
				r, err := e.Zone(o, zone)
				if err != nil {
					return err
				}
				if c.json {
					printJSON(r)
				} else {
					for _, m := range r.Missing {
						fmt.Printf("  %s\n", m)
					}
					for _, x := range r.Results {
						printSummary(x)
					}
				}
			}
			footer(e, c.json)
			return nil
		},
	}
	c.add(cmd)
	f := cmd.Flags()
	f.StringVar(&o.Server, "server", "", "server slug (default from profile.json)")
	f.StringVar(&o.Region, "region", "", "EU / US / KR / TW / CN (default from profile.json)")
	f.StringVar(&o.Metric, "metric", "dps", "dps or hps")
	if needBoss || needZone {
		f.StringVar(&o.Kill, "kill", "latest", "latest | best | index | REPORTCODE:FIGHTID")
		f.IntVar(&o.Top, "top", 10, "how many top players to compare with")
		f.Float64Var(&o.Window, "window", 0.35, "prefer top kills within this share of your kill length (0 = off)")
		f.StringVar(&o.Spec, "spec", "", "override spec name (default: spec of your kill)")
		addRefFlags(cmd, &o)
	}
	if needBoss {
		f.StringVar(&o.Boss, "boss", "", "boss name (part of the name is enough)")
		cmd.MarkFlagRequired("boss")
	}
	if needZone {
		f.StringVar(&zone, "zone", "", "raid name")
		cmd.MarkFlagRequired("zone")
	}
	return cmd
}

func addRefFlags(cmd *cobra.Command, o *app.CompareOpts) {
	cmd.Flags().BoolVar(&o.FullRefs, "full-refs", false, "also read damage taken and deaths of the top players (more points)")
	cmd.Flags().BoolVar(&o.NewRefs, "new-refs", false, "pick the top players again; by default the same kills are used for 3 weeks")
}

func rosterCmd() *cobra.Command {
	var c common
	var o app.RosterOpts
	cmd := &cobra.Command{
		Use:   "roster <report link or code>",
		Short: "Parses of every raider on every kill, and compare for the worst ones inside the points budget",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Report = args[0]
			e, err := c.env(o.Report, "")
			if err != nil {
				return err
			}
			r, err := e.Roster(o)
			if r == nil {
				return err
			}
			if c.json {
				printJSON(r)
			} else {
				printRoster(r, o)
			}
			footer(e, c.json)
			return err
		},
	}
	c.add(cmd)
	f := cmd.Flags()
	f.StringSliceVar(&o.Players, "player", nil, "only these raiders, comma separated; part of the name is enough (default: all but tanks)")
	f.StringVar(&o.Boss, "boss", "", "only this boss")
	f.IntVar(&o.Worst, "worst", 3, "bosses per player, lowest parse first (0 = all kills)")
	f.IntVar(&o.Top, "top", 3, "how many top players to compare with")
	f.Float64Var(&o.Window, "window", 0.35, "prefer top kills within this share of the kill length (0 = off)")
	f.BoolVar(&o.Run, "run", false, "run the comparisons (default: show the plan and its points)")
	f.Float64Var(&o.Reserve, "reserve", 150, "points to leave for follow-up questions each hour")
	f.BoolVar(&o.Wait, "wait", false, "with --run: wait for the hourly reset when the budget is used")
	addRefFlags(cmd, &o.CompareOpts)
	return cmd
}

func printRoster(r *app.RosterResult, o app.RosterOpts) {
	fmt.Printf("Parses per kill, lowest average first (T = tank; healers by HPS)\n\n%s", app.RosterTable(r))
	if !o.Run {
		fmt.Printf("\nPlan: %d comparisons, about %.0f points. Players of one spec are together: they share the top players.\n", len(r.Plan), r.Estimated)
		for _, j := range r.Plan {
			p := "-"
			if j.Percent != nil {
				p = fmt.Sprintf("%.0f", *j.Percent)
			}
			fmt.Printf("  %-22s %-14s %-28s parse %3s  ~%.0f points\n", j.Player, j.Spec, j.Boss, p, j.Points)
		}
		fmt.Println("Add --run to run it.")
		return
	}
	for _, x := range r.Results {
		fmt.Printf("\n%s", x.Comparison.Me.Name)
		printSummary(x)
	}
	for _, f := range r.Failed {
		fmt.Printf("  failed: %s\n", f)
	}
	if r.Left > 0 {
		fmt.Printf("\n%d comparisons left. Run the same command after the reset: finished ones come from the cache.\n", r.Left)
	}
}

func printOverview(r app.OverviewResult) {
	c := r.Character
	var gs []string
	for _, g := range c.Guilds {
		gs = append(gs, g.Name)
	}
	guilds := strings.Join(gs, ", ")
	if guilds == "" {
		guilds = "no guild"
	}
	fmt.Printf("%s · level %d %s · %s · %s/%s · %s\n", c.Name, c.Level, c.ClassName, c.Faction.Name, c.Server.Region.Slug, c.Server.Name, guilds)
	pf := func(p *float64) string {
		if p == nil {
			return "    -"
		}
		return fmt.Sprintf("%5.1f", *p)
	}
	for _, z := range r.Zones {
		if z.BestPerformanceAverage != nil && *z.BestPerformanceAverage != 0 {
			fmt.Printf("\n%s: best-parse average %.1f\n", z.Zone, *z.BestPerformanceAverage)
		} else {
			fmt.Printf("\n%s\n", z.Zone)
		}
		for _, b := range z.Bosses {
			name := b.Boss
			if len([]rune(name)) > 30 {
				name = string([]rune(name)[:30])
			}
			fmt.Printf("  %-30s kills %d  best %s  median %s  best %s %.0f  (%s)\n", name, b.Kills, pf(b.BestPercent),
				pf(b.MedianPercent), strings.ToUpper(r.Metric), b.BestAmount, b.Spec)
		}
	}
}

func fightCmd() *cobra.Command {
	var c common
	var o app.FightOpts
	cmd := &cobra.Command{
		Use:   "fight <report link or code>",
		Short: "Why no kill: every pull of a boss in a report, benchmarked against other raids' kills",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Report = args[0]
			e, err := c.env(o.Report, "")
			if err != nil {
				return err
			}
			r, err := e.Fight(o)
			if err != nil {
				return err
			}
			if c.json {
				printJSON(r)
			} else {
				fmt.Printf("\n== %s · %d pulls · analysed fight %d (%s) vs %d kills\n", r.Encounter.Name, len(r.Night), r.Pull.FightID, r.PickLabel, r.Kills.N)
				for i, f := range r.Findings {
					fmt.Printf("  %d. %s\n", i+1, f.Plain())
				}
				fmt.Printf("  report: %s\n", r.Report)
			}
			footer(e, c.json)
			return nil
		},
	}
	c.add(cmd)
	f := cmd.Flags()
	f.StringVar(&o.Boss, "boss", "", "boss name (optional if the link has fight=N)")
	f.StringVar(&o.Pull, "pull", "", "best (default) | latest | FIGHTID")
	f.IntVar(&o.Refs, "refs", 5, "number of reference kills")
	f.StringVar(&o.RefMetric, "ref-metric", "execution", "which kills to benchmark against: cleanest (execution) or fastest (speed)")
	return cmd
}

func replayCmd() *cobra.Command {
	var c common
	var fight, port int
	var noOpen, refresh bool
	var with string
	cmd := &cobra.Command{
		Use:   "replay [report link, code or CODE:FIGHTID]",
		Short: "Prototype: play a pull on a map. Without a link: a local page with saved pulls and a box to fetch more",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return serveReplays(&c, port, noOpen)
			}
			code, id, err := app.ParseKill(args[0])
			if err != nil {
				return err
			}
			if fight == 0 {
				fight = id
			}
			h := home.Find()
			f, err := app.SavedReplay(h, code, fight)
			if err != nil {
				return err
			}
			var e *app.Env
			if f == nil || refresh {
				if e, err = c.env(args[0], ""); err != nil {
					return err
				}
				if f, err = e.FetchReplay(code, fight, refresh); err != nil {
					return err
				}
			}
			open := func(link string) (*app.Env, error) { return c.env(link, "") }
			if with != "" {
				return compareReplays(h, open, c.out, f, with)
			}
			r, err := app.WriteReplay(h, open, c.out, f)
			if err != nil {
				return err
			}
			if c.json {
				printJSON(r)
			} else {
				fmt.Printf("\n== %s · fight %d · %.0f s\n", r.Boss, r.FightID, r.Duration)
				for _, m := range r.Moments {
					fmt.Printf("  %d:%02d  %-5s  %s\n", m.T/60000, m.T/1000%60, m.Kind, m.Text)
				}
				fmt.Printf("  replay: %s\n", r.File)
			}
			if e != nil {
				footer(e, c.json)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&c.flavor, "flavor", "", "WoW flavor: retail, classic, fresh, sod, forever (default: from the log link or profile.json)")
	f.BoolVar(&c.json, "json", false, "print the moments and the file path as JSON")
	f.StringVar(&c.out, "out", "", "write to this folder, or to this file if it ends in .html (default: <tool home>/reports)")
	f.IntVar(&fight, "fight", 0, "fight ID (default: from the link)")
	f.StringVar(&with, "with", "", "put a second pull next to it: a link, CODE:FIGHTID, or top, top2, ... for a ranked kill (by speed)")
	f.BoolVar(&refresh, "refresh", false, "read the pull from Warcraft Logs again, also if it is saved")
	f.IntVar(&port, "port", replayPort, "port of the local page")
	f.BoolVar(&noOpen, "no-open", false, "do not open the local page in the browser")
	return cmd
}

// compareReplays writes a page with two pulls side by side.
func compareReplays(h *home.Home, open func(link string) (*app.Env, error), out string, f *data.ReplayFile, with string) error {
	site := "https://" + f.Meta.Host + "/reports/"
	var code string
	var fight int
	if rank, ok := app.ParseWith(with); ok {
		e, err := open(site + f.Meta.Code)
		if err != nil {
			return err
		}
		kills, err := e.TopKills(f.Meta.Fight.EncounterID, rank)
		if err != nil {
			return err
		}
		if len(kills) < rank {
			return fmt.Errorf("%s has only %d ranked kills", f.Meta.Fight.Name, len(kills))
		}
		code, fight = kills[rank-1].Report.Code, kills[rank-1].Report.FightID
	} else {
		var err error
		if code, fight, err = app.ParseKill(with); err != nil {
			return err
		}
	}
	g, err := app.SavedReplay(h, code, fight)
	if err != nil {
		return err
	}
	if g == nil {
		e, err := open(site + code)
		if err != nil {
			return err
		}
		if g, err = e.FetchReplay(code, fight, false); err != nil {
			return err
		}
	}
	p, s, err := app.WriteCompare(h, open, out, [2]*data.ReplayFile{f, g})
	if err != nil {
		return err
	}
	for _, x := range s {
		fmt.Printf("  %s:%d  %d:%02d  %d/%d/%d  bosses %.1fk/s  adds %.1fk/s  %d adds  %d deaths\n", x.Code, x.FightID, x.Duration/60000, x.Duration/1000%60,
			x.Tanks, x.Healers, x.DPS, x.BossDmg/1000, x.AddDmg/1000, x.Adds, x.Deaths)
	}
	fmt.Printf("  side by side: %s\n", p)
	return nil
}

// serveReplays runs the local page until Ctrl+C. It listens on this computer only.
func serveReplays(c *common, port int, noOpen bool) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return fmt.Errorf("%w (is the page already open? Or give another --port)", err)
	}
	url := "http://" + ln.Addr().String()
	fmt.Printf("Replays: %s\n  saved pulls: %s\n  Ctrl+C to stop\n", url, home.Find().Replays)
	if !noOpen {
		openBrowser(url)
	}
	return newReplayServer(func(link string) (*app.Env, error) { return c.env(link, "") }).Serve(ln)
}

func openBrowser(url string) {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	}
	_ = exec.Command(name, args...).Start()
}

func deathsCmd() *cobra.Command {
	var c common
	var boss string
	var all bool
	cmd := &cobra.Command{
		Use:   "deaths <report link, code or CODE:FIGHTID>",
		Short: "Prototype: why players died, over all pulls of a boss, and what comes back",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			code, fight, err := app.ParseKill(args[0])
			if err != nil {
				return err
			}
			e, err := c.env(args[0], "")
			if err != nil {
				return err
			}
			r, err := e.Deaths(code, fight, boss)
			if err != nil {
				return err
			}
			if c.json {
				printJSON(r)
				footer(e, true)
				return nil
			}
			fmt.Printf("\n== %s · %d pulls · %d deaths\n", r.Boss, len(r.Pulls), len(r.Deaths))
			for _, p := range r.Patterns {
				fmt.Printf("  - %s\n", p)
			}
			for _, d := range r.Deaths {
				if d.Late && !all {
					continue
				}
				fmt.Printf("\nFight %d, %d:%02d: %s (%s), %s by %s [%s]\n", d.FightID, d.T/60000, d.T/1000%60, d.Name, d.Role, d.Ability, d.Killer, d.Verdict)
				for _, f := range d.Facts {
					fmt.Printf("    %s\n", f)
				}
			}
			fmt.Println("\nRun `waow replay` to see this as a page with links to each moment.")
			footer(e, false)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&c.flavor, "flavor", "", "WoW flavor: retail, classic, fresh, sod, forever (default: from the log link or profile.json)")
	f.BoolVar(&c.json, "json", false, "print as JSON")
	f.StringVar(&boss, "boss", "", "boss name, or part of it (default: the boss of the fight in the link)")
	f.BoolVar(&all, "all", false, "also show the deaths after the first four of a pull")
	return cmd
}

func watchCmd() *cobra.Command {
	var c common
	var player, spec string
	var interval, top, maxPolls int
	var idle float64
	cmd := &cobra.Command{
		Use:   "watch <live report link or code>",
		Short: "Live coach: short feedback for one player after each finished pull of a live log",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			e, err := c.env(args[0], player)
			if err != nil {
				return err
			}
			name, ch := e.Home.Character(player)
			if spec == "" {
				spec = ch.Spec
			}
			if spec == "" {
				return fmt.Errorf("give --spec, or set a spec for '%s' in %s", player, e.Home.ProfileFile)
			}
			code, _ := data.ParseReport(args[0])
			co := &analysis.Coach{C: e.C, Code: code, Player: name, Spec: spec, Top: top, Words: e.Words(), Rankings: e.Filter}
			analysis.Watch(co, analysis.WatchOpts{Interval: time.Duration(interval) * time.Second,
				IdleStop: time.Duration(idle * float64(time.Minute)), MaxPolls: maxPolls, LatestFirst: true}, os.Stdout)
			return nil
		},
	}
	c.add(cmd)
	f := cmd.Flags()
	f.StringVar(&player, "player", "main", "character name or profile alias")
	f.StringVar(&spec, "spec", "", "spec name as on Warcraft Logs, e.g. Fury (default: from profile.json)")
	f.IntVar(&interval, "interval", 90, "seconds between polls (about 2 points each)")
	f.IntVar(&top, "top", 5, "top players to compare with")
	f.Float64Var(&idle, "idle-stop", 30, "stop after this many minutes without a new pull")
	f.IntVar(&maxPolls, "max-polls", 0, "stop after N polls (0 = no limit)")
	return cmd
}

func pointsCmd() *cobra.Command {
	var c common
	cmd := &cobra.Command{
		Use:   "points",
		Short: "API points used and left this hour",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			e, err := c.env("", "")
			if err != nil {
				return err
			}
			p, err := e.Points()
			if err != nil {
				return err
			}
			if c.json {
				return printJSON(p)
			}
			fmt.Printf("%s: %.0f/%.0f points used this hour, reset in %.0f s\n", p.Host, p.PointsSpentThisHour, p.LimitPerHour, p.PointsResetIn)
			return nil
		},
	}
	c.add(cmd)
	return cmd
}

func initCmd() *cobra.Command {
	var git bool
	cmd := &cobra.Command{
		Use:   "init <dir>",
		Short: "Make a tool home for your API keys, profile, cache, reports and notes",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, made, err := home.Init(args[0], git)
			if err != nil {
				return err
			}
			created := strings.Join(made, ", ")
			if created == "" {
				created = "nothing (already set up)"
			}
			fmt.Printf("Tool home: %s\n  created: %s\n", h.Path, created)
			fmt.Printf("  next: put your API client in %s and your characters in %s\n", h.EnvFile, h.ProfileFile)
			fmt.Printf("  then run commands from %s, or set WAOW_HOME=%s\n", h.Path, h.Path)
			return nil
		},
	}
	cmd.Flags().BoolVar(&git, "git", false, "also run git init, ignoring .env and cache/")
	return cmd
}

func flavorsCmd() *cobra.Command {
	var asJSON bool
	var notes string
	cmd := &cobra.Command{
		Use:   "flavors",
		Short: "List the WoW flavors, or print one flavor's game notes (--notes KEY)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			all, err := flavor.All(home.Find().Flavors)
			if err != nil {
				return err
			}
			if notes != "" {
				f, err := flavor.Get(all, notes)
				if err != nil {
					return err
				}
				fmt.Print(f.Notes)
				return nil
			}
			list := app.FlavorList(all)
			if asJSON {
				return printJSON(list)
			}
			for _, f := range list {
				fmt.Printf("%-8s %-26s %s\n", f.Key, f.Host, f.Name)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print as JSON")
	cmd.Flags().StringVar(&notes, "notes", "", "print the game notes of this flavor")
	return cmd
}

func main() {
	// --version runs the same as `waow version`, with the GitHub check.
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		printVersion(os.Getenv("WAOW_NO_UPDATE_CHECK") != "")
		return
	}
	root := &cobra.Command{
		Use:           "waow",
		Short:         "World of Warcraft raid log analyzer. Bring your own keys, bring your own model.",
		Version:       buildinfo.Read(version).String(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(
		charCmd("overview", "Parses per boss, all raids", false, false),
		charCmd("compare", "One kill against the top players of the same class and spec", true, false),
		charCmd("zone", "compare for every boss in a raid", false, true),
		rosterCmd(), fightCmd(), replayCmd(), deathsCmd(), watchCmd(), pointsCmd(), initCmd(), flavorsCmd(), mcpCmd(), versionCmd(),
	)
	if err := root.Execute(); err != nil {
		var nd *app.ErrNoData
		if errors.As(err, &nd) {
			fmt.Fprintln(os.Stderr, nd.Msg)
		} else {
			fmt.Fprintln(os.Stderr, "Error:", err)
		}
		os.Exit(1)
	}
}
