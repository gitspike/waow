package analysis

import (
	"regexp"
	"sort"
	"strconv"

	"github.com/gitspike/waow/internal/data"
)

type AbilityStat struct {
	Share float64  `json:"share"` // % of own damage or healing
	Crit  *float64 `json:"crit"`  // crit %, nil when no hits
}

// Profile is one player's performance in one fight, normalised by fight length.
type Profile struct {
	Name        string                 `json:"name"`
	Code        string                 `json:"code"`
	FightID     int                    `json:"fight_id"`
	Boss        string                 `json:"boss"`
	Size        *int                   `json:"size"`
	Duration    float64                `json:"duration"`
	Amount      float64                `json:"amount"` // DPS or HPS
	ActivePct   float64                `json:"active_pct"`
	Ilvl        *float64               `json:"ilvl"`
	RaidRank    *int                   `json:"raid_rank"`
	RaidPlayers int                    `json:"raid_players"`
	Abilities   map[string]AbilityStat `json:"abilities"`
	CPM         map[string]float64     `json:"cpm"`
	Casts       map[string]int         `json:"casts"`
	Timeline    map[string][]float64   `json:"timeline"` // cast times in seconds
	Buffs       map[string]float64     `json:"buffs"`    // uptime %
	TakenPS     float64                `json:"taken_ps"`
	TakenBy     map[string]float64     `json:"taken_by"`
	Deaths      []int                  `json:"deaths"`            // seconds into the fight
	Partial     bool                   `json:"partial,omitempty"` // damage taken and deaths were not read
}

// Some logs add the rank to the spell name ("Cleave (Rank 5)"), others do not.
var rankRe = regexp.MustCompile(` \(Rank \d+\)$`)

func abilityName(s string) string { return rankRe.ReplaceAllString(s, "") }

func BuildProfile(raw *data.PlayerFight) Profile {
	f := raw.Fight
	dur := f.Seconds()
	t := raw.Tables
	sid, name := raw.SourceID, raw.Name
	abNames := map[int]string{}
	for _, a := range t.MasterData.Abilities {
		abNames[a.GameID] = abilityName(a.Name)
	}

	var meAll *data.Entry
	var players []data.Entry
	for i, e := range t.All.Data.Entries {
		if e.ID == sid && meAll == nil {
			meAll = &t.All.Data.Entries[i]
		}
		if e.Type != "Pet" && e.Type != "NPC" {
			players = append(players, e)
		}
	}
	sort.SliceStable(players, func(i, j int) bool { return players[i].Total > players[j].Total })
	var raidRank *int
	for i, e := range players {
		if e.ID == sid {
			r := i + 1
			raidRank = &r
			break
		}
	}
	total, active := 0.0, 0.0
	var ilvl *float64
	if meAll != nil {
		total, active, ilvl = meAll.Total, meAll.ActiveTime, meAll.ItemLevel
	}

	type acc struct{ amount, hits, crits float64 }
	abil := map[string]*acc{}
	var order []string
	for _, e := range t.Mine.Data.Entries {
		n := abilityName(e.Name)
		a, ok := abil[n]
		if !ok {
			a = &acc{}
			abil[n] = a
			order = append(order, n)
		}
		a.amount += e.Total
		a.hits += e.HitCount
		a.crits += e.CritHitCount
	}
	own := 0.0
	for _, a := range abil {
		own += a.amount
	}
	if own == 0 {
		own = 1
	}
	abilities := map[string]AbilityStat{}
	for _, n := range order {
		a := abil[n]
		st := AbilityStat{Share: 100 * a.amount / own}
		if a.hits != 0 {
			st.Crit = ptr(100 * a.crits / a.hits)
		}
		abilities[n] = st
	}

	casts := map[string]int{}
	for _, e := range t.Casts.Data.Entries {
		casts[abilityName(e.Name)] += int(e.Total)
	}
	cpm := map[string]float64{}
	for n, c := range casts {
		cpm[n] = float64(c) / dur * 60
	}

	timeline := map[string][]float64{}
	for _, e := range raw.CastEvents {
		if e.Type == "cast" && e.SourceID == sid {
			n, ok := abNames[e.AbilityGameID]
			if !ok {
				n = strconv.Itoa(e.AbilityGameID)
			}
			timeline[n] = append(timeline[n], data.Round1(float64(e.Timestamp-f.StartTime)/1000))
		}
	}

	tt := t.Buffs.Data.TotalTime
	if tt == 0 {
		tt = float64(f.EndTime - f.StartTime)
	}
	buffs := map[string]float64{}
	for _, a := range t.Buffs.Data.Auras {
		v := 100 * a.TotalUptime / tt
		n := abilityName(a.Name)
		if old, ok := buffs[n]; !ok || v > old {
			buffs[n] = v
		}
	}

	taken := 0.0
	takenBy := map[string]float64{}
	for _, e := range t.Taken.Data.Entries {
		taken += e.Total
		takenBy[e.Name] = e.Total
	}
	deaths := []int{}
	for _, d := range t.Deaths.Data.Entries {
		if d.Name == name {
			deaths = append(deaths, data.RoundInt(float64(d.Timestamp-f.StartTime)/1000))
		}
	}
	activePct := 0.0
	if dur != 0 {
		activePct = 100 * active / 1000 / dur
	}
	return Profile{
		Name: name, Code: raw.Code, FightID: f.ID, Boss: f.Name, Size: f.Size,
		Duration: dur, Amount: total / dur, ActivePct: activePct, Ilvl: ilvl,
		RaidRank: raidRank, RaidPlayers: len(players),
		Abilities: abilities, CPM: cpm, Casts: casts, Timeline: timeline,
		Buffs: buffs, TakenPS: taken / dur, TakenBy: takenBy, Deaths: deaths, Partial: raw.Partial,
	}
}
