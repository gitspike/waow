package analysis

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/gitspike/waow/internal/data"
)

const (
	meleeAbility = 1    // Warcraft Logs gives all auto attacks this ability ID
	sampleGap    = 100  // ms: closer position samples of one unit are dropped
	targetHold   = 6000 // ms: an enemy keeps its target this long between two swings
	targetTail   = 2500 // ms: and this long after its last swing
	maxCastTime  = 10000
)

// Replay is a pull as units that move over time. Times are ms from the pull. Positions are
// 1/100 yard, x to the east and y to the north, from the middle of the fight.
type Replay struct {
	Boss     string        `json:"boss"`
	Code     string        `json:"code"`
	FightID  int           `json:"fight"`
	Host     string        `json:"host"`
	Duration int64         `json:"duration"`
	Kill     bool          `json:"kill"`
	BossPct  *float64      `json:"bossPct"`
	Units    []ReplayUnit  `json:"units"`
	Reviews  []DeathReview `json:"reviews"` // deaths, from this pull alone
	Start    int64         `json:"-"`       // ms from the start of the report
	// Origin is the middle of the fight in world coordinates: a position plus Origin is a place in the game
	Origin [2]int `json:"origin"`
	Floor  *Floor `json:"floor,omitempty"`
	// Portraits are pictures of enemies as data URIs, by name
	Portraits map[string]string `json:"portraits,omitempty"`
	// Embed: the page is one half of a comparison, without its own controls
	Embed     bool           `json:"embed,omitempty"`
	Abilities []string       `json:"abilities"`
	Schools   []int          `json:"schools"` // for each ability: spell school bits
	Casts     []ReplayCast   `json:"casts"`
	Hits      []ReplayHit    `json:"-"` // damage to players; the page reads it from the unit logs
	Auras     []ReplayAura   `json:"auras"`
	Zones     []ReplayZone   `json:"zones"`
	Bursts    []ReplayBurst  `json:"bursts"`
	Notes     []ReplayNote   `json:"notes"`
	Targets   []ReplayTarget `json:"targets"`
	Moments   []ReplayMoment `json:"moments"`
}

type ReplayUnit struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"` // player, boss, add, pet
	Class string `json:"class,omitempty"`
	Role  string `json:"role,omitempty"` // tank, healer, dps
	Spec  string `json:"spec,omitempty"`
	// Track holds [ms, x, y, facing in 1/100 radian counter-clockwise from east, health %].
	Track [][5]int   `json:"track"`
	Dead  [][2]int64 `json:"dead,omitempty"` // from, to
	From  int64      `json:"from"`           // seen from, to
	To    int64      `json:"to"`
	// Log is what happened to the unit: [ms, kind (Log...), other unit, ability, amount, absorbed,
	// overkill or overheal, health after, health %, hit type].
	Log [][10]int `json:"log,omitempty"`
	// Mana is [ms, % of maximum], for the analysis only.
	Mana [][2]int64 `json:"-"`
}

// Kinds of a log row.
const (
	LogDamage = iota
	LogHeal
	LogDefensive    // a defensive starts, or a potion or healthstone is used
	LogDefensiveEnd // it ends
	LogDebuff       // an enemy puts a debuff on the unit
	LogDebuffEnd    // it ends
	LogDispel       // someone removes an aura; the ability is the removed aura
	LogDeath
	LogResurrect
)

// ReplayAura is a debuff from an enemy, or a defensive, on a unit.
type ReplayAura struct {
	Unit      int   `json:"u"`
	Ability   int   `json:"a"`
	Source    int   `json:"v"`
	From      int64 `json:"s"`
	To        int64 `json:"e"`
	Defensive bool  `json:"d"`
}

// ReplayZone is an area around a caster or totem. Follow is the unit it moves with, or -1.
type ReplayZone struct {
	From    int64 `json:"s"`
	To      int64 `json:"e"`
	Source  int   `json:"u"`
	Ability int   `json:"a"`
	Follow  int   `json:"f"`
	X       int   `json:"x"`
	Y       int   `json:"y"`
	Yards   int   `json:"r"`
}

// ReplayBurst is one enemy spell that hits three or more players at the same time. Raid means
// most of the living raid.
type ReplayBurst struct {
	T       int64 `json:"t"`
	Source  int   `json:"u"`
	Ability int   `json:"a"`
	Players int   `json:"n"`
	Raid    bool  `json:"raid"`
}

// ReplayNote is a short text at a unit: an interrupt, a dispel or a taunt.
type ReplayNote struct {
	T    int64  `json:"t"`
	Unit int    `json:"u"`
	Text string `json:"text"`
}

// ReplayCast is a finished cast, or a cast with a cast time. Units are indexes; -1 is none.
type ReplayCast struct {
	Start    int64 `json:"s"`
	End      int64 `json:"e"`
	Source   int   `json:"u"`
	Target   int   `json:"t"`
	Ability  int   `json:"a"`
	Finished bool  `json:"f"`
	Kicked   bool  `json:"k,omitempty"` // interrupted
}

type ReplayHit struct {
	T       int64 `json:"t"`
	Source  int   `json:"u"`
	Target  int   `json:"v"`
	Ability int   `json:"a"`
	Amount  int   `json:"n"`
}

// ReplayTarget is who an enemy attacks. By is "melee" (its swings) or "cast" (an enemy that
// does not swing: the target of its spells, which is not always the top of its threat list).
type ReplayTarget struct {
	Enemy  int    `json:"u"`
	Target int    `json:"v"`
	From   int64  `json:"s"`
	To     int64  `json:"e"`
	By     string `json:"by"`
}

type ReplayMoment struct {
	T    int64  `json:"t"`
	Kind string `json:"kind"` // death, adds, loose, swap, kick
	Text string `json:"text"`
	Unit int    `json:"u"`
}

type unitKey struct{ id, instance int }

func key(id, instance int) unitKey {
	if instance == 0 {
		instance = 1 // the API leaves out the instance of a unit that is alone
	}
	return unitKey{id, instance}
}

type replayBuilder struct {
	r       *Replay
	start   int64
	actors  map[int]data.Actor
	names   map[int]string
	schools map[int]int
	roles   map[int][2]string // role, spec
	index   map[unitKey]int
	ability map[string]int
	// auraNames are the buffs in this pull, by name
	auraNames map[string]bool
}

func (b *replayBuilder) unit(id, instance int) int {
	k := key(id, instance)
	if i, ok := b.index[k]; ok {
		return i
	}
	a, ok := b.actors[id]
	if !ok || id <= 0 {
		return -1
	}
	u := ReplayUnit{Name: a.Name, Track: [][5]int{}} // a unit can have no logged position
	switch {
	case a.Type == "Player":
		u.Kind, u.Class = "player", a.SubType
		u.Role, u.Spec = b.roles[id][0], b.roles[id][1]
	case a.Type == "Pet":
		u.Kind = "pet"
	case a.SubType == "Boss":
		u.Kind = "boss"
	default:
		u.Kind = "add"
	}
	b.index[k] = len(b.r.Units)
	b.r.Units = append(b.r.Units, u)
	return b.index[k]
}

func (b *replayBuilder) abil(id int) int {
	n := baseName(b.names[id])
	if id == meleeAbility {
		n = "Melee"
	}
	if n == "" {
		n = fmt.Sprintf("Spell %d", id)
	}
	if i, ok := b.ability[n]; ok {
		return i
	}
	b.ability[n] = len(b.r.Abilities)
	b.r.Abilities = append(b.r.Abilities, n)
	b.r.Schools = append(b.r.Schools, b.schools[id])
	return b.ability[n]
}

// BuildReplay turns all events of a pull into a Replay.
func BuildReplay(code string, f data.Fight, t data.ReplayInfo, ev []data.ReplayEvent) *Replay {
	b := &replayBuilder{
		r: &Replay{Boss: f.Name, Code: code, FightID: f.ID, Duration: f.EndTime - f.StartTime, Start: f.StartTime, Kill: f.Killed(), BossPct: f.BossPercentage,
			Units: []ReplayUnit{}, Abilities: []string{}, Casts: []ReplayCast{}, Schools: []int{}, Auras: []ReplayAura{}, Zones: []ReplayZone{}, Bursts: []ReplayBurst{}, Notes: []ReplayNote{}, Targets: []ReplayTarget{}, Moments: []ReplayMoment{}},
		start: f.StartTime, actors: map[int]data.Actor{}, names: map[int]string{}, schools: map[int]int{}, roles: map[int][2]string{},
		index: map[unitKey]int{}, ability: map[string]int{}, auraNames: map[string]bool{},
	}
	for _, a := range t.MasterData.Actors {
		b.actors[a.ID] = a
	}
	for _, a := range t.MasterData.Abilities {
		b.names[a.GameID] = a.Name
		b.schools[a.GameID], _ = strconv.Atoi(string(a.School))
	}
	for group, role := range map[string]string{"tanks": "tank", "healers": "healer", "dps": "dps"} {
		for _, p := range t.PD.Data.PlayerDetails[group] {
			spec := ""
			if len(p.Specs) > 0 {
				spec = p.Specs[0].Spec
			}
			b.roles[p.ID] = [2]string{role, spec}
		}
	}
	for _, e := range ev {
		if e.Type == "applybuff" {
			b.auraNames[baseName(b.names[e.AbilityGameID])] = true
		}
	}
	b.tracks(ev)
	b.casts(ev)
	b.deaths(ev)
	b.logs(ev)
	b.zones(ev)
	b.bursts()
	b.actingTanks()
	b.targets()
	b.moments()
	b.r.Reviews = ReviewDeaths([]*Replay{b.r}).Deaths
	return b.r
}

func (b *replayBuilder) tracks(ev []data.ReplayEvent) {
	raw := map[int][][5]int{}
	minX, maxX, minY, maxY := 1<<40, -1<<40, 1<<40, -1<<40
	for _, e := range ev {
		if e.X == nil || e.Y == nil {
			continue
		}
		id, inst := e.SourceID, e.SourceInstance
		if e.ResourceActor == 2 {
			id, inst = e.TargetID, e.TargetInstance
		}
		i := b.unit(id, inst)
		if i < 0 {
			continue
		}
		face, hp := 0, 100
		if e.Facing != nil {
			face = -*e.Facing // the API counts clockwise from east
		}
		if e.MaxHitPoints > 0 {
			hp = data.RoundInt(100 * e.HitPoints / e.MaxHitPoints)
		}
		if at := e.Timestamp - b.start; e.MaxMana > 0 {
			u := &b.r.Units[i]
			u.Mana = append(u.Mana, [2]int64{at, int64(100 * e.Mana / e.MaxMana)})
		}
		raw[i] = append(raw[i], [5]int{int(e.Timestamp - b.start), *e.X, *e.Y, face, hp})
		minX, maxX = min(minX, *e.X), max(maxX, *e.X)
		minY, maxY = min(minY, *e.Y), max(maxY, *e.Y)
	}
	cx, cy := (minX+maxX)/2, (minY+maxY)/2
	b.r.Origin = [2]int{cx, cy}
	for i := range b.r.Units {
		u := &b.r.Units[i]
		sort.SliceStable(raw[i], func(a, c int) bool { return raw[i][a][0] < raw[i][c][0] })
		u.Track = [][5]int{}
		for _, p := range raw[i] {
			p[1], p[2] = p[1]-cx, p[2]-cy
			if n := len(u.Track); n > 0 && p[0]-u.Track[n-1][0] < sampleGap {
				continue
			}
			u.Track = append(u.Track, p)
		}
		u.To = b.r.Duration
		if n := len(raw[i]); n > 0 && (u.Kind == "add" || u.Kind == "pet") {
			u.From = int64(raw[i][0][0])
			u.To = min(b.r.Duration, int64(raw[i][n-1][0])+3000)
		}
	}
}

func (b *replayBuilder) deaths(ev []data.ReplayEvent) {
	for _, e := range ev {
		if e.Type != "death" || e.Feign {
			continue
		}
		i, ok := b.index[key(e.TargetID, e.TargetInstance)]
		if !ok {
			continue
		}
		u, at := &b.r.Units[i], e.Timestamp-b.start
		if u.Kind == "add" || u.Kind == "pet" {
			u.To = min(u.To, at)
			continue
		}
		back := b.r.Duration
		for _, p := range u.Track { // a later sample with health is a resurrection
			if int64(p[0]) > at+2000 && p[4] > 0 {
				back = int64(p[0])
				break
			}
		}
		u.Dead = append(u.Dead, [2]int64{at, back})
		if u.Kind == "player" {
			text := u.Name + " dies"
			if e.KillingAbility != 0 {
				text += " to " + b.r.Abilities[b.abil(e.KillingAbility)]
			}
			if k := b.unit(e.KillerID, e.KillerInstance); k >= 0 {
				text += " (" + b.r.Units[k].Name + ")"
			}
			b.moment(at, "death", text, i)
		}
	}
}

func (b *replayBuilder) moment(t int64, kind, text string, unit int) {
	b.r.Moments = append(b.r.Moments, ReplayMoment{t, kind, text, unit})
}

func (b *replayBuilder) casts(ev []data.ReplayEvent) {
	open := map[[2]int]int{} // unit, ability -> index of the cast in progress
	for _, e := range ev {
		if e.Melee || e.AbilityGameID == meleeAbility || (e.Type != "cast" && e.Type != "begincast" && e.Type != "interrupt") {
			continue
		}
		at := e.Timestamp - b.start
		if e.Type == "interrupt" {
			by, v, spell := b.unit(e.SourceID, e.SourceInstance), b.unit(e.TargetID, e.TargetInstance), b.abil(e.ExtraAbility)
			if by < 0 || v < 0 {
				continue
			}
			if i, ok := open[[2]int{v, spell}]; ok && at-b.r.Casts[i].Start <= maxCastTime {
				b.r.Casts[i].End, b.r.Casts[i].Kicked = at, true
				delete(open, [2]int{v, spell})
			}
			name := b.r.Abilities[spell]
			b.r.Notes = append(b.r.Notes, ReplayNote{at, v, name + " interrupted by " + b.r.Units[by].Name})
			b.moment(at, "kick", fmt.Sprintf("%s interrupts %s (%s)", b.r.Units[by].Name, name, b.r.Units[v].Name), v)
			continue
		}
		u := b.unit(e.SourceID, e.SourceInstance)
		if u < 0 {
			continue
		}
		tgt, a := b.unit(e.TargetID, e.TargetInstance), b.abil(e.AbilityGameID)
		k := [2]int{u, a}
		if e.Type == "begincast" {
			open[k] = len(b.r.Casts)
			b.r.Casts = append(b.r.Casts, ReplayCast{Start: at, End: at + 1500, Source: u, Target: tgt, Ability: a})
			continue
		}
		if i, ok := open[k]; ok && at-b.r.Casts[i].Start <= maxCastTime {
			b.r.Casts[i].End, b.r.Casts[i].Target, b.r.Casts[i].Finished = at, tgt, true
		} else {
			b.r.Casts = append(b.r.Casts, ReplayCast{Start: at, End: at, Source: u, Target: tgt, Ability: a, Finished: true})
		}
		delete(open, k)
	}
	sort.SliceStable(b.r.Casts, func(i, j int) bool { return b.r.Casts[i].Start < b.r.Casts[j].Start })
}

// logs fills the log of each unit, the auras, the hits on players, and the notes.
func (b *replayBuilder) logs(ev []data.ReplayEvent) {
	health := map[int][2]int{} // last known health and health % of a unit
	open := map[[2]int]int{}   // unit, ability -> index of the aura that is on
	for _, e := range ev {
		at := e.Timestamp - b.start
		v := b.unit(e.TargetID, e.TargetInstance)
		src := b.unit(e.SourceID, e.SourceInstance)
		if e.MaxHitPoints > 0 && e.ResourceActor > 0 {
			who := src
			if e.ResourceActor == 2 {
				who = v
			}
			health[who] = [2]int{int(e.HitPoints), data.RoundInt(100 * e.HitPoints / e.MaxHitPoints)}
		}
		if v < 0 {
			if e.Type != "cast" || src < 0 {
				continue
			}
			v = src // a cast without a target is a cast on oneself, for potions and cooldowns
		}
		if b.r.Units[v].Kind == "pet" {
			continue
		}
		add := func(unit, kind, other, ability, amount, absorbed, over int) {
			h, ok := health[unit]
			if !ok {
				h = [2]int{-1, 100}
			}
			b.r.Units[unit].Log = append(b.r.Units[unit].Log, [10]int{int(at), kind, other, ability, amount, absorbed, over, h[0], h[1], e.HitType})
		}
		switch e.Type {
		case "damage":
			a := b.abil(e.AbilityGameID)
			add(v, LogDamage, src, a, int(e.Amount), int(e.Absorbed), int(e.Overkill))
			if b.r.Units[v].Kind == "player" {
				b.r.Hits = append(b.r.Hits, ReplayHit{at, src, v, a, int(e.Amount)})
			}
		case "heal":
			add(v, LogHeal, src, b.abil(e.AbilityGameID), int(e.Amount), 0, int(e.Overheal))
		case "death":
			if !e.Feign {
				health[v] = [2]int{0, 0}
				a := -1
				if e.KillingAbility != 0 {
					a = b.abil(e.KillingAbility)
				}
				add(v, LogDeath, b.unit(e.KillerID, e.KillerInstance), a, 0, 0, 0)
			}
		case "resurrect":
			add(v, LogResurrect, src, b.abil(e.AbilityGameID), 0, 0, 0)
		case "dispel":
			a := b.abil(e.ExtraAbility)
			add(v, LogDispel, src, a, 0, 0, 0)
			b.r.Notes = append(b.r.Notes, ReplayNote{at, v, b.r.Abilities[a] + " dispelled"})
		case "cast":
			// a spell that heals or saves at once has no buff to show
			if n := baseName(b.names[e.AbilityGameID]); src >= 0 && !e.Melee && isDefensive(n) && !b.givesAura(n) {
				add(v, LogDefensive, src, b.abil(e.AbilityGameID), 0, 0, 0)
			}
		case "applybuff", "applydebuff", "removebuff", "removedebuff":
			n := baseName(b.names[e.AbilityGameID])
			def := isDefensive(n)
			if e.Type == "applydebuff" && b.enemy(v) && taunts[n] && src >= 0 {
				b.r.Notes = append(b.r.Notes, ReplayNote{at, v, b.r.Units[src].Name + ": " + n})
			}
			// debuffs count only from enemies; players put many harmless ones on themselves
			bad := (e.Type == "applydebuff" || e.Type == "removedebuff") && b.r.Units[v].Kind == "player" && (src < 0 || b.enemy(src))
			if !def && !bad {
				continue
			}
			a := b.abil(e.AbilityGameID)
			k := [2]int{v, a}
			start, end := LogDefensive, LogDefensiveEnd
			if !def {
				start, end = LogDebuff, LogDebuffEnd
			}
			if i, ok := open[k]; ok {
				b.r.Auras[i].To = at
				delete(open, k)
			}
			if e.Type == "applybuff" || e.Type == "applydebuff" {
				open[k] = len(b.r.Auras)
				b.r.Auras = append(b.r.Auras, ReplayAura{v, a, src, at, b.r.Duration, def})
				add(v, start, src, a, 0, 0, 0)
			} else {
				add(v, end, src, a, 0, 0, 0)
			}
		}
	}
}

// givesAura tells if a defensive is logged as a buff, so its cast needs no row of its own.
func (b *replayBuilder) givesAura(name string) bool { return b.auraNames[name] }

func (b *replayBuilder) posAt(i int, t int64) (x, y int, ok bool) {
	tr := b.r.Units[i].Track
	if len(tr) == 0 {
		return 0, 0, false
	}
	n := sort.Search(len(tr), func(k int) bool { return int64(tr[k][0]) > t })
	if n == 0 || n == len(tr) {
		p := tr[max(0, n-1)]
		return p[1], p[2], true
	}
	p, q := tr[n-1], tr[n]
	f := float64(t-int64(p[0])) / float64(q[0]-p[0])
	return p[1] + int(f*float64(q[1]-p[1])), p[2] + int(f*float64(q[2]-p[2])), true
}

func (b *replayBuilder) zones(ev []data.ReplayEvent) {
	last := map[[2]int]int{} // source, ability -> zone
	for _, e := range ev {
		if e.Type != "cast" && e.Type != "summon" && e.Type != "applybuff" && e.Type != "removebuff" {
			continue
		}
		z, ok := areas[baseName(b.names[e.AbilityGameID])]
		if !ok || (e.Type == "cast") != (z.kind == areaPulse || z.kind == areaGround) || (e.Type == "summon") != (z.kind == areaTotem) {
			continue
		}
		src, at := b.unit(e.SourceID, e.SourceInstance), e.Timestamp-b.start
		if src < 0 {
			continue
		}
		a := b.abil(e.AbilityGameID)
		k := [2]int{src, a}
		if i, ok := last[k]; ok && z.kind != areaPulse {
			b.r.Zones[i].To = min(b.r.Zones[i].To, at) // one at a time: the new one ends the old one
		}
		if e.Type == "removebuff" {
			continue
		}
		place, follow := src, -1
		if z.kind == areaAura || z.kind == areaPulse {
			follow = src
		}
		if t := b.unit(e.TargetID, e.TargetInstance); z.kind == areaTotem && t >= 0 && len(b.r.Units[t].Track) > 0 {
			place = t
		}
		x, y, ok := b.posAt(place, at)
		if !ok {
			continue
		}
		last[k] = len(b.r.Zones)
		b.r.Zones = append(b.r.Zones, ReplayZone{at, min(at+z.millis, b.r.Duration), src, a, follow, x, y, z.yards})
	}
}

// bursts finds enemy spells that hit three or more players within 300 ms.
func (b *replayBuilder) bursts() {
	type group struct {
		t    int64
		hit  map[int]bool
		u, a int
	}
	open := map[[2]int]*group{}
	var all []*group
	for _, h := range b.r.Hits {
		if !b.enemy(h.Source) || b.r.Abilities[h.Ability] == "Melee" {
			continue
		}
		k := [2]int{h.Source, h.Ability}
		g := open[k]
		if g == nil || h.T-g.t > 300 {
			g = &group{h.T, map[int]bool{}, h.Source, h.Ability}
			open[k] = g
			all = append(all, g)
		}
		g.hit[h.Target] = true
	}
	for _, g := range all {
		if len(g.hit) < 3 {
			continue
		}
		living := 0
		for _, u := range b.r.Units {
			if u.Kind != "player" || len(u.Track) == 0 {
				continue
			}
			living++
			for _, d := range u.Dead {
				if g.t >= d[0] && g.t < d[1] {
					living--
				}
			}
		}
		b.r.Bursts = append(b.r.Bursts, ReplayBurst{g.t, g.u, g.a, len(g.hit), len(g.hit) >= 5 && 10*len(g.hit) >= 6*living})
	}
}

func (b *replayBuilder) enemy(i int) bool {
	return i >= 0 && (b.r.Units[i].Kind == "boss" || b.r.Units[i].Kind == "add")
}

// actingTanks marks a player as a tank if most swings of a boss hit that player. The API gives
// the role from the spec, so a Fury Warrior who tanks one boss of a council is "dps" there.
func (b *replayBuilder) actingTanks() {
	swings, total := map[[2]int]int{}, map[int]int{}
	for _, h := range b.r.Hits {
		if b.enemy(h.Source) && b.r.Units[h.Source].Kind == "boss" && b.r.Abilities[h.Ability] == "Melee" {
			swings[[2]int{h.Source, h.Target}]++
			total[h.Source]++
		}
	}
	for k, n := range swings {
		if u := &b.r.Units[k[1]]; u.Kind == "player" && n >= 10 && 2*n > total[k[0]] {
			u.Role = "tank"
		}
	}
}

func (b *replayBuilder) targets() {
	type at struct {
		t int64
		v int
	}
	melee, spell := map[int][]at{}, map[int][]at{}
	for _, h := range b.r.Hits {
		if b.enemy(h.Source) && b.r.Abilities[h.Ability] == "Melee" {
			melee[h.Source] = append(melee[h.Source], at{h.T, h.Target})
		}
	}
	for _, c := range b.r.Casts {
		if b.enemy(c.Source) && c.Finished && c.Target >= 0 && b.r.Units[c.Target].Kind == "player" {
			spell[c.Source] = append(spell[c.Source], at{c.End, c.Target})
		}
	}
	for i := range b.r.Units {
		list, by := melee[i], "melee"
		if len(list) < 5 && len(spell[i]) > len(list) {
			list, by = spell[i], "cast"
		}
		var cur *ReplayTarget
		for _, x := range list {
			if cur != nil && x.t-cur.To <= targetHold-targetTail {
				if cur.Target == x.v {
					cur.To = x.t + targetTail
					continue
				}
				cur.To = min(cur.To, x.t)
			}
			b.r.Targets = append(b.r.Targets, ReplayTarget{i, x.v, x.t, x.t + targetTail, by})
			cur = &b.r.Targets[len(b.r.Targets)-1]
		}
	}
}

// moments finds waves of adds, adds and bosses that hit players who are not tanks, and
// bosses that change between tanks.
func (b *replayBuilder) moments() {
	r := b.r
	// waves: adds that appear within 5 seconds of each other
	var adds []int
	for i, u := range r.Units {
		if u.Kind == "add" && len(u.Track) > 0 {
			adds = append(adds, i)
		}
	}
	sort.Slice(adds, func(i, j int) bool { return r.Units[adds[i]].From < r.Units[adds[j]].From })
	waves, grouped := map[string][]ReplayMoment{}, map[string]bool{}
	for i := 0; i < len(adds); {
		j, first := i, r.Units[adds[i]]
		for j < len(adds) && r.Units[adds[j]].From-first.From <= 5000 && r.Units[adds[j]].Name == first.Name {
			j++
		}
		waves[first.Name] = append(waves[first.Name], ReplayMoment{first.From, "adds", fmt.Sprintf("%d× %s", j-i, first.Name), adds[i]})
		if j-i > 1 {
			grouped[first.Name] = true
		}
		i = j
	}
	for name, w := range waves {
		// adds that come one by one, all the time, are one moment
		if n := len(w); n >= 6 && !grouped[name] {
			every := float64(w[n-1].T-w[0].T) / float64(n-1) / 1000
			w[0].Text = fmt.Sprintf("%s: %d, one every %.0f s until %d:%02d", name, n, every, w[n-1].T/60000, w[n-1].T/1000%60)
			w = w[:1]
		}
		r.Moments = append(r.Moments, w...)
	}
	// melee hits on players who are not tanks, as episodes per player and enemy name
	type ep struct {
		first, last int64
		hits, dmg   int
		enemy       string
		v           int
	}
	open := map[string]*ep{}
	var eps []*ep
	for _, h := range r.Hits {
		if !b.enemy(h.Source) || r.Abilities[h.Ability] != "Melee" || r.Units[h.Target].Kind != "player" || r.Units[h.Target].Role == "tank" {
			continue
		}
		n := r.Units[h.Source].Name
		k := fmt.Sprint(h.Target, n)
		e := open[k]
		if e == nil || h.T-e.last > 5000 {
			e = &ep{first: h.T, enemy: n, v: h.Target}
			open[k] = e
			eps = append(eps, e)
		}
		e.last, e.hits, e.dmg = h.T, e.hits+1, e.dmg+h.Amount
	}
	for _, e := range eps {
		if e.hits < 3 && e.dmg < 2000 {
			continue
		}
		u, swings := r.Units[e.v], "swings"
		if e.hits == 1 {
			swings = "swing"
		}
		r.Moments = append(r.Moments, ReplayMoment{e.first, "loose",
			fmt.Sprintf("%s on %s (%s): %d %s, %s damage", e.enemy, u.Name, u.Role, e.hits, swings, K(float64(e.dmg))), e.v})
	}
	// a boss that moves from one tank to another
	last := map[int]int{}
	for _, t := range r.Targets {
		if r.Units[t.Enemy].Kind != "boss" || t.By != "melee" || r.Units[t.Target].Role != "tank" {
			continue
		}
		if p, ok := last[t.Enemy]; ok && p != t.Target {
			r.Moments = append(r.Moments, ReplayMoment{t.From, "swap",
				fmt.Sprintf("%s: %s → %s", r.Units[t.Enemy].Name, r.Units[p].Name, r.Units[t.Target].Name), t.Enemy})
		}
		last[t.Enemy] = t.Target
	}
	sort.SliceStable(r.Moments, func(i, j int) bool { return r.Moments[i].T < r.Moments[j].T })
}
