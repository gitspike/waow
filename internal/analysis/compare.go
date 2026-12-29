package analysis

import (
	"fmt"
	"sort"
	"strings"
)

// Finding is one difference worth acting on. Text is Markdown (**bold** for the subject).
type Finding struct {
	Kind     string  `json:"kind"`     // cooldown, buff, rotation, active_time, death, damage_taken, pace, ...
	Subject  string  `json:"subject"`  // ability, buff or measure name
	Severity float64 `json:"severity"` // higher first; a hint, not a measured DPS gain
	Text     string  `json:"text"`
}

func (f Finding) Plain() string { return strings.ReplaceAll(f.Text, "**", "") }

type TopRef struct {
	Name     string  `json:"name"`
	Amount   float64 `json:"amount"`
	Duration float64 `json:"duration"`
	Code     string  `json:"code"`
	FightID  int     `json:"fight_id"`
}

// AbilityTakenRow is damage taken per second from one ability.
type AbilityTakenRow struct {
	Ability string  `json:"ability"`
	Me      float64 `json:"me"`
	Dist
}

type SourceRow struct {
	Ability string  `json:"ability"`
	Me      float64 `json:"me"`
	Dist
}

type CastRow struct {
	Ability string  `json:"ability"`
	Me      float64 `json:"me"` // casts per minute
	Dist
	MeUses       int       `json:"me_uses"`
	ExpectedUses float64   `json:"expected_uses"` // top median rate × your fight length
	MeFirst      *float64  `json:"me_first"`
	TopFirst     *float64  `json:"top_first"`
	MeTimes      []float64 `json:"me_times"`
}

type BuffRow struct {
	Buff  string  `json:"buff"`
	Me    float64 `json:"me"`
	Owner string  `json:"owner"` // self, raid, proc
	Dist
}

// Comparison is one player against the top players of the same class and spec.
type Comparison struct {
	Me       Profile  `json:"me"`
	N        int      `json:"n"`
	Tops     []TopRef `json:"tops"`
	Amount   Dist     `json:"amount"`
	Duration Dist     `json:"duration"`
	Active   Dist     `json:"active"`
	TakenPS  Dist     `json:"taken_ps"`
	// TakenBy is damage taken per second for each enemy ability, from the top players with
	// full data (NDefense).
	TakenBy   []AbilityTakenRow `json:"taken_by"`
	Ilvl      Dist              `json:"ilvl"`
	DeathsPct float64           `json:"deaths_pct"`
	// NDefense is the number of top players with damage taken and deaths. TakenPS and DeathsPct
	// use only these; 0 means they are unknown.
	NDefense  int         `json:"n_defense"`
	Sources   []SourceRow `json:"sources"`
	Rotation  []CastRow   `json:"rotation"`
	Cooldowns []CastRow   `json:"cooldowns"`
	Buffs     []BuffRow   `json:"buffs"`
	Findings  []Finding   `json:"findings"`
}

func collect(tops []Profile, get func(Profile) float64) []float64 {
	out := make([]float64, len(tops))
	for i, t := range tops {
		out[i] = get(t)
	}
	return out
}

func sortedKeys[V any](sets ...map[string]V) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range sets {
		for k := range m {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Compare compares me with the top players. words are the buff words of the flavor.
func Compare(me Profile, tops []Profile, words BuffWordSet) Comparison {
	n := len(tops)
	res := Comparison{Me: me, N: n}
	for _, t := range tops {
		res.Tops = append(res.Tops, TopRef{t.Name, t.Amount, t.Duration, t.Code, t.FightID})
	}
	res.Amount = dist(collect(tops, func(t Profile) float64 { return t.Amount }))
	res.Duration = dist(collect(tops, func(t Profile) float64 { return t.Duration }))
	res.Active = dist(collect(tops, func(t Profile) float64 { return t.ActivePct }))
	var full []Profile
	for _, t := range tops {
		if !t.Partial {
			full = append(full, t)
		}
	}
	res.NDefense = len(full)
	res.TakenPS = dist(collect(full, func(t Profile) float64 { return t.TakenPS }))
	if len(full) > 0 {
		sets := []map[string]float64{me.TakenBy}
		for _, t := range full {
			sets = append(sets, t.TakenBy)
		}
		for _, a := range sortedKeys(sets...) {
			res.TakenBy = append(res.TakenBy, AbilityTakenRow{a, perSecond(me.TakenBy[a], me.Duration),
				dist(collect(full, func(t Profile) float64 { return perSecond(t.TakenBy[a], t.Duration) }))})
		}
		sort.SliceStable(res.TakenBy, func(i, j int) bool {
			return max(res.TakenBy[i].Me, res.TakenBy[i].Median) > max(res.TakenBy[j].Me, res.TakenBy[j].Median)
		})
	}
	res.Ilvl = dist(collect(tops, func(t Profile) float64 {
		if t.Ilvl == nil {
			return 0
		}
		return *t.Ilvl
	}))
	died := 0
	for _, t := range full {
		if len(t.Deaths) > 0 {
			died++
		}
	}
	if len(full) > 0 {
		res.DeathsPct = float64(died) / float64(len(full))
	}

	// damage sources
	abSets := []map[string]AbilityStat{me.Abilities}
	for _, t := range tops {
		abSets = append(abSets, t.Abilities)
	}
	for _, a := range sortedKeys(abSets...) {
		d := dist(collect(tops, func(t Profile) float64 { return t.Abilities[a].Share }))
		mine := me.Abilities[a].Share
		if d.Median >= 2 || mine >= 2 {
			res.Sources = append(res.Sources, SourceRow{a, mine, d})
		}
	}
	sort.SliceStable(res.Sources, func(i, j int) bool { return res.Sources[i].Median > res.Sources[j].Median })

	// casts per minute: rotation abilities and cooldown-like abilities
	cpmSets := []map[string]float64{me.CPM}
	for _, t := range tops {
		cpmSets = append(cpmSets, t.CPM)
	}
	castNames := sortedKeys(cpmSets...)
	var rot, cds []CastRow
	for _, a := range castNames {
		d := dist(collect(tops, func(t Profile) float64 { return t.CPM[a] }))
		mine := me.CPM[a]
		var firsts []float64
		for _, t := range tops {
			if ts := t.Timeline[a]; len(ts) > 0 {
				firsts = append(firsts, ts[0])
			}
		}
		row := CastRow{Ability: a, Me: mine, Dist: d, MeUses: me.Casts[a],
			ExpectedUses: d.Median * me.Duration / 60, MeTimes: me.Timeline[a]}
		if row.MeTimes == nil {
			row.MeTimes = []float64{}
		}
		if ts := me.Timeline[a]; len(ts) > 0 {
			row.MeFirst = ptr(ts[0])
		}
		if len(firsts) > 0 {
			row.TopFirst = ptr(Median(firsts))
		}
		if max(d.Median, mine) < 0.05 {
			continue
		}
		if d.Median < 0.8 && mine < 0.8 {
			cds = append(cds, row)
		} else {
			rot = append(rot, row)
		}
	}
	sort.SliceStable(rot, func(i, j int) bool { return rot[i].Median > rot[j].Median })
	res.Rotation = rot
	for _, r := range cds {
		if r.Present >= 0.3 || r.MeUses != 0 {
			res.Cooldowns = append(res.Cooldowns, r)
		}
	}
	sort.SliceStable(res.Cooldowns, func(i, j int) bool { return res.Cooldowns[i].Present > res.Cooldowns[j].Present })

	// buffs
	castSet := map[string]bool{}
	for _, c := range castNames {
		castSet[c] = true
	}
	bSets := []map[string]float64{me.Buffs}
	for _, t := range tops {
		bSets = append(bSets, t.Buffs)
	}
	for _, b := range sortedKeys(bSets...) {
		d := dist(collect(tops, func(t Profile) float64 { return t.Buffs[b] }))
		mine := me.Buffs[b]
		if d.Median >= 25 || (mine >= 25 && d.Present >= .3) || (d.Present >= .5 && d.Median >= 10) {
			res.Buffs = append(res.Buffs, BuffRow{b, mine, words.Owner(b, castSet), d})
		}
	}
	sort.SliceStable(res.Buffs, func(i, j int) bool {
		if res.Buffs[i].Present != res.Buffs[j].Present {
			return res.Buffs[i].Present > res.Buffs[j].Present
		}
		return res.Buffs[i].Median > res.Buffs[j].Median
	})

	res.Findings = compareFindings(res)
	return res
}

// ---------------------------------------------------------------- buff owners

var genericSelfWords = []string{"potion", "elixir", "flask", "well fed", "scroll", "stone", "oil", "food",
	"brew", "draught", "toast", "sharpen"}

var genericRaidWords = []string{"blessing", "aura", "mark of the", "gift of the", "prayer of", "power word",
	"fortitude", "intellect", "brilliance", "spirit", "trueshot", "leader of the pack", "moonkin", "totem",
	"renew", "rejuvenation", "regrowth", "riptide", "earth shield", "innervate", "power infusion",
	"rallying cry", "strength of earth", "grace of air", "windfury", "mana spring", "shadow protection"}

// BuffWordSet labels buffs by name: generic words plus the flavor's own words.
type BuffWordSet struct{ Self, Raid []string }

func NewBuffWords(flavorSelf, flavorRaid []string) BuffWordSet {
	return BuffWordSet{Self: append(append([]string{}, genericSelfWords...), flavorSelf...),
		Raid: append(append([]string{}, genericRaidWords...), flavorRaid...)}
}

// Owner: "self" = the player controls it (own spell, stance, consumable); "raid" = given by
// others; "proc" = talent or item procs that follow from how you play.
func (w BuffWordSet) Owner(name string, castNames map[string]bool) string {
	n := strings.ToLower(name)
	if castNames[name] || containsAny(n, w.Self) {
		return "self"
	}
	if containsAny(n, w.Raid) {
		return "raid"
	}
	return "proc"
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- findings

func compareFindings(res Comparison) []Finding {
	me := res.Me
	var out []Finding
	add := func(sev float64, kind, subject, text string) {
		out = append(out, Finding{Kind: kind, Subject: subject, Severity: sev, Text: text})
	}
	share := map[string]float64{}
	for _, s := range res.Sources {
		share[s.Ability] = s.Median
	}

	for _, r := range res.Cooldowns {
		switch {
		case r.Present >= .7 && float64(r.MeUses)+0.5 < r.ExpectedUses:
			add(8, "cooldown", r.Ability, fmt.Sprintf("**%s**: you used it %d×; top players average %.1f× over a fight of your length "+
				"(their first use: %s, yours: %s).", r.Ability, r.MeUses, r.ExpectedUses, FmtT(r.TopFirst), FmtT(r.MeFirst)))
		case r.Present >= .7 && r.TopFirst != nil && *r.TopFirst < 30 && (r.MeFirst == nil || *r.MeFirst > 60):
			add(6, "cooldown", r.Ability, fmt.Sprintf("**%s**: top players open with it (median first use %s); your first use was %s.",
				r.Ability, FmtT(r.TopFirst), FmtT(r.MeFirst)))
		case r.Present >= .7 && r.MeUses == 0:
			add(7, "cooldown", r.Ability, fmt.Sprintf("**%s**: %.0f%% of top players use it; you didn't.", r.Ability, r.Present*100))
		}
	}

	for _, r := range res.Buffs {
		switch {
		case r.Owner == "self" && r.Present >= .5 && r.Me+25 < r.Median:
			sev := 4.0
			if r.Me < 5 {
				sev = 6
			}
			add(sev, "buff", r.Buff, fmt.Sprintf("**%s** uptime %.0f%% vs top median %.0f%% (%.0f%% of top players have it).",
				r.Buff, r.Me, r.Median, r.Present*100))
		case r.Owner == "proc" && r.Present >= .8 && r.Median >= 40 && r.Me+15 < r.Median:
			add(2, "buff", r.Buff, fmt.Sprintf("**%s** (proc) uptime %.0f%% vs top median %.0f%%. "+
				"This follows from crit, haste and rotation rather than being something you press.", r.Buff, r.Me, r.Median))
		case r.Owner == "raid" && r.Present >= .8 && r.Median >= 60 && r.Me+40 < r.Median:
			add(2.5, "buff", r.Buff, fmt.Sprintf("**%s** (from your raid) uptime %.0f%% vs top median %.0f%%. "+
				"Ask for it, or it may be missing from your raid's composition.", r.Buff, r.Me, r.Median))
		}
	}

	for _, r := range res.Rotation {
		sh := share[r.Ability]
		what := "no direct damage: a utility, rage or stance-swap step in their rotation"
		if sh >= 0.5 {
			what = fmt.Sprintf("it's %.0f%% of their damage", sh)
		}
		if r.Median > 0 && r.Me < r.P25 && r.Me < 0.85*r.Median {
			impact := sh * (1 - r.Me/r.Median)
			if impact >= 1 || r.Median >= 2 {
				add(3+min(impact, 10)/2, "rotation", r.Ability, fmt.Sprintf("**%s**: %.1f casts/min vs top median %.1f (middle half %.1f–%.1f); %s.",
					r.Ability, r.Me, r.Median, r.P25, r.P75, what))
			}
		} else if r.Me >= 0.5 && r.Me > r.P75 && r.Me > max(1.5*r.Median, r.Median+0.5) {
			add(4, "rotation", r.Ability, fmt.Sprintf("**%s**: %.1f casts/min vs top median %.1f. "+
				"Those global cooldowns and resources could go to higher-damage abilities, unless it's an assigned job.", r.Ability, r.Me, r.Median))
		}
	}

	if res.Active.Median != 0 && me.ActivePct < res.Active.Median-5 {
		add(7, "active_time", "Active time", fmt.Sprintf("**Active time** %.0f%% vs top median %.0f%%.", me.ActivePct, res.Active.Median))
	}
	if len(me.Deaths) > 0 {
		var ts []string
		for _, d := range me.Deaths {
			ts = append(ts, FmtS(float64(d)))
		}
		text := fmt.Sprintf("**Died** at %s.", strings.Join(ts, ", "))
		if res.NDefense > 0 {
			text = fmt.Sprintf("**Died** at %s (%.0f%% of top players died in their kills).", strings.Join(ts, ", "), res.DeathsPct*100)
		}
		add(9, "death", "Died", text)
	}
	if tk := res.TakenPS.Median; tk != 0 && me.TakenPS > 1.5*tk {
		type kv struct {
			k string
			v float64
		}
		var hits []kv
		for _, k := range sortedKeys(me.TakenBy) {
			hits = append(hits, kv{k, me.TakenBy[k]})
		}
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].v > hits[j].v })
		if len(hits) > 3 {
			hits = hits[:3]
		}
		var parts []string
		for _, h := range hits {
			parts = append(parts, fmt.Sprintf("%s %.1fk", h.k, h.v/1000))
		}
		add(5, "damage_taken", "Damage taken", fmt.Sprintf("**Damage taken** %.0f/s vs top median %.0f/s. Biggest sources: %s.",
			me.TakenPS, tk, strings.Join(parts, ", ")))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Severity > out[j].Severity })
	if out == nil {
		out = []Finding{}
	}
	return out
}

func perSecond(v, dur float64) float64 {
	if dur <= 0 {
		return 0
	}
	return v / dur
}
