package data

import (
	"encoding/json"
	"os"
	"time"

	"github.com/gitspike/waow/internal/wcl"
)

// Cheaper ways to read a player's fight. The API charges about 1 point per table and per events
// page, so the cost of a comparison is the number of tables it reads.
//
//   - A reference player (GetRefFight) skips the casts, damage-taken and deaths tables. Cast
//     counts come from the cast events, which are needed for the timeline in any case.
//   - A player of your own raid (GetRaidPlayerFight) shares the raid-wide tables and cast events
//     of the fight with the other raiders. Only the ability breakdown and buffs are per player.
//
// Both use the full player-fight answer of GetPlayerFight when it is already in the cache.

// qRefFight returns the query for one reference player. The caller gives the time range.
func qRefFight(outType string) string {
	return `query($c:String!,$f:[Int],$s:Int,$st:Float,$et:Float){reportData{report(code:$c){
      all: table(dataType:` + outType + `, fightIDs:$f)
      mine: table(dataType:` + outType + `, fightIDs:$f, sourceID:$s)
      buffs: table(dataType:Buffs, fightIDs:$f, sourceID:$s)
      events(fightIDs:$f,dataType:Casts,sourceID:$s,startTime:$st,endTime:$et,limit:5000){data nextPageTimestamp}
      masterData{abilities{gameID name}}
    }}}`
}

func qRaidAmount(outType string) string {
	return `query($c:String!,$f:[Int]){reportData{report(code:$c){all: table(dataType:` + outType + `, fightIDs:$f)}}}`
}

const qRaidShared = `query($c:String!,$f:[Int],$st:Float,$et:Float){reportData{report(code:$c){
      taken: table(dataType:DamageTaken, fightIDs:$f)
      deaths: table(dataType:Deaths, fightIDs:$f)
      events(fightIDs:$f,dataType:Casts,startTime:$st,endTime:$et,limit:10000){data nextPageTimestamp}
      masterData{abilities{gameID name}}
    }}}`

func qRaidPlayer(outType string) string {
	return `query($c:String!,$f:[Int],$s:Int){reportData{report(code:$c){
      mine: table(dataType:` + outType + `, fightIDs:$f, sourceID:$s)
      buffs: table(dataType:Buffs, fightIDs:$f, sourceID:$s)
    }}}`
}

type tablesAndEvents struct {
	ReportData struct {
		Report struct {
			PlayerFightTables
			Events eventsPage `json:"events"`
		} `json:"report"`
	} `json:"reportData"`
}

func outTypeOf(metric string) string {
	if metric == "hps" {
		return "Healing"
	}
	return "DamageDone"
}

// playerInFight finds the fight and the player's ID in the report.
func playerInFight(c *wcl.Client, code string, fightID int, name string) (Fight, int, error) {
	// A finished kill does not change, so a saved report that has it needs no new read, also
	// when the report is young and may still grow.
	if meta, ok := savedMeta(c, code); ok {
		if f, sid, err := findPlayer(meta, code, fightID, name); err == nil && f.Killed() {
			return f, sid, nil
		}
	}
	meta, err := ReportMetaOf(c, code, false)
	if err != nil {
		return Fight{}, 0, err
	}
	return findPlayer(meta, code, fightID, name)
}

func savedMeta(c *wcl.Client, code string) (ReportMeta, bool) {
	var r struct {
		ReportData struct {
			Report ReportMeta `json:"report"`
		} `json:"reportData"`
	}
	b, err := os.ReadFile(c.CachePath(qReportMeta, map[string]any{"c": code}))
	if err != nil || json.Unmarshal(b, &r) != nil {
		return ReportMeta{}, false
	}
	return r.ReportData.Report, true
}

func findPlayer(meta ReportMeta, code string, fightID int, name string) (Fight, int, error) {
	fight, ok := meta.FightByID(fightID)
	if !ok {
		return Fight{}, 0, wcl.Errorf("Fight %d not in report %s", fightID, code)
	}
	for _, a := range meta.MasterData.Actors {
		if a.Name == name {
			return fight, a.ID, nil
		}
	}
	return Fight{}, 0, wcl.Errorf("%s not in report %s", name, code)
}

func fullVars(code string, fightID, sid int) map[string]any {
	return map[string]any{"c": code, "f": []int{fightID}, "s": sid}
}

// RefFightCached tells if GetRefFight needs no points, as far as the cache can tell.
func RefFightCached(c *wcl.Client, code string, fightID int, name, metric string) bool {
	if !c.Cached(qReportMeta, map[string]any{"c": code}) {
		return false
	}
	fight, sid, err := playerInFight(c, code, fightID, name)
	if err != nil {
		return false
	}
	out := outTypeOf(metric)
	return c.Cached(qPlayerFight(out), fullVars(code, fightID, sid)) ||
		c.Cached(qRefFight(out), refVars(code, fight, sid))
}

func refVars(code string, f Fight, sid int) map[string]any {
	return map[string]any{"c": code, "f": []int{f.ID}, "s": sid, "st": f.StartTime, "et": f.EndTime}
}

// GetRefFight reads a reference player with fewer tables. Damage taken and deaths are not read:
// the result has Partial set.
func GetRefFight(c *wcl.Client, code string, fightID int, name, metric string) (*PlayerFight, error) {
	fight, sid, err := playerInFight(c, code, fightID, name)
	if err != nil {
		return nil, err
	}
	out := outTypeOf(metric)
	if c.Cached(qPlayerFight(out), fullVars(code, fightID, sid)) {
		return GetPlayerFight(c, code, fightID, name, metric)
	}
	var r tablesAndEvents
	if err := c.Into(qRefFight(out), refVars(code, fight, sid), nil, &r); err != nil {
		return nil, err
	}
	rep := r.ReportData.Report
	events, err := moreCastEvents(c, code, fight, &sid, rep.Events)
	if err != nil {
		return nil, err
	}
	pf := &PlayerFight{Code: code, Fight: fight, Name: name, SourceID: sid, Metric: metric,
		Tables: rep.PlayerFightTables, CastEvents: events, Partial: true}
	pf.Tables.Casts = castsTable(events, sid, pf.Tables.MasterData.Abilities)
	return pf, nil
}

func sharedVars(code string, f Fight) map[string]any {
	return map[string]any{"c": code, "f": []int{f.ID}, "st": f.StartTime, "et": f.EndTime}
}

// RaidFightCached tells which parts of GetRaidPlayerFight are in the cache: the raid-wide part
// and the player's own part.
func RaidFightCached(c *wcl.Client, code string, fightID int, name, metric string) (shared, own bool) {
	fight, sid, err := playerInFight(c, code, fightID, name)
	if err != nil {
		return false, false
	}
	out := outTypeOf(metric)
	if c.Cached(qPlayerFight(out), fullVars(code, fightID, sid)) {
		return true, true
	}
	return c.Cached(qRaidShared, sharedVars(code, fight)), c.Cached(qRaidPlayer(out), fullVars(code, fightID, sid))
}

// GetRaidPlayerFight gives the same data as GetPlayerFight. The raid-wide part is read once per
// fight, so more raiders of the same fight cost only their own two tables.
func GetRaidPlayerFight(c *wcl.Client, code string, fightID int, name, metric string) (*PlayerFight, error) {
	fight, sid, err := playerInFight(c, code, fightID, name)
	if err != nil {
		return nil, err
	}
	out := outTypeOf(metric)
	if c.Cached(qPlayerFight(out), fullVars(code, fightID, sid)) {
		return GetPlayerFight(c, code, fightID, name, metric)
	}
	var shared, amount, own tablesAndEvents
	if err := c.Into(qRaidShared, sharedVars(code, fight), nil, &shared); err != nil {
		return nil, err
	}
	if err := c.Into(qRaidAmount(out), map[string]any{"c": code, "f": []int{fightID}}, nil, &amount); err != nil {
		return nil, err
	}
	if err := c.Into(qRaidPlayer(out), fullVars(code, fightID, sid), nil, &own); err != nil {
		return nil, err
	}
	sh := shared.ReportData.Report
	all, err := moreCastEvents(c, code, fight, nil, sh.Events)
	if err != nil {
		return nil, err
	}
	var events []Event
	for _, e := range all {
		if e.SourceID == sid {
			events = append(events, e)
		}
	}
	t := PlayerFightTables{All: amount.ReportData.Report.All, Mine: own.ReportData.Report.Mine,
		Buffs: own.ReportData.Report.Buffs, Deaths: sh.Deaths, MasterData: sh.MasterData}
	t.Casts = castsTable(events, sid, sh.MasterData.Abilities)
	// the raid-wide table has one row per player, with that player's sources inside
	for _, e := range sh.Taken.Data.Entries {
		if e.ID == sid {
			t.Taken.Data.Entries = e.Abilities
		}
	}
	return &PlayerFight{Code: code, Fight: fight, Name: name, SourceID: sid, Metric: metric, Tables: t, CastEvents: events}, nil
}

// moreCastEvents reads the pages after the first one. source nil means the whole raid.
func moreCastEvents(c *wcl.Client, code string, f Fight, source *int, first eventsPage) ([]Event, error) {
	if first.NextPageTimestamp == nil {
		return first.Data, nil
	}
	rest, err := Events(c, code, f.ID, *first.NextPageTimestamp, f.EndTime, "Casts", "Friendlies", source, false)
	return append(first.Data, rest...), err
}

// castsTable counts finished casts per ability, like the API's casts table.
func castsTable(events []Event, sid int, abilities []Ability) Table {
	names := map[int]string{}
	for _, a := range abilities {
		names[a.GameID] = a.Name
	}
	var t Table
	at := map[int]int{}
	for _, e := range events {
		if e.Type != "cast" || e.SourceID != sid || names[e.AbilityGameID] == "" {
			continue
		}
		i, ok := at[e.AbilityGameID]
		if !ok {
			i = len(t.Data.Entries)
			at[e.AbilityGameID] = i
			t.Data.Entries = append(t.Data.Entries, Entry{Name: names[e.AbilityGameID]})
		}
		t.Data.Entries[i].Total++
	}
	return t
}

// ---------------------------------------------------------------- parses of a whole report

// RaidParse is one player's parse in one kill of a report.
type RaidParse struct {
	Name    string   `json:"name"`
	Class   string   `json:"class"`
	Spec    string   `json:"spec"`
	Role    string   `json:"role"` // tanks, healers, dps
	Amount  float64  `json:"amount"`
	Percent *float64 `json:"percent"`
}

// KillParses are the parses of one kill.
type KillParses struct {
	FightID   int
	Encounter Encounter
	Duration  float64 // ms
	Players   []RaidParse
}

const qReportRankings = `query($c:String!,$f:[Int],$m:ReportRankingMetricType){reportData{report(code:$c){rankings(fightIDs:$f,playerMetric:$m,compare:Parses)}}}`

// ReportParses gives the parses of all players on the given kills. Parses drift as others raid,
// so they are kept for a day.
func ReportParses(c *wcl.Client, code string, fights []int, metric string) ([]KillParses, error) {
	var r struct {
		ReportData struct {
			Report struct {
				Rankings struct {
					Data []struct {
						FightID   int       `json:"fightID"`
						Encounter Encounter `json:"encounter"`
						Duration  float64   `json:"duration"`
						Roles     map[string]struct {
							Characters []struct {
								Name        string   `json:"name"`
								Class       string   `json:"class"`
								Spec        string   `json:"spec"`
								Amount      float64  `json:"amount"`
								RankPercent *float64 `json:"rankPercent"`
							} `json:"characters"`
						} `json:"roles"`
					} `json:"data"`
				} `json:"rankings"`
			} `json:"report"`
		} `json:"reportData"`
	}
	if err := c.Into(qReportRankings, map[string]any{"c": code, "f": fights, "m": metric}, ttl(24*time.Hour), &r); err != nil {
		return nil, err
	}
	var out []KillParses
	for _, f := range r.ReportData.Report.Rankings.Data {
		k := KillParses{FightID: f.FightID, Encounter: f.Encounter, Duration: f.Duration}
		for _, role := range []string{"tanks", "healers", "dps"} {
			for _, p := range f.Roles[role].Characters {
				k.Players = append(k.Players, RaidParse{p.Name, p.Class, p.Spec, role, p.Amount, p.RankPercent})
			}
		}
		out = append(out, k)
	}
	return out, nil
}
