package analysis

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	healRange   = 40    // yards
	deathLook   = 15000 // ms: how far back the killing sequence can start
	highHealth  = 80    // %: the sequence starts when health was last this high
	fastDeath   = 3000  // ms: from high health to dead in this time leaves one heal at most
	justEnded   = 5000  // ms: a defensive that ended this shortly before the death
	lateDeaths  = 4     // after this many deaths a pull is mostly lost: later deaths are not used for patterns
	aloneYards  = 15    // nobody this near
	sampleStale = 3000  // ms: an older position is an estimate
)

// routineDefensives are on much of the time. They are not a cooldown that a player saves.
var routineDefensives = nameSet("Power Word: Shield", "Holy Shield", "Shield Block", "Fade", "Grounding Totem", "Stoneclaw Totem", "Shadowmeld")

// DeathReview says what the log shows about one death. Times are ms from the pull.
type DeathReview struct {
	FightID int    `json:"fight"`
	T       int64  `json:"t"`
	Order   int    `json:"order"` // 1 is the first death of the pull
	Late    bool   `json:"late"`  // after the pull was mostly lost
	Unit    int    `json:"unit"`
	Name    string `json:"name"`
	Class   string `json:"class"`
	Role    string `json:"role"`
	Ability string `json:"ability"` // the killing blow
	Killer  string `json:"killer"`
	// the killing sequence: from the last time health was high
	FromPct  int             `json:"from_pct"`
	Millis   int64           `json:"ms"`
	Damage   []DeathDamage   `json:"damage"`
	Healed   int             `json:"healed"`
	Overkill int             `json:"overkill"`
	Healers  []DeathHealer   `json:"healers"`
	Active   []string        `json:"active"`  // defensives on at the death
	Ended    []DeathAura     `json:"ended"`   // defensives that ended just before
	Own      []DeathCooldown `json:"own"`     // own big defensives that were not active
	Nearest  *int            `json:"nearest"` // yards to the nearest living player; nil if not known
	AlsoHit  int             `json:"also_hit"`
	Verdict  string          `json:"verdict"`
	Facts    []string        `json:"facts"`
}

type DeathDamage struct {
	Ability string `json:"ability"`
	Source  string `json:"source"`
	Hits    int    `json:"hits"`
	Amount  int    `json:"amount"`
	Loose   bool   `json:"loose"` // melee of an enemy on a player who is not a tank
}

type DeathHealer struct {
	Name  string `json:"name"`
	Dead  bool   `json:"dead"`
	Yards *int   `json:"yards"` // nil if the position is not known
	Mana  *int   `json:"mana"`  // %
	Cast  string `json:"cast"`  // what the healer did in the killing sequence
	OnHim bool   `json:"on_target"`
	// Unclear: an unfinished cast, and the log does not name its target
	Unclear bool `json:"unclear"`
}

type DeathAura struct {
	Name string `json:"name"`
	Ago  int64  `json:"ago"` // ms before the death
}

// NightReview is the review of all pulls of one boss.
type NightReview struct {
	Boss     string        `json:"boss"`
	Code     string        `json:"code"`
	Host     string        `json:"host"`
	Pulls    []NightPull   `json:"pulls"`
	Patterns []string      `json:"patterns"`
	Deaths   []DeathReview `json:"deaths"`
}

type NightPull struct {
	FightID  int         `json:"fight"`
	Duration int64       `json:"duration"`
	Kill     bool        `json:"kill"`
	BossPct  *float64    `json:"bossPct"`
	Deaths   int         `json:"deaths"`
	Tanks    []NightTank `json:"tanks"`
}

func (r *Replay) deadAt(i int, t int64) bool {
	for _, d := range r.Units[i].Dead {
		if t >= d[0] && t < d[1] {
			return true
		}
	}
	return false
}

// place gives a position. known is false if there is no sample near t.
func (r *Replay) place(i int, t int64) (x, y float64, known bool) {
	b := replayBuilder{r: r}
	px, py, ok := b.posAt(i, t)
	if !ok {
		return 0, 0, false
	}
	tr := r.Units[i].Track
	n := sort.Search(len(tr), func(k int) bool { return int64(tr[k][0]) > t })
	near := int64(math.MaxInt64)
	if n > 0 {
		near = t - int64(tr[n-1][0])
	}
	if n < len(tr) {
		near = min(near, int64(tr[n][0])-t)
	}
	return float64(px), float64(py), near <= sampleStale
}

func (r *Replay) yards(a, b int, t int64) *int {
	ax, ay, ok1 := r.place(a, t)
	bx, by, ok2 := r.place(b, t)
	if !ok1 || !ok2 {
		return nil
	}
	d := int(math.Round(math.Hypot(ax-bx, ay-by) / 100))
	return &d
}

// bigUses gives, for each player name, the big defensives that the player used on oneself.
func (r *Replay) bigUses() map[string]map[string][]int64 {
	out := map[string]map[string][]int64{}
	for i, u := range r.Units {
		if u.Kind != "player" {
			continue
		}
		m := map[string][]int64{}
		for _, e := range u.Log {
			if n := e[3]; e[1] == LogDefensive && e[2] == i && !routineDefensives[r.Abilities[n]] {
				m[r.Abilities[n]] = append(m[r.Abilities[n]], int64(e[0]))
			}
		}
		out[u.Name] = m
	}
	return out
}

// ReviewDeaths reviews the deaths of players in one or more pulls of the same boss.
func ReviewDeaths(pulls []*Replay) *NightReview {
	n := &NightReview{Pulls: []NightPull{}, Deaths: []DeathReview{}, Patterns: []string{}}
	uses := make(nightUses, len(pulls))
	for i, r := range pulls {
		uses[i] = r.bigUses()
	}
	gapIn, gapOver := useGaps(pulls, uses)
	for i, r := range pulls {
		n.Boss, n.Code, n.Host = r.Boss, r.Code, r.Host
		type at struct {
			t int64
			u int
		}
		var all []at
		for u := range r.Units {
			if r.Units[u].Kind == "player" {
				for _, d := range r.Units[u].Dead {
					all = append(all, at{d[0], u})
				}
			}
		}
		sort.Slice(all, func(a, b int) bool { return all[a].t < all[b].t })
		for k, d := range all {
			x := r.reviewDeath(d.u, d.t)
			x.Order, x.Late = k+1, k >= lateDeaths
			x.Own = ownCooldowns(pulls, uses, i, &x, gapIn, gapOver)
			x.explain(len(pulls))
			n.Deaths = append(n.Deaths, x)
		}
		n.Pulls = append(n.Pulls, NightPull{r.FightID, r.Duration, r.Kill, r.BossPct, len(all), r.mainTargets()})
	}
	n.Patterns = patterns(n)
	return n
}

func (r *Replay) reviewDeath(i int, t int64) DeathReview {
	u := r.Units[i]
	x := DeathReview{FightID: r.FightID, T: t, Unit: i, Name: u.Name, Class: u.Class, Role: u.Role, Damage: []DeathDamage{}, Healers: []DeathHealer{},
		Active: []string{}, Ended: []DeathAura{}, Own: []DeathCooldown{}, Facts: []string{}}
	// the rows of this life, up to the death
	end := -1
	for k, e := range u.Log {
		if int64(e[0]) == t && e[1] == LogDeath {
			end = k
			if e[3] >= 0 {
				x.Ability = r.Abilities[e[3]]
			}
			if e[2] >= 0 {
				x.Killer = r.Units[e[2]].Name
			}
		}
	}
	// back to the last row with high health, at most deathLook
	begin := end
	x.FromPct, x.Millis = 0, 0
	for k := end - 1; k >= 0; k-- {
		e := u.Log[k]
		if t-int64(e[0]) > deathLook || e[1] == LogDeath || e[1] == LogResurrect {
			break
		}
		if e[7] < 0 {
			continue // health not known yet
		}
		begin = k
		x.FromPct, x.Millis = e[8], t-int64(e[0])
		if e[8] >= highHealth {
			break
		}
	}
	type dk struct {
		a, s int
	}
	sum := map[dk]*DeathDamage{}
	var order []dk
	for k := begin; k >= 0 && k < end; k++ {
		e := u.Log[k]
		if k == begin && x.FromPct >= highHealth {
			continue // this row left the health high: the sequence starts after it
		}
		switch e[1] {
		case LogDamage:
			key := dk{e[3], e[2]}
			d := sum[key]
			if d == nil {
				d = &DeathDamage{Ability: r.Abilities[e[3]], Source: "unknown"}
				if e[2] >= 0 {
					d.Source = r.Units[e[2]].Name
					d.Loose = d.Ability == "Melee" && u.Role != "tank" && r.Units[e[2]].Kind != "player"
				}
				sum[key] = d
				order = append(order, key)
			}
			d.Amount += e[4]
			if e[4] > 0 || e[5] > 0 {
				d.Hits++
			}
			x.Overkill = e[6]
		case LogHeal:
			x.Healed += e[4]
		}
	}
	// adds of the same name are one line
	merged := map[string]*DeathDamage{}
	for _, k := range order {
		d := sum[k]
		if d.Hits == 0 {
			continue
		}
		if m := merged[d.Ability+d.Source]; m != nil {
			m.Amount, m.Hits = m.Amount+d.Amount, m.Hits+d.Hits
		} else {
			merged[d.Ability+d.Source] = d
		}
	}
	for _, d := range merged {
		x.Damage = append(x.Damage, *d)
	}
	sort.Slice(x.Damage, func(a, b int) bool {
		if x.Damage[a].Amount != x.Damage[b].Amount {
			return x.Damage[a].Amount > x.Damage[b].Amount
		}
		return x.Damage[a].Ability+x.Damage[a].Source < x.Damage[b].Ability+x.Damage[b].Source
	})

	// defensives. A death removes auras a moment before or after it, so look at 100 ms before.
	for _, a := range r.Auras {
		if a.Unit != i || !a.Defensive || a.From > t {
			continue
		}
		name := r.Abilities[a.Ability]
		if a.To >= t-100 {
			x.Active = append(x.Active, name)
		} else if t-a.To <= justEnded {
			x.Ended = append(x.Ended, DeathAura{name, t - a.To})
		}
	}

	// the other players
	for k, o := range r.Units {
		if o.Kind != "player" || k == i || len(o.Track) == 0 {
			continue
		}
		dead := r.deadAt(k, t)
		d := r.yards(i, k, t)
		if !dead && d != nil && (x.Nearest == nil || *d < *x.Nearest) {
			x.Nearest = d
		}
		if o.Role == "healer" {
			h := DeathHealer{Name: o.Name, Dead: dead, Yards: d}
			if !dead {
				h.Mana = o.manaAt(t)
				h.Cast, h.OnHim, h.Unclear = r.healerCast(k, i, t-max(x.Millis, 2500), t)
			}
			x.Healers = append(x.Healers, h)
		}
	}
	sort.SliceStable(x.Healers, func(a, b int) bool {
		p, q := x.Healers[a], x.Healers[b]
		if p.Dead != q.Dead {
			return !p.Dead
		}
		return p.Yards != nil && (q.Yards == nil || *p.Yards < *q.Yards)
	})
	// who else did the killing spell hit at that moment
	hit := map[int]bool{}
	for _, h := range r.Hits {
		if h.T >= t-1000 && h.T <= t+300 && h.Target != i && r.Abilities[h.Ability] == x.Ability && x.Ability != "Melee" {
			hit[h.Target] = true
		}
	}
	x.AlsoHit = len(hit)
	return x
}

func (u *ReplayUnit) manaAt(t int64) *int {
	n := sort.Search(len(u.Mana), func(k int) bool { return u.Mana[k][0] > t })
	if n == 0 {
		return nil
	}
	v := int(u.Mana[n-1][1])
	return &v
}

// procs are logged as casts, but the player did not choose them.
var procs = nameSet("Emerald Weakness", "Astral Weakness", "Arcane Weakness", "Magical Awareness", "Restore Mana", "Replenish Mana")

// healerCast says what a healer did between two times: a spell on the player who died, else the
// last spell. unclear means that an unfinished cast has no target in the log: it can have been
// for this player.
func (r *Replay) healerCast(h, target int, from, to int64) (text string, on, unclear bool) {
	for _, c := range r.Casts {
		name := r.Abilities[c.Ability]
		if c.Source != h || c.End < from || c.Start > to || procs[name] {
			continue
		}
		if c.Target >= 0 && c.Target != h {
			name += " → " + r.Units[c.Target].Name
		}
		if !c.Finished || c.End > to {
			name += " (not finished)"
		}
		if c.Target == target {
			return name, true, false
		}
		text, unclear = name, c.Target < 0 && c.End > to
	}
	return text, false, unclear
}

func secsText(ms int64) string { return fmt.Sprintf("%.1f s", float64(ms)/1000) }

// explain writes the facts. It says only what the log shows; it does not guess a cause.
func (x *DeathReview) explain(pulls int) {
	add := func(f string, a ...any) { x.Facts = append(x.Facts, fmt.Sprintf(f, a...)) }
	loose, total := 0, 0
	var top []string
	for i, d := range x.Damage {
		total += d.Amount
		if d.Loose {
			loose += d.Amount
		}
		if i < 3 {
			name := d.Ability
			if name == "Melee" {
				name += " by " + d.Source
			}
			top = append(top, fmt.Sprintf("%s %s (%d×)", name, K(float64(d.Amount)), d.Hits))
		}
	}
	switch {
	case x.FromPct >= highHealth && x.Millis <= fastDeath:
		x.Verdict = "burst"
		add("%d%% to dead in %s", x.FromPct, secsText(x.Millis))
	case x.FromPct >= highHealth:
		x.Verdict = "worn down"
		add("%d%% to dead in %s, healed %s in that time", x.FromPct, secsText(x.Millis), K(float64(x.Healed)))
	default:
		x.Verdict = "low for long"
		add("Below %d%% health for the last %s or more, healed %s in that time", highHealth, secsText(x.Millis), K(float64(x.Healed)))
	}
	if len(top) > 0 {
		add("Damage: %s", strings.Join(top, ", "))
	}
	if total > 0 && 2*loose >= total {
		x.Verdict = "loose enemy"
		add("%d%% of the damage is melee from enemies that no tank held", 100*loose/total)
	}
	if x.AlsoHit > 0 {
		add("%s hit %d other players in the same second", x.Ability, x.AlsoHit)
	}
	living, near, known, busy, unclear := 0, 0, 0, 0, 0
	for _, h := range x.Healers {
		if h.Dead {
			continue
		}
		living++
		if h.Yards != nil {
			known++
			if *h.Yards <= healRange {
				near++
			}
		}
		if h.OnHim {
			busy++
		} else if h.Unclear {
			unclear++
		}
	}
	if len(x.Healers) > 0 {
		s := fmt.Sprintf("%d of %d healers alive", living, len(x.Healers))
		if known > 0 {
			s += fmt.Sprintf(", %d of the %d with a known position within %d yd", near, known, healRange)
		}
		if living > 0 {
			s += fmt.Sprintf(", %d cast on this player", busy)
		}
		if unclear > 0 {
			s += fmt.Sprintf(", %d in the middle of a cast with no target in the log", unclear)
		}
		add("%s", s)
	}
	big := false
	for _, a := range x.Active {
		big = big || !routineDefensives[a]
	}
	if len(x.Active) > 0 {
		add("Active: %s", strings.Join(x.Active, ", "))
	}
	if !big {
		add("No big defensive active")
	}
	for _, a := range x.Ended {
		add("%s ended %s before", a.Name, secsText(a.Ago))
	}
	for _, c := range x.Own {
		add("%s", c.text(pulls))
	}
	if x.Nearest != nil && *x.Nearest >= aloneYards {
		add("Nearest living player %d yd away", *x.Nearest)
	}
}

func (x *DeathReview) bigActive() bool {
	for _, a := range x.Active {
		if !routineDefensives[a] {
			return true
		}
	}
	return false
}

// patterns counts what comes back over the pulls. Late deaths are left out: when a pull is
// lost, everybody dies and it says little.
func patterns(n *NightReview) []string {
	var first, early []*DeathReview
	for i := range n.Deaths {
		d := &n.Deaths[i]
		if d.Order == 1 {
			first = append(first, d)
		}
		if !d.Late {
			early = append(early, d)
		}
	}
	out := []string{}
	if len(early) == 0 {
		return out
	}
	count := func(list []*DeathReview, key func(*DeathReview) string) (best string, c int) {
		m := map[string]int{}
		for _, d := range list {
			if k := key(d); k != "" {
				m[k]++
			}
		}
		var ks []string
		for k := range m {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for _, k := range ks {
			if m[k] > c {
				best, c = k, m[k]
			}
		}
		return
	}
	add := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
	with := func(list []*DeathReview, ok func(*DeathReview) bool) int {
		c := 0
		for _, d := range list {
			if ok(d) {
				c++
			}
		}
		return c
	}
	if k, c := count(first, func(d *DeathReview) string { return d.Name + " (" + d.Role + ")" }); c >= 2 {
		add("First death: %s in %d of %d pulls with a death.", k, c, len(first))
	}
	if k, c := count(first, func(d *DeathReview) string { return d.Ability }); c >= 2 {
		add("First killing blow: %s in %d of %d.", k, c, len(first))
	}
	if k, c := count(first, func(d *DeathReview) string { return d.Killer }); c >= 2 {
		out = append(out, killerText(n, first, k, c))
	}
	if c := with(first, func(d *DeathReview) bool { return d.Role == "tank" }); c >= 2 {
		nd := with(first, func(d *DeathReview) bool { return d.Role == "tank" && !d.bigActive() })
		add("A tank dies first in %d of %d pulls; %d of those %d without a big defensive active.", c, len(first), nd, c)
	}
	add("The rest counts the first %d deaths of each pull (%d deaths).", lateDeaths, len(early))
	if c := with(early, func(d *DeathReview) bool { return d.FromPct >= highHealth && d.Millis <= fastDeath }); c >= 2 {
		add("Burst: %d of %d went from %d%% or more to dead within %.0f s.", c, len(early), highHealth, float64(fastDeath)/1000)
	}
	if c := with(early, func(d *DeathReview) bool { return d.Verdict == "loose enemy" }); c >= 2 {
		add("Loose enemies: %d of %d died mostly to melee from enemies that no tank held.", c, len(early))
	}
	if c := with(early, func(d *DeathReview) bool { return !d.bigActive() && d.ready() }); c >= 2 {
		add("Defensives: %d of %d died with no big defensive active, but probably had one ready.", c, len(early))
	}
	if c := with(early, func(d *DeathReview) bool {
		known, near := 0, 0
		for _, h := range d.Healers {
			if !h.Dead && h.Yards != nil {
				known++
				if *h.Yards <= healRange {
					near++
				}
			}
		}
		return known > 0 && near <= 1
	}); c >= 2 {
		add("Healing range: %d of %d had one healer or none within %d yd (healers with a known position).", c, len(early), healRange)
	}
	return out
}

// killerText says which boss kills first, and if another player held that boss in the kill.
func killerText(n *NightReview, first []*DeathReview, boss string, c int) string {
	text := fmt.Sprintf("%s lands the first killing blow in %d of %d.", boss, c, len(first))
	held := map[int]string{}
	for _, p := range n.Pulls {
		for _, t := range p.Tanks {
			if t.Boss == boss {
				held[p.FightID] = t.Player
			}
		}
	}
	tanks := map[string]int{}
	who := ""
	for _, d := range first {
		if h := held[d.FightID]; d.Killer == boss && h != "" {
			if tanks[h]++; tanks[h] > tanks[who] {
				who = h
			}
		}
	}
	if tanks[who] < 2 {
		return text
	}
	text += fmt.Sprintf(" In %d of those %d, %s took most of its swings.", tanks[who], c, who)
	for _, p := range n.Pulls {
		if h := held[p.FightID]; p.Kill && h != "" && h != who {
			text += fmt.Sprintf(" In the kill it was %s.", h)
		}
	}
	return text
}
