package analysis

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/wcl"
)

var RoleKeys = []string{"tanks", "healers", "dps"}

var roleName = map[string]string{"tanks": "tank", "healers": "healer", "dps": "dps"}

type Death struct {
	T    float64 `json:"t"`
	Name string  `json:"name"`
	Role string  `json:"role,omitempty"`
	KB   *string `json:"kb"` // killing blow ability
}

type TakenAbility struct {
	PS      float64            `json:"ps"`
	Total   float64            `json:"total"`
	Players map[string]float64 `json:"players"`
	order   []string
}

// PullProfile is one boss pull of a whole raid.
type PullProfile struct {
	Code        string                   `json:"code"`
	FightID     int                      `json:"fight_id"`
	Kill        bool                     `json:"kill"`
	BossPct     *float64                 `json:"boss_pct"`
	Duration    float64                  `json:"duration"`
	Size        int                      `json:"size"`
	Comp        map[string][]string      `json:"comp"`
	Role        map[string]string        `json:"role"`
	RaidDPS     float64                  `json:"raid_dps"`
	BossDmg     float64                  `json:"boss_dmg"`
	BossDPS     float64                  `json:"boss_dps"`
	EnemyDmg    map[string]float64       `json:"enemy_dmg"`
	RaidHPS     float64                  `json:"raid_hps"`
	OverhealPct float64                  `json:"overheal_pct"`
	TakenPS     float64                  `json:"taken_ps"`
	Taken       map[string]*TakenAbility `json:"taken"`
	Deaths      []Death                  `json:"deaths"`
	EnemyCasts  map[string][]float64     `json:"enemy_casts"`
	PlayerDPS   map[string]float64       `json:"player_dps"`
}

func secs(f data.Fight, ts int64) float64 { return data.Round1(float64(ts-f.StartTime) / 1000) }

func BuildPullProfile(raw *data.Pull, bossName string) PullProfile {
	f, t := raw.Fight, raw.T
	dur := f.Seconds()
	ab := map[int]string{}
	for _, a := range t.MasterData.Abilities {
		ab[a.GameID] = a.Name
	}
	actors := map[int]data.Actor{}
	for _, a := range t.MasterData.Actors {
		actors[a.ID] = a
	}
	pdd := t.PD.Data.PlayerDetails
	role := map[string]string{}
	comp := map[string][]string{}
	for _, rk := range RoleKeys {
		comp[rk] = []string{}
		for _, p := range pdd[rk] {
			role[p.Name] = roleName[rk]
			spec := ""
			if len(p.Specs) > 0 {
				spec = p.Specs[0].Spec
			}
			comp[rk] = append(comp[rk], fmt.Sprintf("%s (%s %s)", p.Name, spec, p.Type))
		}
	}

	players := map[string]float64{}
	nPlayers, raidDmg := 0, 0.0
	for _, e := range t.Done.Data.Entries {
		raidDmg += e.Total
		if e.Type != "Pet" && e.Type != "NPC" {
			nPlayers++
			players[e.Name] = e.Total / dur
		}
	}
	raidHeal, raidOH := 0.0, 0.0
	for _, e := range t.Heal.Data.Entries {
		raidHeal += e.Total
		raidOH += e.Overheal
	}

	enemies := append([]data.Entry(nil), t.EnemyTaken.Data.Entries...)
	sort.SliceStable(enemies, func(i, j int) bool { return enemies[i].Total > enemies[j].Total })
	var boss *data.Entry
	for i := range enemies {
		if enemies[i].Name == bossName {
			boss = &enemies[i]
			break
		}
	}
	if boss == nil && len(enemies) > 0 {
		boss = &enemies[0]
	}
	enemyDmg := map[string]float64{}
	for _, e := range enemies {
		enemyDmg[e.Name] = e.Total
	}

	taken := map[string]*TakenAbility{}
	takenTotal := 0.0
	for _, e := range t.Taken.Data.Entries {
		for _, a := range e.Abilities {
			ta, ok := taken[a.Name]
			if !ok {
				ta = &TakenAbility{Players: map[string]float64{}}
				taken[a.Name] = ta
			}
			if _, seen := ta.Players[e.Name]; !seen {
				ta.order = append(ta.order, e.Name)
			}
			ta.Total += a.Total
			ta.Players[e.Name] += a.Total
			takenTotal += a.Total
		}
	}
	for _, ta := range taken {
		ta.PS = ta.Total / dur
	}

	deaths := []Death{}
	for _, d := range t.Deaths.Data.Entries {
		r, ok := role[d.Name]
		if !ok {
			r = "?"
		}
		deaths = append(deaths, Death{T: secs(f, d.Timestamp), Name: d.Name, Role: r, KB: kbName(d)})
	}
	sort.SliceStable(deaths, func(i, j int) bool { return deaths[i].T < deaths[j].T })

	casts := map[string][]float64{}
	for _, e := range raw.EnemyCasts {
		if e.Type != "cast" && e.Type != "begincast" {
			continue
		}
		name, ok := ab[e.AbilityGameID]
		if !ok {
			name = strconv.Itoa(e.AbilityGameID)
		}
		src := "?"
		if a, ok := actors[e.SourceID]; ok {
			src = a.Name
		}
		k := fmt.Sprintf("%s (%s)", name, src)
		casts[k] = append(casts[k], secs(f, e.Timestamp))
	}
	for k, v := range casts {
		casts[k] = uniqSorted(v)
	}

	p := PullProfile{
		Code: raw.Code, FightID: f.ID, Kill: f.Killed(), BossPct: f.BossPercentage, Duration: dur, Size: nPlayers,
		Comp: comp, Role: role, RaidDPS: raidDmg / dur, EnemyDmg: enemyDmg, RaidHPS: raidHeal / dur,
		TakenPS: takenTotal / dur, Taken: taken, Deaths: deaths, EnemyCasts: casts, PlayerDPS: players,
	}
	if boss != nil {
		p.BossDmg, p.BossDPS = boss.Total, boss.Total/dur
	}
	if raidHeal != 0 {
		p.OverhealPct = 100 * raidOH / (raidHeal + raidOH)
	}
	return p
}

func kbName(d data.Entry) *string {
	if d.KillingBlow == nil || d.KillingBlow.Name == "" {
		return nil
	}
	s := d.KillingBlow.Name
	return &s
}

func uniqSorted(v []float64) []float64 {
	sort.Float64s(v)
	out := v[:0]
	for i, x := range v {
		if i == 0 || x != v[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// ---------------------------------------------------------------- the night

type NightRow struct {
	N        int      `json:"n"`
	FightID  int      `json:"fight_id"`
	Kill     bool     `json:"kill"`
	BossPct  *float64 `json:"boss_pct"`
	Duration float64  `json:"duration"`
	RaidDPS  float64  `json:"raid_dps"`
	Deaths   []Death  `json:"deaths"`
}

// Night gives one row per pull of a boss in a report (pulls under 15 s are resets).
func Night(c *wcl.Client, code string, enc data.Encounter) ([]NightRow, error) {
	meta, err := data.ReportMetaOf(c, code, false)
	if err != nil {
		return nil, err
	}
	var rows []NightRow
	for _, f := range meta.Fights {
		if f.EncounterID != enc.ID {
			continue
		}
		dur := f.Seconds()
		if dur < 15 {
			continue
		}
		lp, err := data.GetLightPull(c, code, f.ID)
		if err != nil {
			return nil, err
		}
		var deaths []Death
		for _, d := range lp.Deaths.Data.Entries {
			deaths = append(deaths, Death{T: secs(f, d.Timestamp), Name: d.Name, KB: kbName(d)})
		}
		// Python sorts (t, name, kb) tuples
		sort.SliceStable(deaths, func(i, j int) bool {
			if deaths[i].T != deaths[j].T {
				return deaths[i].T < deaths[j].T
			}
			return deaths[i].Name < deaths[j].Name
		})
		dmg := 0.0
		for _, e := range lp.Done.Data.Entries {
			dmg += e.Total
		}
		if deaths == nil {
			deaths = []Death{}
		}
		rows = append(rows, NightRow{N: len(rows) + 1, FightID: f.ID, Kill: f.Killed(), BossPct: f.BossPercentage,
			Duration: dur, RaidDPS: dmg / dur, Deaths: deaths})
	}
	return rows, nil
}

// ---------------------------------------------------------------- timeline

type TimelineRow struct {
	T       float64  `json:"t"`
	DTPS    float64  `json:"dtps"`
	HPS     float64  `json:"hps"`
	BossDPS float64  `json:"boss_dps"`
	BossPct *float64 `json:"boss_pct"`
}

// Timeline makes 15-second rows with an estimated boss HP, and healer mana per row.
func Timeline(raw *data.Pull, bossName string, bossHP float64) ([]TimelineRow, map[string][]*int) {
	const step = 15.0
	f := raw.Fight
	dur := f.Seconds()
	nb := int(dur/step) + 1
	bossIDs := map[int]bool{}
	for _, a := range raw.T.MasterData.Actors {
		if a.Name == bossName {
			bossIDs[a.ID] = true
		}
	}
	taken, heal, bossd := make([]float64, nb), make([]float64, nb), make([]float64, nb)
	bin := func(ts int64) int {
		i := int(secs(f, ts) / step)
		if i < 0 {
			i = 0
		}
		if i >= nb {
			i = nb - 1
		}
		return i
	}
	for _, e := range raw.TakenEv {
		if e.Type == "damage" {
			taken[bin(e.Timestamp)] += e.Amount + e.Absorbed
		}
	}
	for _, e := range raw.HealEv {
		if e.Type == "heal" {
			heal[bin(e.Timestamp)] += e.Amount
		}
	}
	for _, e := range raw.DoneEv {
		if e.Type == "damage" && bossIDs[e.TargetID] {
			bossd[bin(e.Timestamp)] += e.Amount + e.Absorbed
		}
	}
	var rows []TimelineRow
	cum := 0.0
	for i := 0; i < nb; i++ {
		cum += bossd[i]
		r := TimelineRow{T: float64(i) * step, DTPS: taken[i] / step, HPS: heal[i] / step, BossDPS: bossd[i] / step}
		if bossHP != 0 {
			r.BossPct = ptr(max(0.0, 100*(1-cum/bossHP)))
		}
		rows = append(rows, r)
	}
	mana := map[string][]*int{}
	for _, h := range raw.ManaOrder {
		pts := raw.Mana[h]
		col := make([]*int, len(rows))
		for i, r := range rows {
			for j := len(pts) - 1; j >= 0; j-- {
				if pts[j].T <= r.T+step {
					v := pts[j].Pct
					col[i] = &v
					break
				}
			}
		}
		mana[h] = col
	}
	return rows, mana
}

// ---------------------------------------------------------------- compare with kills

type TakenRow struct {
	Ability    string             `json:"ability"`
	Us         float64            `json:"us"`
	Ref        float64            `json:"ref"`
	Ratio      *float64           `json:"ratio"`
	RefPresent float64            `json:"ref_present"`
	Extra      float64            `json:"extra"`
	Players    map[string]float64 `json:"players"`
	order      []string
}

type TimingRow struct {
	Cast     string  `json:"cast"`
	UsFirst  float64 `json:"us_first"`
	RefFirst float64 `json:"ref_first"`
	UsCount  int     `json:"us_count"`
	RefCount float64 `json:"ref_count"`
}

type RefInfo struct {
	Guild    string  `json:"guild"`
	Code     string  `json:"code"`
	FightID  int     `json:"fight_id"`
	Duration float64 `json:"duration"`
	Deaths   *int    `json:"deaths"`
	Comp     string  `json:"comp"`
}

type KillComparison struct {
	N        int                `json:"n"`
	Duration float64            `json:"duration"`
	BossHP   float64            `json:"boss_hp"`
	BossDPS  float64            `json:"boss_dps"`
	RaidDPS  float64            `json:"raid_dps"`
	RaidHPS  float64            `json:"raid_hps"`
	TakenPS  float64            `json:"taken_ps"`
	Deaths   float64            `json:"deaths"`
	Comp     map[string]float64 `json:"comp"`
	Taken    []TakenRow         `json:"taken"`
	Timing   []TimingRow        `json:"timing"`
	OnlyUs   []string           `json:"only_us"`
	Refs     []RefInfo          `json:"refs"`
}

func CompareToKills(us PullProfile, refs []PullProfile) KillComparison {
	med := func(get func(PullProfile) float64) float64 {
		var v []float64
		for _, r := range refs {
			v = append(v, get(r))
		}
		return Median(v)
	}
	out := KillComparison{N: len(refs)}
	out.Duration = med(func(r PullProfile) float64 { return r.Duration })
	out.BossHP = med(func(r PullProfile) float64 { return r.BossDmg })
	out.BossDPS = med(func(r PullProfile) float64 { return r.BossDPS })
	out.RaidDPS = med(func(r PullProfile) float64 { return r.RaidDPS })
	out.RaidHPS = med(func(r PullProfile) float64 { return r.RaidHPS })
	out.TakenPS = med(func(r PullProfile) float64 { return r.TakenPS })
	out.Deaths = med(func(r PullProfile) float64 { return float64(len(r.Deaths)) })
	out.Comp = map[string]float64{}
	for _, rk := range RoleKeys {
		out.Comp[rk] = med(func(r PullProfile) float64 { return float64(len(r.Comp[rk])) })
	}

	sets := []map[string]*TakenAbility{us.Taken}
	for _, r := range refs {
		sets = append(sets, r.Taken)
	}
	for _, a := range sortedKeys(sets...) {
		var refPS []float64
		present := 0
		for _, r := range refs {
			v := 0.0
			if ta := r.Taken[a]; ta != nil {
				v = ta.PS
			}
			refPS = append(refPS, v)
			if v != 0 {
				present++
			}
		}
		mine := 0.0
		players := map[string]float64{}
		var order []string
		if ta := us.Taken[a]; ta != nil {
			mine, players, order = ta.PS, ta.Players, ta.order
		}
		m := Median(refPS)
		if mine < 5 && m < 5 {
			continue
		}
		row := TakenRow{Ability: a, Us: mine, Ref: m, RefPresent: float64(present) / float64(len(refs)),
			Extra: mine - m, Players: players, order: order}
		if m != 0 {
			row.Ratio = ptr(mine / m)
		}
		out.Taken = append(out.Taken, row)
	}
	sort.SliceStable(out.Taken, func(i, j int) bool { return out.Taken[i].Extra > out.Taken[j].Extra })

	for _, k := range sortedKeys(us.EnemyCasts) {
		ts := us.EnemyCasts[k]
		var firsts, counts []float64
		for _, r := range refs {
			if v := r.EnemyCasts[k]; len(v) > 0 {
				firsts = append(firsts, v[0])
			}
			counts = append(counts, float64(len(r.EnemyCasts[k])))
		}
		if len(firsts) > 0 {
			out.Timing = append(out.Timing, TimingRow{Cast: k, UsFirst: ts[0], RefFirst: Median(firsts), UsCount: len(ts), RefCount: Median(counts)})
		}
	}
	sort.SliceStable(out.Timing, func(i, j int) bool { return out.Timing[i].RefFirst < out.Timing[j].RefFirst })
	out.OnlyUs = []string{}
	for _, k := range sortedKeys(us.EnemyCasts) {
		seen := false
		for _, r := range refs {
			if len(r.EnemyCasts[k]) > 0 {
				seen = true
				break
			}
		}
		if !seen {
			out.OnlyUs = append(out.OnlyUs, k)
		}
	}
	return out
}

// TopPlayers gives the n players with most damage taken from one ability, highest first.
func (r TakenRow) TopPlayers(n int) []string { return topN(r.Players, r.order, n) }

func topN(m map[string]float64, order []string, n int) []string {
	keys := append([]string(nil), order...)
	if len(keys) != len(m) {
		keys = sortedKeys(m)
	}
	sort.SliceStable(keys, func(i, j int) bool { return m[keys[i]] > m[keys[j]] })
	if len(keys) > n {
		keys = keys[:n]
	}
	return keys
}

// ---------------------------------------------------------------- fight findings

// K formats a number as "1.2k" from 1000 up.
func K(v float64) string {
	if v >= 1000 || v <= -1000 {
		return fmt.Sprintf("%.1fk", v/1000)
	}
	return fmt.Sprintf("%.0f", v)
}

// counter keeps first-seen order for ties, like Python's Counter.most_common.
type counter struct {
	keys []string
	n    map[string]int
}

func (c *counter) add(k string) {
	if c.n == nil {
		c.n = map[string]int{}
	}
	if _, ok := c.n[k]; !ok {
		c.keys = append(c.keys, k)
	}
	c.n[k]++
}

func (c *counter) mostCommon(n int) []string {
	keys := append([]string(nil), c.keys...)
	sort.SliceStable(keys, func(i, j int) bool { return c.n[keys[i]] > c.n[keys[j]] })
	if n > 0 && len(keys) > n {
		keys = keys[:n]
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = fmt.Sprintf("%s ×%d", k, c.n[k])
	}
	return out
}

func FightFindings(us PullProfile, cmp KillComparison, tl []TimelineRow, mana map[string][]*int, manaOrder []string, rows []NightRow) []Finding {
	var out []Finding
	add := func(kind, subject, text string) { out = append(out, Finding{Kind: kind, Subject: subject, Text: text}) }
	hp := cmp.BossHP
	if hp != 0 && us.BossDPS != 0 {
		need := hp / us.BossDPS
		add("pace", "Pace", fmt.Sprintf("**Pace:** your raid did %s/s to the boss; kills average %s/s. "+
			"At your rate the boss (≈%s HP, from kill logs) takes about %s with nobody dying; kills take %s.",
			K(us.BossDPS), K(cmp.BossDPS), K(hp), FmtS(need), FmtS(cmp.Duration)))
	}
	base := cmp.TakenPS
	if base == 0 {
		base = 1
	}
	for i, r := range cmp.Taken {
		if i >= 6 {
			break
		}
		if r.Extra < 0.05*base {
			continue
		}
		var who []string
		for _, n := range r.TopPlayers(4) {
			who = append(who, fmt.Sprintf("%s %s", n, K(r.Players[n])))
		}
		if r.RefPresent < 0.4 {
			add("damage_taken", r.Ability, fmt.Sprintf("**%s:** %s/s here, but only %.0f%% of kills take it at all (likely avoidable). Hit hardest: %s.",
				r.Ability, K(r.Us), r.RefPresent*100, strings.Join(who, ", ")))
		} else {
			ratio := "n/a"
			if r.Ratio != nil && *r.Ratio != 0 {
				ratio = fmt.Sprintf("%.1f×", *r.Ratio)
			}
			add("damage_taken", r.Ability, fmt.Sprintf("**%s:** %s/s vs %s/s in kills (%s). Hit hardest: %s.",
				r.Ability, K(r.Us), K(r.Ref), ratio, strings.Join(who, ", ")))
		}
	}
	var late []string
	for _, r := range cmp.Timing {
		if r.RefFirst >= 60 && r.UsFirst-r.RefFirst >= 8 && len(late) < 4 {
			late = append(late, fmt.Sprintf("%s at %s vs %s in kills (+%.0fs)", r.Cast, FmtS(r.UsFirst), FmtS(r.RefFirst), r.UsFirst-r.RefFirst))
		}
	}
	if len(late) > 0 {
		add("phase_pace", "Phase pace", "**Phase pace:** "+strings.Join(late, "; ")+".")
	}
	if len(us.Deaths) > 0 {
		first := us.Deaths[0]
		kb := "unknown"
		if first.KB != nil {
			kb = *first.KB
		}
		add("death", "Deaths", fmt.Sprintf("**Deaths:** first death at %s (%s, %s, %s); %d deaths this pull vs %.0f in a typical kill.",
			FmtS(first.T), first.Name, first.Role, kb, len(us.Deaths), cmp.Deaths))
	}
	if cmp.RaidHPS != 0 && us.RaidHPS < 0.85*cmp.RaidHPS {
		add("healing", "Healing", fmt.Sprintf("**Healing:** %s/s vs %s/s in kills.", K(us.RaidHPS), K(cmp.RaidHPS)))
	}
	for _, h := range manaOrder {
		for i, m := range mana[h] {
			if m != nil && *m <= 15 {
				add("mana", h, fmt.Sprintf("**Mana:** %s was at ≤15%% mana by %s.", h, FmtS(tl[i].T)))
				break
			}
		}
	}
	var diffs []string
	for _, rk := range RoleKeys {
		have := float64(len(us.Comp[rk]))
		if d := have - cmp.Comp[rk]; d >= 1 || d <= -1 {
			diffs = append(diffs, fmt.Sprintf("%s %d vs %.0f", rk, len(us.Comp[rk]), cmp.Comp[rk]))
		}
	}
	if len(diffs) > 0 {
		add("composition", "Composition", "**Composition** differs from typical kills: "+strings.Join(diffs, ", ")+".")
	}
	if len(rows) > 0 {
		var fb counter
		for _, r := range rows {
			if !r.Kill && len(r.Deaths) > 0 && r.Deaths[0].KB != nil {
				fb.add(*r.Deaths[0].KB)
			}
		}
		if len(fb.keys) > 0 {
			add("first_death", "First death", "**First death of each pull, all night:** "+strings.Join(fb.mostCommon(4), ", ")+".")
		}
	}
	if out == nil {
		out = []Finding{}
	}
	return out
}

// KillingBlows counts killing blows over all pulls, most common first.
func KillingBlows(rows []NightRow, n int) []string {
	var c counter
	for _, r := range rows {
		for _, d := range r.Deaths {
			if d.KB != nil {
				c.add(*d.KB)
			}
		}
	}
	return c.mostCommon(n)
}
