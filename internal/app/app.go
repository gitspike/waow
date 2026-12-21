// Package app runs the jobs (compare, overview, fight, ...) for the CLI and the MCP server.
// Each job returns a typed result with a schema name; the CLI prints it, the MCP server sends it.
package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/flavor"
	"github.com/gitspike/waow/internal/home"
	"github.com/gitspike/waow/internal/render"
	"github.com/gitspike/waow/internal/wcl"
)

const SchemaVersion = 1

func schema(kind string) string { return fmt.Sprintf("waow.%s/%d", kind, SchemaVersion) }

// Env is one run: tool home, flavor and API client.
type Env struct {
	Home    *home.Home
	Flavors map[string]*flavor.Flavor
	Flavor  *flavor.Flavor
	C       *wcl.Client
	Filter  data.RankingFilter
	Log     func(format string, a ...any) // progress messages (stderr in the CLI)
	// Out is where reports go: a folder, or a file ending in .md. Empty means <home>/reports.
	// Relative paths are relative to the current directory.
	Out   string
	multi bool // several reports in one run (zone): a .md Out is treated as its folder
}

// Setup picks the flavor: the site of a log link, then flag, then the character's flavor in
// profile.json, then the profile default, then "retail".
func Setup(flag, link, character string, filter data.RankingFilter) (*Env, error) {
	h := home.Find()
	all, err := flavor.All(h.Flavors)
	if err != nil {
		return nil, err
	}
	var fl *flavor.Flavor
	if link != "" {
		fl = flavor.FromLink(all, link)
	}
	if fl == nil {
		key := flag
		if key == "" && character != "" {
			_, c := h.Character(character)
			key = c.Flavor
		}
		if key == "" {
			key = h.Profile().Flavor
		}
		if key == "" {
			key = "retail"
		}
		if fl, err = flavor.Get(all, key); err != nil {
			return nil, err
		}
	}
	c, err := wcl.New(fl.APIURL(), h.Cache, h.Env(), h.EnvFile)
	if err != nil {
		return nil, err
	}
	f := fl.Rankings
	if filter.Difficulty != nil {
		f.Difficulty = filter.Difficulty
	}
	if filter.Size != nil {
		f.Size = filter.Size
	}
	if filter.Partition != nil {
		f.Partition = filter.Partition
	}
	return &Env{Home: h, Flavors: all, Flavor: fl, C: c, Filter: f, Log: func(string, ...any) {}}, nil
}

func (e *Env) Words() analysis.BuffWordSet {
	return analysis.NewBuffWords(e.Flavor.BuffWords.Self, e.Flavor.BuffWords.Raid)
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func Slug(s string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

func (e *Env) writeReport(name, md string) (string, error) {
	dir, file := e.Home.Reports, time.Now().Format("2006-01-02")+"_"+name+".md"
	if e.Out != "" {
		dir = e.Out
		if strings.HasSuffix(strings.ToLower(e.Out), ".md") {
			dir = filepath.Dir(e.Out)
			if !e.multi {
				file = filepath.Base(e.Out)
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p, err := filepath.Abs(filepath.Join(dir, file))
	if err != nil {
		return "", err
	}
	return p, os.WriteFile(p, []byte(md), 0o644)
}

// Character resolves a name or alias and finds the character on its region and server.
func (e *Env) Character(name, server, region string) (data.Character, error) {
	n, c := e.Home.Character(name)
	p := e.Home.Profile()
	pick := func(vals ...string) string {
		for _, v := range vals {
			if v != "" {
				return v
			}
		}
		return ""
	}
	env := e.Home.Env()
	region = pick(region, env["WAOW_REGION"], c.Region, p.Region, "EU")
	server = pick(server, env["WAOW_SERVER"], c.Server, p.Server)
	if server == "" {
		return data.Character{}, wcl.Errorf("No server for %s. Give --server, or set \"server\" in %s", n, e.Home.ProfileFile)
	}
	return data.FindCharacter(e.C, n, server, region)
}

// ---------------------------------------------------------------- points

type PointsResult struct {
	Schema string `json:"schema"`
	Host   string `json:"host"`
	data.Points
}

func (e *Env) Points() (PointsResult, error) {
	p, err := data.GetPoints(e.C)
	return PointsResult{schema("points"), e.C.Host, p}, err
}

// ---------------------------------------------------------------- overview

type OverviewBoss struct {
	Boss          string   `json:"boss"`
	Kills         int      `json:"kills"`
	BestPercent   *float64 `json:"best_percent"`
	MedianPercent *float64 `json:"median_percent"`
	BestAmount    float64  `json:"best_amount"`
	Spec          string   `json:"spec"`
}

type OverviewZone struct {
	Zone                   string         `json:"zone"`
	BestPerformanceAverage *float64       `json:"best_performance_average"`
	Bosses                 []OverviewBoss `json:"bosses"`
}

type OverviewResult struct {
	Schema    string         `json:"schema"`
	Flavor    string         `json:"flavor"`
	Character data.Character `json:"character"`
	Metric    string         `json:"metric"`
	Zones     []OverviewZone `json:"zones"`
}

func (e *Env) Overview(name, server, region, metric string) (OverviewResult, error) {
	c, err := e.Character(name, server, region)
	if err != nil {
		return OverviewResult{}, err
	}
	res := OverviewResult{Schema: schema("overview"), Flavor: e.Flavor.Key, Character: c, Metric: metric, Zones: []OverviewZone{}}
	zs, err := data.Zones(e.C)
	if err != nil {
		return res, err
	}
	for _, z := range zs {
		zr, err := data.CharacterZoneRankings(e.C, c.ID, z.ID, metric)
		if err != nil {
			return res, err
		}
		oz := OverviewZone{Zone: z.Name, BestPerformanceAverage: zr.BestPerformanceAverage}
		for _, r := range zr.Rankings {
			if r.TotalKills == 0 {
				continue
			}
			oz.Bosses = append(oz.Bosses, OverviewBoss{r.Encounter.Name, r.TotalKills, r.RankPercent, r.MedianPercent, r.BestAmount, r.Spec})
		}
		if len(oz.Bosses) > 0 {
			res.Zones = append(res.Zones, oz)
		}
	}
	return res, nil
}

// ---------------------------------------------------------------- compare

type CompareOpts struct {
	Name, Server, Region string
	Boss                 string
	Metric               string  // dps or hps
	Kill                 string  // latest, best, index, CODE:FIGHTID
	Top                  int     // top players to compare with
	Window               float64 // prefer top kills within this share of your kill length (0 = off)
	Spec                 string
	FullRefs             bool // read damage taken and deaths of the top players too (more points)
	NewRefs              bool // pick the top players again, not the pinned ones
}

type CompareResult struct {
	Schema     string                `json:"schema"`
	Flavor     string                `json:"flavor"`
	Character  data.Character        `json:"character"`
	Boss       data.Encounter        `json:"boss"`
	Context    render.CompareContext `json:"context"`
	Comparison analysis.Comparison   `json:"comparison"`
	Skipped    []string              `json:"skipped,omitempty"`
	Report     string                `json:"report_file"`
}

func pickKill(kills []data.EncounterRank, how string) (*data.EncounterRank, error) {
	if len(kills) == 0 {
		return nil, nil
	}
	switch {
	case how == "best":
		b := 0
		for i, k := range kills {
			if k.Amount > kills[b].Amount {
				b = i
			}
		}
		return &kills[b], nil
	case how == "latest" || how == "":
		b := 0
		for i, k := range kills {
			if k.StartTime > kills[b].StartTime {
				b = i
			}
		}
		return &kills[b], nil
	case strings.Contains(how, ":"):
		code, fid, _ := strings.Cut(how, ":")
		for i, k := range kills {
			if k.Report.Code == code && fmt.Sprint(k.Report.FightID) == fid {
				return &kills[i], nil
			}
		}
		return nil, nil
	default:
		var i int
		if _, err := fmt.Sscanf(how, "%d", &i); err != nil {
			return nil, fmt.Errorf("--kill must be latest, best, an index or CODE:FIGHTID")
		}
		if i < 0 {
			i += len(kills)
		}
		if i < 0 || i >= len(kills) {
			return nil, fmt.Errorf("kill index %s out of range (%d kills)", how, len(kills))
		}
		return &kills[i], nil
	}
}

func selectTops(rankings []data.CharacterRanking, myDuration float64, n int, window float64, exclude string) ([]data.CharacterRanking, string) {
	seen := map[string]bool{}
	var pool []data.CharacterRanking
	for _, r := range rankings {
		if seen[r.Name] || r.Name == exclude {
			continue
		}
		seen[r.Name] = true
		pool = append(pool, r)
	}
	if window != 0 {
		lo, hi := myDuration*(1-window), myDuration*(1+window)
		var near []data.CharacterRanking
		for _, r := range pool {
			if d := r.Duration / 1000; lo <= d && d <= hi {
				near = append(near, r)
			}
		}
		if len(near) >= max(3, n/2) {
			if len(near) > n {
				near = near[:n]
			}
			return near, fmt.Sprintf("best %d kills within ±%d%% of your kill length", len(near), int(window*100))
		}
	}
	if len(pool) > n {
		pool = pool[:n]
	}
	return pool, fmt.Sprintf("the top %d on the rankings", len(pool))
}

// ErrNoData means there is nothing to compare (no kill, no top data). It is not an API error.
type ErrNoData struct{ Msg string }

func (e *ErrNoData) Error() string { return e.Msg }

func (e *Env) Compare(o CompareOpts) (*CompareResult, error) {
	c, err := e.Character(o.Name, o.Server, o.Region)
	if err != nil {
		return nil, err
	}
	enc, _, err := data.FindEncounter(e.C, o.Boss)
	if err != nil {
		return nil, err
	}
	return e.compareChar(c, enc, o)
}

func (e *Env) compareChar(c data.Character, enc data.Encounter, o CompareOpts) (*CompareResult, error) {
	kills, err := data.CharacterKills(e.C, c.ID, enc.ID, o.Metric)
	if err != nil {
		return nil, err
	}
	if len(kills) == 0 {
		return nil, &ErrNoData{fmt.Sprintf("%s: no ranked kills for %s", enc.Name, c.Name)}
	}
	k, err := pickKill(kills, o.Kill)
	if err != nil {
		return nil, err
	}
	if k == nil {
		return nil, &ErrNoData{fmt.Sprintf("%s: kill '%s' not found", enc.Name, o.Kill)}
	}
	spec := o.Spec
	if spec == "" {
		spec = k.Spec
	}
	parse := 0.0
	if k.RankPercent != nil {
		parse = *k.RankPercent
	}
	return e.compareKill(c, enc, k.Report, spec, parse, o)
}

// compareKill compares one known kill. It needs only the name and class of the character.
func (e *Env) compareKill(c data.Character, enc data.Encounter, kill data.ReportRef, spec string, parse float64, o CompareOpts) (*CompareResult, error) {
	mePF, err := data.GetRaidPlayerFight(e.C, kill.Code, kill.FightID, c.Name, o.Metric)
	if err != nil {
		return nil, err
	}
	me := analysis.BuildProfile(mePF)
	chosen, how, err := e.references(enc.ID, c.ClassName, spec, me.Duration, o, c.Name)
	if err != nil {
		return nil, err
	}
	getRef := data.GetRefFight
	if o.FullRefs {
		getRef = data.GetPlayerFight
	}
	var read []data.CharacterRanking
	res := &CompareResult{Schema: schema("compare"), Flavor: e.Flavor.Key, Character: c, Boss: enc}
	var tops []analysis.Profile
	for _, r := range chosen {
		pf, err := getRef(e.C, r.Report.Code, r.Report.FightID, r.Name, o.Metric)
		if errors.Is(err, wcl.ErrRateLimit) {
			return nil, err
		}
		if err != nil {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s: %v", r.Name, err))
			e.Log("  skipped %s: %v\n", r.Name, err)
			continue
		}
		tops = append(tops, analysis.BuildProfile(pf))
		read = append(read, r)
	}
	e.pinRefs(enc.ID, c.ClassName, spec, o, read)
	if len(tops) == 0 {
		return nil, &ErrNoData{fmt.Sprintf("%s: no top player data available", enc.Name)}
	}
	res.Context = render.CompareContext{Spec: spec, ClassName: c.ClassName, Metric: o.Metric, Selection: how, Parse: data.RoundInt(parse)}
	res.Comparison = analysis.Compare(me, tops, e.Words())
	md := render.Compare(res.Comparison, res.Context, e.Flavor)
	res.Report, err = e.writeReport(Slug(c.Name)+"_"+Slug(enc.Name), md)
	return res, err
}

// Zone runs Compare for every boss of a raid. Bosses with no data are listed in Missing.
type ZoneResult struct {
	Schema  string           `json:"schema"`
	Zone    string           `json:"zone"`
	Results []*CompareResult `json:"results"`
	Missing []string         `json:"missing"`
}

func (e *Env) Zone(o CompareOpts, zone string) (*ZoneResult, error) {
	c, err := e.Character(o.Name, o.Server, o.Region)
	if err != nil {
		return nil, err
	}
	z, err := data.FindZone(e.C, zone)
	if err != nil {
		return nil, err
	}
	out := &ZoneResult{Schema: schema("zone"), Zone: z.Name, Results: []*CompareResult{}, Missing: []string{}}
	quiet := e.Log
	e.Log = func(string, ...any) {}
	e.multi = true
	defer func() { e.Log, e.multi = quiet, false }()
	for _, enc := range z.Encounters {
		r, err := e.compareChar(c, enc, o)
		if err != nil {
			if _, ok := err.(*ErrNoData); ok {
				out.Missing = append(out.Missing, err.Error())
				continue
			}
			return out, err
		}
		out.Results = append(out.Results, r)
	}
	return out, nil
}

// ---------------------------------------------------------------- fight

type FightOpts struct {
	Report    string // code or link
	Boss      string
	Pull      string // best, latest, FIGHTID
	Refs      int
	RefMetric string // execution or speed
}

func (e *Env) Fight(o FightOpts) (*render.FightResult, error) {
	code, urlFID := data.ParseReport(o.Report)
	meta, err := data.ReportMetaOf(e.C, code, false)
	if err != nil {
		return nil, err
	}
	var enc data.Encounter
	if o.Boss != "" {
		if enc, _, err = data.FindEncounter(e.C, o.Boss); err != nil {
			return nil, err
		}
	} else {
		if urlFID == 0 {
			return nil, &ErrNoData{"Give a boss, or a link with fight=N"}
		}
		f0, ok := meta.FightByID(urlFID)
		if !ok {
			return nil, wcl.Errorf("Fight %d not in report %s", urlFID, code)
		}
		enc = data.Encounter{ID: f0.EncounterID, Name: f0.Name}
		// the Python tool looks the boss up by name again; keep the same encounter
		if e2, _, err := data.FindEncounter(e.C, f0.Name); err == nil {
			enc = e2
		}
	}
	rows, err := analysis.Night(e.C, code, enc)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, &ErrNoData{fmt.Sprintf("No pulls of %s in %s", enc.Name, code)}
	}
	pick := o.Pull
	if pick == "" {
		pick = "best"
		if urlFID != 0 {
			pick = fmt.Sprint(urlFID)
		}
	}
	var row *analysis.NightRow
	label := ""
	switch pick {
	case "best":
		for i := range rows {
			if rows[i].Kill {
				row = &rows[i]
				break
			}
		}
		if row == nil {
			b := 0
			key := func(r analysis.NightRow) float64 {
				if r.BossPct == nil || *r.BossPct == 0 {
					return 100
				}
				return *r.BossPct
			}
			for i, r := range rows {
				if key(r) < key(rows[b]) || (key(r) == key(rows[b]) && r.Duration > rows[b].Duration) {
					b = i
				}
			}
			row = &rows[b]
		}
		label = "best pull"
	case "latest":
		row, label = &rows[len(rows)-1], "latest pull"
	default:
		for i := range rows {
			if fmt.Sprint(rows[i].FightID) == pick {
				row = &rows[i]
			}
		}
		if row == nil {
			return nil, &ErrNoData{fmt.Sprintf("Fight %s is not a pull of %s", pick, enc.Name)}
		}
		label = "fight " + pick
	}

	usRaw, err := data.GetPull(e.C, code, row.FightID, true)
	if err != nil {
		return nil, err
	}
	us := analysis.BuildPullProfile(usRaw, enc.Name)
	refList, err := data.ReferenceKills(e.C, enc.ID, o.RefMetric, o.Refs, e.Filter)
	if err != nil {
		return nil, err
	}
	var refs []analysis.PullProfile
	var info []analysis.RefInfo
	for _, r := range refList {
		p, err := data.GetPull(e.C, r.Report.Code, r.Report.FightID, false)
		if err != nil {
			e.Log("  skipped reference %s: %v\n", r.Report.Code, err)
			continue
		}
		refs = append(refs, analysis.BuildPullProfile(p, enc.Name))
		g := "?"
		if r.Guild != nil {
			g = r.Guild.Name
		}
		pi := func(p *int) string {
			if p == nil {
				return "None"
			}
			return fmt.Sprint(*p)
		}
		info = append(info, analysis.RefInfo{Guild: g, Code: r.Report.Code, FightID: r.Report.FightID, Duration: r.Duration / 1000,
			Deaths: r.Deaths, Comp: fmt.Sprintf("%sT/%sH/%sM/%sR", pi(r.Tanks), pi(r.Healers), pi(r.Melee), pi(r.Ranged))})
	}
	if len(refs) == 0 {
		return nil, &ErrNoData{"No reference kills available for this boss yet."}
	}
	cmp := analysis.CompareToKills(us, refs)
	cmp.Refs = info
	bossHP := cmp.BossHP
	if bossHP == 0 {
		bp := 0.0
		if us.BossPct != nil {
			bp = *us.BossPct
		}
		bossHP = us.BossDmg / max(0.01, 1-bp/100)
	}
	tl, mana := analysis.Timeline(usRaw, enc.Name, bossHP)
	res := &render.FightResult{Schema: schema("fight"), Flavor: e.Flavor.Key, Code: code, PickLabel: label,
		RefsMeta: fmt.Sprintf("top %d by %s", len(refs), o.RefMetric), Night: rows, Pull: us, Kills: cmp,
		Timeline: tl, Mana: mana, ManaOrder: usRaw.ManaOrder}
	res.Encounter.ID, res.Encounter.Name = enc.ID, enc.Name
	res.Findings = analysis.FightFindings(us, cmp, tl, mana, usRaw.ManaOrder, rows)
	md := render.Fight(*res, e.Flavor)
	res.Report, err = e.writeReport("fight_"+Slug(enc.Name)+"_"+code, md)
	return res, err
}

// ---------------------------------------------------------------- flavors

type FlavorInfo struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Host  string `json:"host"`
	Setup string `json:"setup,omitempty"`
}

func FlavorList(all map[string]*flavor.Flavor) []FlavorInfo {
	var out []FlavorInfo
	for _, k := range flavor.Keys(all) {
		f := all[k]
		out = append(out, FlavorInfo{f.Key, f.Name, f.Host, f.Setup})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
