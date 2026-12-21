// Package data holds the Warcraft Logs queries: characters, rankings, reports and pulls.
//
// The variable maps use the same keys and value types as the Python tool, so cache keys match.
package data

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gitspike/waow/internal/flavor"
	"github.com/gitspike/waow/internal/wcl"
)

const LiveTTL = 60 * time.Second // fight list of a report that may still be live-logged

func ttl(d time.Duration) *wcl.Opts { return &wcl.Opts{TTL: d} }

func GetPoints(c *wcl.Client) (Points, error) {
	var r struct {
		RateLimitData Points `json:"rateLimitData"`
	}
	err := c.Into(qPoints, nil, ttl(wcl.Skip), &r)
	return r.RateLimitData, err
}

func GameClasses(c *wcl.Client) (map[int]Class, error) {
	var r struct {
		GameData struct {
			Classes []Class `json:"classes"`
		} `json:"gameData"`
	}
	if err := c.Into(qGameClasses, nil, ttl(7*wcl.Day), &r); err != nil {
		return nil, err
	}
	out := map[int]Class{}
	for _, cl := range r.GameData.Classes {
		out[cl.ID] = cl
	}
	return out, nil
}

func Zones(c *wcl.Client) ([]Zone, error) {
	var r struct {
		WorldData struct {
			Zones []Zone `json:"zones"`
		} `json:"worldData"`
	}
	err := c.Into(qZones, nil, ttl(wcl.Day), &r)
	return r.WorldData.Zones, err
}

// FindEncounter does a case-insensitive partial match on the boss name. An exact match wins.
func FindEncounter(c *wcl.Client, name string) (Encounter, Zone, error) {
	zs, err := Zones(c)
	if err != nil {
		return Encounter{}, Zone{}, err
	}
	n := strings.ToLower(name)
	var hits []struct {
		e Encounter
		z Zone
	}
	for _, z := range zs {
		for _, e := range z.Encounters {
			if strings.Contains(strings.ToLower(e.Name), n) {
				hits = append(hits, struct {
					e Encounter
					z Zone
				}{e, z})
			}
		}
	}
	if len(hits) == 0 {
		return Encounter{}, Zone{}, wcl.Errorf("No boss matching '%s'", name)
	}
	for _, h := range hits {
		if strings.ToLower(h.e.Name) == n {
			return h.e, h.z, nil
		}
	}
	return hits[0].e, hits[0].z, nil
}

func FindZone(c *wcl.Client, name string) (Zone, error) {
	zs, err := Zones(c)
	if err != nil {
		return Zone{}, err
	}
	for _, z := range zs {
		if strings.Contains(strings.ToLower(z.Name), strings.ToLower(name)) {
			return z, nil
		}
	}
	return Zone{}, wcl.Errorf("No zone matching '%s'", name)
}

func FindCharacter(c *wcl.Client, name, server, region string) (Character, error) {
	var r struct {
		CharacterData struct {
			Character *Character `json:"character"`
		} `json:"characterData"`
	}
	if err := c.Into(qFindCharacter, map[string]any{"n": name, "s": server, "r": region}, ttl(wcl.Day), &r); err != nil {
		return Character{}, err
	}
	ch := r.CharacterData.Character
	if ch == nil {
		return Character{}, wcl.Errorf("Character '%s' not found on %s/%s", name, region, server)
	}
	cls, err := GameClasses(c)
	if err != nil {
		return Character{}, err
	}
	ch.ClassName = cls[ch.ClassID].Name
	return *ch, nil
}

func CharacterZoneRankings(c *wcl.Client, charID, zoneID int, metric string) (ZoneRankings, error) {
	var r struct {
		CharacterData struct {
			Character struct {
				ZoneRankings ZoneRankings `json:"zoneRankings"`
			} `json:"character"`
		} `json:"characterData"`
	}
	err := c.Into(qZoneRankings, map[string]any{"id": charID, "z": zoneID, "m": metric}, ttl(2*wcl.Hour), &r)
	return r.CharacterData.Character.ZoneRankings, err
}

// CharacterKills gives all of the character's ranked kills of one boss.
func CharacterKills(c *wcl.Client, charID, encounterID int, metric string) ([]EncounterRank, error) {
	var r struct {
		CharacterData struct {
			Character struct {
				EncounterRankings struct {
					Ranks []EncounterRank `json:"ranks"`
				} `json:"encounterRankings"`
			} `json:"character"`
		} `json:"characterData"`
	}
	err := c.Into(qEncounterRankings, map[string]any{"id": charID, "e": encounterID, "m": metric}, ttl(2*wcl.Hour), &r)
	return r.CharacterData.Character.EncounterRankings.Ranks, err
}

// RankingFilter narrows rankings: raid difficulty, raid size, and partition (phase). Nil means
// the API default. When all are nil, the query is the same as the Python tool's.
type RankingFilter = flavor.Rankings

func filterSet(f RankingFilter) bool {
	return f.Difficulty != nil || f.Size != nil || f.Partition != nil
}

func intOrNil(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

const qTopRankingsFiltered = `query($e:Int!,$c:String,$s:String,$m:CharacterRankingMetricType,$p:Int,$d:Int,$z:Int,$pt:Int){worldData{encounter(id:$e){
      characterRankings(className:$c,specName:$s,metric:$m,page:$p,difficulty:$d,size:$z,partition:$pt)}}}`

func TopRankings(c *wcl.Client, encounterID int, className, spec, metric string, pages int, f RankingFilter) ([]CharacterRanking, error) {
	var out []CharacterRanking
	for p := 1; p <= pages; p++ {
		q, vars := qTopRankings, map[string]any{"e": encounterID, "c": className, "s": spec, "m": metric, "p": p}
		if filterSet(f) {
			q = qTopRankingsFiltered
			vars["d"], vars["z"], vars["pt"] = intOrNil(f.Difficulty), intOrNil(f.Size), intOrNil(f.Partition)
		}
		var r struct {
			WorldData struct {
				Encounter struct {
					CharacterRankings struct {
						Rankings     []CharacterRanking `json:"rankings"`
						HasMorePages bool               `json:"hasMorePages"`
					} `json:"characterRankings"`
				} `json:"encounter"`
			} `json:"worldData"`
		}
		if err := c.Into(q, vars, ttl(6*wcl.Hour), &r); err != nil {
			return nil, err
		}
		cr := r.WorldData.Encounter.CharacterRankings
		out = append(out, cr.Rankings...)
		if !cr.HasMorePages {
			break
		}
	}
	return out, nil
}

const qFightRankingsFiltered = `query($e:Int!,$m:FightRankingMetricType,$p:Int,$d:Int,$z:Int,$pt:Int){worldData{encounter(id:$e){fightRankings(metric:$m,page:$p,difficulty:$d,size:$z,partition:$pt)}}}`

// ReferenceKills gives the best whole-raid kills of a boss, by "execution" or "speed".
func ReferenceKills(c *wcl.Client, encounterID int, metric string, n int, f RankingFilter) ([]FightRanking, error) {
	q, vars := qFightRankings, map[string]any{"e": encounterID, "m": metric, "p": 1}
	if filterSet(f) {
		q = qFightRankingsFiltered
		vars["d"], vars["z"], vars["pt"] = intOrNil(f.Difficulty), intOrNil(f.Size), intOrNil(f.Partition)
	}
	var r struct {
		WorldData struct {
			Encounter struct {
				FightRankings struct {
					Rankings []FightRanking `json:"rankings"`
				} `json:"fightRankings"`
			} `json:"encounter"`
		} `json:"worldData"`
	}
	if err := c.Into(q, vars, ttl(6*wcl.Hour), &r); err != nil {
		return nil, err
	}
	rk := r.WorldData.Encounter.FightRankings.Rankings
	if len(rk) > n {
		rk = rk[:n]
	}
	return rk, nil
}

// ReportMetaOf gives title, fights and players of a report. A report can still grow while it
// is live-logged: if the cached copy was saved less than a day after the report's last event,
// re-read it when older than LiveTTL. refresh always re-reads (live watch).
func ReportMetaOf(c *wcl.Client, code string, refresh bool) (ReportMeta, error) {
	vars := map[string]any{"c": code}
	o := &wcl.Opts{TTL: wcl.Forever, Refresh: refresh}
	if !refresh {
		path := c.CachePath(qReportMeta, vars)
		if st, err := os.Stat(path); err == nil {
			var cached struct {
				ReportData struct {
					Report ReportMeta `json:"report"`
				} `json:"reportData"`
			}
			if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &cached) == nil {
				end := time.UnixMilli(cached.ReportData.Report.EndTime)
				if st.ModTime().Sub(end) < 24*time.Hour {
					o.TTL = LiveTTL
				}
			}
		}
	}
	var r struct {
		ReportData struct {
			Report *ReportMeta `json:"report"`
		} `json:"reportData"`
	}
	if err := c.Into(qReportMeta, vars, o, &r); err != nil {
		return ReportMeta{}, err
	}
	if r.ReportData.Report == nil {
		return ReportMeta{}, wcl.Errorf("Report %s not found (private, deleted, or on another Warcraft Logs site)", code)
	}
	return *r.ReportData.Report, nil
}

func (m ReportMeta) FightByID(id int) (Fight, bool) {
	for _, f := range m.Fights {
		if f.ID == id {
			return f, true
		}
	}
	return Fight{}, false
}

// GetPlayerFight gives everything needed to profile one player in one fight. Cached forever.
func GetPlayerFight(c *wcl.Client, code string, fightID int, name, metric string) (*PlayerFight, error) {
	meta, err := ReportMetaOf(c, code, false)
	if err != nil {
		return nil, err
	}
	fight, ok := meta.FightByID(fightID)
	if !ok {
		return nil, wcl.Errorf("Fight %d not in report %s", fightID, code)
	}
	sid := -1
	for _, a := range meta.MasterData.Actors {
		if a.Name == name {
			sid = a.ID
			break
		}
	}
	if sid < 0 {
		return nil, wcl.Errorf("%s not in report %s", name, code)
	}
	outType := "DamageDone"
	if metric == "hps" {
		outType = "Healing"
	}
	var r struct {
		ReportData struct {
			Report PlayerFightTables `json:"report"`
		} `json:"reportData"`
	}
	if err := c.Into(qPlayerFight(outType), map[string]any{"c": code, "f": []int{fightID}, "s": sid}, nil, &r); err != nil {
		return nil, err
	}
	var events []Event
	for cur := &fight.StartTime; cur != nil; {
		var p struct {
			ReportData struct {
				Report struct {
					Events eventsPage `json:"events"`
				} `json:"report"`
			} `json:"reportData"`
		}
		vars := map[string]any{"c": code, "f": []int{fightID}, "s": sid, "st": *cur, "et": fight.EndTime}
		if err := c.Into(qPlayerCastEvents, vars, nil, &p); err != nil {
			return nil, err
		}
		events = append(events, p.ReportData.Report.Events.Data...)
		cur = p.ReportData.Report.Events.NextPageTimestamp
	}
	return &PlayerFight{Code: code, Fight: fight, Name: name, SourceID: sid, Metric: metric, Tables: r.ReportData.Report, CastEvents: events}, nil
}

// Events reads all events of one type in a time range, page by page.
func Events(c *wcl.Client, code string, fid int, st, et int64, dtype, hostility string, source *int, resources bool) ([]Event, error) {
	var out []Event
	for cur := &st; cur != nil; {
		var p struct {
			ReportData struct {
				Report struct {
					Events eventsPage `json:"events"`
				} `json:"report"`
			} `json:"reportData"`
		}
		vars := map[string]any{"c": code, "f": []int{fid}, "dt": dtype, "h": hostility, "s": intOrNil(source),
			"st": *cur, "et": et, "r": resources}
		if err := c.Into(qEvents, vars, nil, &p); err != nil {
			return nil, err
		}
		out = append(out, p.ReportData.Report.Events.Data...)
		cur = p.ReportData.Report.Events.NextPageTimestamp
	}
	return out, nil
}

func GetLightPull(c *wcl.Client, code string, fid int) (LightPull, error) {
	var r struct {
		ReportData struct {
			Report LightPull `json:"report"`
		} `json:"reportData"`
	}
	err := c.Into(qLightPull, map[string]any{"c": code, "f": []int{fid}}, nil, &r)
	return r.ReportData.Report, err
}

// GetPull reads one pull in depth. timeline adds damage, healing and healer mana events.
func GetPull(c *wcl.Client, code string, fid int, timeline bool) (*Pull, error) {
	meta, err := ReportMetaOf(c, code, false)
	if err != nil {
		return nil, err
	}
	f, ok := meta.FightByID(fid)
	if !ok {
		return nil, wcl.Errorf("Fight %d not in report %s", fid, code)
	}
	var r struct {
		ReportData struct {
			Report PullTables `json:"report"`
		} `json:"reportData"`
	}
	if err := c.Into(qDeepPull, map[string]any{"c": code, "f": []int{fid}}, nil, &r); err != nil {
		return nil, err
	}
	p := &Pull{Code: code, Fight: f, T: r.ReportData.Report}
	if p.EnemyCasts, err = Events(c, code, fid, f.StartTime, f.EndTime, "Casts", "Enemies", nil, false); err != nil {
		return nil, err
	}
	if !timeline {
		return p, nil
	}
	if p.TakenEv, err = Events(c, code, fid, f.StartTime, f.EndTime, "DamageTaken", "Friendlies", nil, false); err != nil {
		return nil, err
	}
	if p.HealEv, err = Events(c, code, fid, f.StartTime, f.EndTime, "Healing", "Friendlies", nil, false); err != nil {
		return nil, err
	}
	if p.DoneEv, err = Events(c, code, fid, f.StartTime, f.EndTime, "DamageDone", "Friendlies", nil, false); err != nil {
		return nil, err
	}
	p.Mana = map[string][]ManaPoint{}
	for _, h := range p.T.PD.Data.PlayerDetails["healers"] {
		id := h.ID
		ev, err := Events(c, code, fid, f.StartTime, f.EndTime, "Casts", "Friendlies", &id, true)
		if err != nil {
			return nil, err
		}
		var pts []ManaPoint
		for _, e := range ev {
			if e.SourceID == h.ID && len(e.ClassResources) > 0 && e.ClassResources[0].Max != 0 {
				pts = append(pts, ManaPoint{T: Round1(float64(e.Timestamp-f.StartTime) / 1000),
					Pct: RoundInt(100 * e.ClassResources[0].Amount / e.ClassResources[0].Max)})
			}
		}
		p.Mana[h.Name] = pts
		p.ManaOrder = append(p.ManaOrder, h.Name)
	}
	return p, nil
}

// ParseReport accepts a report code or a full Warcraft Logs link. It returns the code and the
// fight=N from the link (0 if none).
func ParseReport(s string) (string, int) {
	code := s
	if i := strings.Index(s, "reports/"); i >= 0 && len(s) >= i+8+16 {
		code = s[i+8 : i+8+16]
	}
	fid := 0
	if i := strings.Index(s, "fight="); i >= 0 {
		fmt.Sscanf(s[i+6:], "%d", &fid)
	}
	return code, fid
}
