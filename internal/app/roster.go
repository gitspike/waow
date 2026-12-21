package app

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/render"
	"github.com/gitspike/waow/internal/wcl"
)

// Points per part, measured on 2026-12-21: about 1 per table or events page.
const (
	costRef      = 6 // report meta, 3 tables, cast events, abilities
	costRankings = 2
	costShared   = 5 // raid-wide part of one fight
	costOwn      = 2 // one raider's own tables
)

type RosterOpts struct {
	Report  string
	Players []string // names or parts of names; empty = all but tanks
	Boss    string   // only this boss
	Worst   int      // bosses per player, lowest parse first (0 = all)
	Run     bool     // run the comparisons, not only the plan
	Reserve float64  // points to leave unused each hour
	Wait    bool     // wait for the hourly reset when the budget is used
	CompareOpts
}

type RosterParse struct {
	Boss    string   `json:"boss"`
	FightID int      `json:"fight_id"`
	Role    string   `json:"role"`
	Spec    string   `json:"spec"`
	Metric  string   `json:"metric"`
	Amount  float64  `json:"amount"`
	Percent *float64 `json:"percent"`
}

type RosterPlayer struct {
	Name    string        `json:"name"`
	Class   string        `json:"class"`
	Average float64       `json:"average_percent"`
	Parses  []RosterParse `json:"parses"`
}

// RosterJob is one comparison of the plan.
type RosterJob struct {
	Player string  `json:"player"`
	Class  string  `json:"class"`
	Points float64 `json:"estimated_points"`
	RosterParse
	enc data.Encounter
	dur float64 // seconds
}

type RosterResult struct {
	Schema    string           `json:"schema"`
	Flavor    string           `json:"flavor"`
	Code      string           `json:"code"`
	Players   []RosterPlayer   `json:"players"`
	Plan      []RosterJob      `json:"plan"`
	Estimated float64          `json:"estimated_points"`
	Results   []*CompareResult `json:"results,omitempty"`
	Failed    []string         `json:"failed,omitempty"`
	Left      int              `json:"jobs_left"` // jobs of the plan that did not run
}

// Roster shows the parses of every raider on every kill of a report, and plans the comparisons
// that are worth their points: the lowest parses, with players of one spec together so they
// share the reference kills. With Run it also runs them, inside the points budget.
func (e *Env) Roster(o RosterOpts) (*RosterResult, error) {
	code, _ := data.ParseReport(o.Report)
	meta, err := data.ReportMetaOf(e.C, code, false)
	if err != nil {
		return nil, err
	}
	var kills []int
	for _, f := range meta.Fights {
		if f.EncounterID != 0 && f.Killed() {
			kills = append(kills, f.ID)
		}
	}
	if len(kills) == 0 {
		return nil, &ErrNoData{"No boss kills in " + code}
	}
	byMetric := map[string][]data.KillParses{}
	for _, m := range []string{"dps", "hps"} {
		if byMetric[m], err = data.ReportParses(e.C, code, kills, m); err != nil {
			return nil, err
		}
	}
	players, jobs := rosterGrid(byMetric)
	jobs, err = pickJobs(players, jobs, o)
	if err != nil {
		return nil, err
	}
	res := &RosterResult{Schema: schema("roster"), Flavor: e.Flavor.Key, Code: code, Players: players, Plan: jobs}
	e.estimate(code, res.Plan, o)
	for _, j := range res.Plan {
		res.Estimated += j.Points
	}
	res.Left = len(res.Plan)
	if !o.Run {
		return res, nil
	}
	e.multi = true
	defer func() { e.multi = false }()
	for _, j := range res.Plan {
		if ok, err := e.budget(j.Points, o); err != nil {
			return res, err
		} else if !ok {
			break
		}
		co := o.CompareOpts
		co.Metric = j.Metric
		parse := 0.0
		if j.Percent != nil {
			parse = *j.Percent
		}
		ch := data.Character{Name: j.Player, ClassName: j.Class}
		r, err := e.compareKill(ch, j.enc, data.ReportRef{Code: code, FightID: j.FightID}, j.Spec, parse, co)
		if errors.Is(err, wcl.ErrRateLimit) {
			e.Log("  %v\n", err)
			break
		}
		if err != nil {
			if _, ok := err.(*ErrNoData); !ok && !wcl.IsAPIError(err) {
				return res, err
			}
			res.Failed = append(res.Failed, fmt.Sprintf("%s, %s: %v", j.Player, j.Boss, err))
			res.Left--
			continue
		}
		e.Log("  %s: %s done\n", j.Player, j.Boss)
		res.Results = append(res.Results, r)
		res.Left--
	}
	return res, nil
}

// rosterGrid turns the parses per kill into parses per player. A healer is judged by HPS, all
// others by DPS, per kill, because players change role between bosses.
func rosterGrid(byMetric map[string][]data.KillParses) ([]RosterPlayer, []RosterJob) {
	at := map[string]int{}
	var players []RosterPlayer
	var jobs []RosterJob
	for _, m := range []string{"dps", "hps"} {
		for _, k := range byMetric[m] {
			for _, p := range k.Players {
				if (p.Role == "healers") != (m == "hps") {
					continue
				}
				i, ok := at[p.Name]
				if !ok {
					i = len(players)
					at[p.Name] = i
					players = append(players, RosterPlayer{Name: p.Name, Class: p.Class})
				}
				rp := RosterParse{Boss: k.Encounter.Name, FightID: k.FightID, Role: p.Role, Spec: p.Spec, Metric: m, Amount: p.Amount, Percent: p.Percent}
				players[i].Parses = append(players[i].Parses, rp)
				jobs = append(jobs, RosterJob{Player: p.Name, Class: p.Class, RosterParse: rp, enc: k.Encounter, dur: k.Duration / 1000})
			}
		}
	}
	for i := range players {
		ps := players[i].Parses
		sort.SliceStable(ps, func(a, b int) bool { return ps[a].FightID < ps[b].FightID })
		sum, n := 0.0, 0
		for _, p := range ps {
			if p.Percent != nil {
				sum += *p.Percent
				n++
			}
		}
		if n > 0 {
			players[i].Average = sum / float64(n)
		}
	}
	sort.SliceStable(players, func(a, b int) bool { return players[a].Average < players[b].Average })
	return players, jobs
}

func percentOf(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// pickJobs keeps the chosen players and their worst bosses, and orders the jobs by spec. The
// spec group with the lowest parse comes first.
func pickJobs(players []RosterPlayer, jobs []RosterJob, o RosterOpts) ([]RosterJob, error) {
	wanted := map[string]bool{}
	for _, w := range o.Players {
		n := 0
		for _, p := range players {
			if strings.Contains(strings.ToLower(p.Name), strings.ToLower(strings.TrimSpace(w))) {
				wanted[p.Name] = true
				n++
			}
		}
		if n == 0 {
			return nil, &ErrNoData{fmt.Sprintf("No raider matching '%s' in this report", w)}
		}
	}
	per := map[string][]RosterJob{}
	for _, j := range jobs {
		if o.Boss != "" && !strings.Contains(strings.ToLower(j.Boss), strings.ToLower(o.Boss)) {
			continue
		}
		// a tank's DPS parse says little, so tanks run only on request
		if len(wanted) > 0 && !wanted[j.Player] || len(wanted) == 0 && j.Role == "tanks" {
			continue
		}
		per[j.Player] = append(per[j.Player], j)
	}
	var out []RosterJob
	for _, p := range players {
		js := per[p.Name]
		sort.SliceStable(js, func(a, b int) bool { return percentOf(js[a].Percent) < percentOf(js[b].Percent) })
		if o.Worst > 0 && len(js) > o.Worst {
			js = js[:o.Worst]
		}
		out = append(out, js...)
	}
	group := func(j RosterJob) string { return j.Class + "/" + j.Spec + "/" + j.Metric }
	low := map[string]float64{}
	for _, j := range out {
		g, v := group(j), percentOf(j.Percent)
		if old, ok := low[g]; !ok || v < old {
			low[g] = v
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		ga, gb := group(out[a]), group(out[b])
		if ga != gb {
			if low[ga] != low[gb] {
				return low[ga] < low[gb]
			}
			return ga < gb
		}
		return false
	})
	return out, nil
}

// estimate fills in the points per job. Parts that are cached, or that an earlier job of the
// plan reads, cost nothing.
func (e *Env) estimate(code string, jobs []RosterJob, o RosterOpts) {
	shared, refs := map[string]bool{}, map[string]bool{}
	for i := range jobs {
		j := &jobs[i]
		sh, own := data.RaidFightCached(e.C, code, j.FightID, j.Player, j.Metric)
		if k := fmt.Sprint(j.FightID); !sh && !shared[k] {
			shared[k] = true
			j.Points += costShared
		}
		if !own {
			j.Points += costOwn
		}
		co := o.CompareOpts
		co.Metric = j.Metric
		pinned, _ := e.pinnedRefs(j.enc.ID, j.Class, j.Spec, j.dur, co, j.Player)
		k := fmt.Sprint(j.enc.ID, j.Class, j.Spec, j.Metric)
		switch {
		case refs[k]:
		case pinned == nil:
			j.Points += costRankings + costRef*float64(o.Top)
		default:
			for _, r := range pinned {
				if !data.RefFightCached(e.C, r.Report.Code, r.Report.FightID, r.Name, j.Metric) {
					j.Points += costRef
				}
			}
		}
		refs[k] = true
	}
}

// budget tells if a job of this many points still fits in the hour. With Wait it sleeps until
// the reset instead of saying no.
func (e *Env) budget(points float64, o RosterOpts) (bool, error) {
	if points == 0 {
		return true, nil
	}
	for {
		p, err := data.GetPoints(e.C)
		if err != nil {
			return false, err
		}
		if p.LimitPerHour-p.PointsSpentThisHour-points >= o.Reserve {
			return true, nil
		}
		if points+o.Reserve >= p.LimitPerHour {
			return false, wcl.Errorf("One comparison needs about %.0f points; with a reserve of %.0f it never fits in %.0f per hour", points, o.Reserve, p.LimitPerHour)
		}
		if !o.Wait {
			e.Log("  budget used: %.0f of %.0f points, reserve %.0f, reset in %.0f s\n", p.PointsSpentThisHour, p.LimitPerHour, o.Reserve, p.PointsResetIn)
			return false, nil
		}
		e.Log("  waiting %.0f s for the points reset\n", p.PointsResetIn+5)
		time.Sleep(time.Duration(p.PointsResetIn+5) * time.Second)
	}
}

// RosterTable prints the parses, one row per player, lowest average first.
func RosterTable(r *RosterResult) string { return render.Grid(rosterRows(r)) }

func rosterRows(r *RosterResult) [][]string {
	boss := map[int]string{}
	var ids []int
	for _, p := range r.Players {
		for _, x := range p.Parses {
			if _, ok := boss[x.FightID]; !ok {
				boss[x.FightID] = x.Boss
				ids = append(ids, x.FightID)
			}
		}
	}
	sort.Ints(ids)
	head := []string{"Player", "Spec", "Avg"}
	for _, id := range ids {
		b := []rune(boss[id])
		head = append(head, string(b[:min(len(b), 8)]))
	}
	rows := [][]string{head}
	for _, p := range r.Players {
		at, specs, seen := map[int]string{}, []string{}, map[string]bool{}
		for _, x := range p.Parses {
			c := "-"
			if x.Percent != nil {
				c = fmt.Sprintf("%.0f", *x.Percent)
			}
			if x.Role == "tanks" {
				c += "T"
			}
			at[x.FightID] = c
			if !seen[x.Spec] {
				seen[x.Spec] = true
				specs = append(specs, x.Spec)
			}
		}
		row := []string{p.Name, strings.Join(specs, "/") + " " + p.Class, fmt.Sprintf("%.0f", p.Average)}
		for _, id := range ids {
			row = append(row, at[id])
		}
		rows = append(rows, row)
	}
	return rows
}
