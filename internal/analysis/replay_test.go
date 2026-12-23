package analysis

import (
	"sort"
	"testing"

	"github.com/gitspike/waow/internal/data"
)

func ip(v int) *int { return &v }

func testReplay() *Replay {
	var t data.ReplayInfo
	t.MasterData.Actors = []data.Actor{{ID: 1, Name: "Tank", Type: "Player", SubType: "Warrior"}, {ID: 2, Name: "Healer", Type: "Player", SubType: "Priest"},
		{ID: 5, Name: "Mage", Type: "Player", SubType: "Mage"}, {ID: 3, Name: "Boss", Type: "NPC", SubType: "Boss"}, {ID: 4, Name: "Add", Type: "NPC", SubType: "NPC"}}
	for id, n := range map[int]string{50: "Bolt", 51: "Shield Wall (Rank 1)", 52: "Curse", 53: "Consecration (Rank 5)", 54: "Quake", 55: "Lay on Hands"} {
		t.MasterData.Abilities = append(t.MasterData.Abilities, data.ReplayAbility{GameID: id, Name: n, School: "8"})
	}
	t.PD.Data.PlayerDetails = map[string][]data.PlayerDetail{"dps": {{ID: 1}}, "healers": {{ID: 2}}}
	var ev []data.ReplayEvent
	hit := func(ms int64, src, inst, tgt, x int) {
		ev = append(ev, data.ReplayEvent{Timestamp: 1000 + ms, Type: "damage", SourceID: src, SourceInstance: inst, TargetID: tgt, AbilityGameID: 1,
			Amount: 100, ResourceActor: 2, X: ip(x), Y: ip(0), Facing: ip(-157), HitPoints: 50, MaxHitPoints: 100})
	}
	for i := int64(0); i < 12; i++ {
		hit(i*2000, 3, 0, 1, 0)
	}
	for i := int64(0); i < 3; i++ {
		hit(5000+i*1000, 4, 2, 2, 1000)
	}
	for _, inst := range []int{1, 2} {
		ev = append(ev, data.ReplayEvent{Timestamp: 5000, Type: "damage", SourceID: 1, TargetID: 4, TargetInstance: inst, ResourceActor: 2, X: ip(500), Y: ip(100 * inst), HitPoints: 1, MaxHitPoints: 1},
			data.ReplayEvent{Timestamp: 9000, Type: "damage", SourceID: 1, TargetID: 4, TargetInstance: inst, ResourceActor: 2, X: ip(500), Y: ip(100 * inst), HitPoints: 1, MaxHitPoints: 1})
	}
	ev = append(ev,
		data.ReplayEvent{Timestamp: 9000, Type: "death", TargetID: 4, TargetInstance: 1},
		data.ReplayEvent{Timestamp: 21000, Type: "death", TargetID: 2, KillerID: 3, KillingAbility: 50},
		data.ReplayEvent{Timestamp: 15000, Type: "death", TargetID: 1, Feign: true},
		data.ReplayEvent{Timestamp: 2000, Type: "begincast", SourceID: 3, TargetID: 2, AbilityGameID: 50},
		data.ReplayEvent{Timestamp: 4000, Type: "cast", SourceID: 3, TargetID: 2, AbilityGameID: 50},
		data.ReplayEvent{Timestamp: 6000, Type: "begincast", SourceID: 3, TargetID: 2, AbilityGameID: 50},
		data.ReplayEvent{Timestamp: 6500, Type: "interrupt", SourceID: 1, TargetID: 3, AbilityGameID: 99, ExtraAbility: 50},
		data.ReplayEvent{Timestamp: 3000, Type: "applybuff", SourceID: 1, TargetID: 1, AbilityGameID: 51},
		data.ReplayEvent{Timestamp: 3000, Type: "cast", SourceID: 1, TargetID: -1, AbilityGameID: 51},
		data.ReplayEvent{Timestamp: 8000, Type: "removebuff", SourceID: 1, TargetID: 1, AbilityGameID: 51},
		data.ReplayEvent{Timestamp: 7000, Type: "cast", SourceID: 1, TargetID: 2, AbilityGameID: 55},
		data.ReplayEvent{Timestamp: 7000, Type: "applydebuff", SourceID: 3, TargetID: 2, AbilityGameID: 52},
		data.ReplayEvent{Timestamp: 9000, Type: "dispel", SourceID: 1, TargetID: 2, ExtraAbility: 52},
		data.ReplayEvent{Timestamp: 9000, Type: "removedebuff", SourceID: 3, TargetID: 2, AbilityGameID: 52},
		data.ReplayEvent{Timestamp: 10000, Type: "cast", SourceID: 1, TargetID: -1, AbilityGameID: 53},
	)
	for i := 0; i < 3; i++ {
		ev = append(ev, data.ReplayEvent{Timestamp: 12000, Type: "damage", SourceID: 3, TargetID: []int{1, 2, 5}[i], AbilityGameID: 54, Amount: 10})
	}
	sort.SliceStable(ev, func(i, j int) bool { return ev[i].Timestamp < ev[j].Timestamp })
	return BuildReplay("code", data.Fight{ID: 1, Name: "Boss", StartTime: 1000, EndTime: 31000}, t, ev)
}

func TestReplayUnits(t *testing.T) {
	r := testReplay()
	u := map[string][]ReplayUnit{}
	for _, x := range r.Units {
		u[x.Name] = append(u[x.Name], x)
	}
	if len(u["Add"]) != 2 {
		t.Fatalf("each instance of an add is one unit, got %d", len(u["Add"]))
	}
	if a := u["Add"]; a[0].To != 8000 || a[1].To != 11000 {
		t.Errorf("a dead add ends at its death, a living one 3 s after its last sample: %d, %d", a[0].To, a[1].To)
	}
	for _, x := range r.Units {
		if x.Track == nil {
			t.Errorf("%s: the track must be a list in the JSON, not null", x.Name)
		}
	}
	if u["Tank"][0].Role != "tank" {
		t.Error("the player who takes most boss swings is a tank")
	}
	if p := u["Tank"][0].Track[0]; p != [5]int{0, -500, -100, 157, 50} {
		t.Errorf("sample = %v", p)
	}
	if d := u["Healer"][0].Dead; len(d) != 1 || d[0] != [2]int64{20000, 30000} {
		t.Errorf("dead = %v", d)
	}
}

func TestReplayCastsAndMoments(t *testing.T) {
	r := testReplay()
	var bolts []ReplayCast
	for _, c := range r.Casts {
		if r.Abilities[c.Ability] == "Bolt" {
			bolts = append(bolts, c)
		}
	}
	r.Casts = bolts
	if len(r.Casts) != 2 || !r.Casts[0].Finished || r.Casts[0].End != 3000 || r.Casts[1].Finished || !r.Casts[1].Kicked || r.Casts[1].End != 5500 {
		t.Errorf("casts = %+v", r.Casts)
	}
	got := map[string]string{}
	for _, m := range r.Moments {
		got[m.Kind] = m.Text
	}
	if got["adds"] != "2× Add" || got["loose"] != "Add on Healer (healer): 3 swings, 300 damage" || got["death"] != "Healer dies to Bolt (Boss)" || got["kick"] != "Tank interrupts Bolt (Boss)" {
		t.Errorf("moments = %v", got)
	}
	for _, x := range r.Targets {
		if r.Units[x.Enemy].Name == "Boss" && (x.From != 0 || x.To != 24500) {
			t.Errorf("one unbroken target expected: %+v", x)
		}
	}
}

func TestReplayLog(t *testing.T) {
	r := testReplay()
	count := map[string]map[int]int{}
	for _, u := range r.Units {
		count[u.Name] = map[int]int{}
		for _, l := range u.Log {
			count[u.Name][l[1]]++
		}
	}
	// a defensive with a buff is one row, not a cast row and a buff row; a feigned death is no death
	if c := count["Tank"]; c[LogDamage] != 13 || c[LogDefensive] != 1 || c[LogDefensiveEnd] != 1 || c[LogDeath] != 0 {
		t.Errorf("tank log = %v", c)
	}
	if c := count["Healer"]; c[LogDefensive] != 1 || c[LogDebuff] != 1 || c[LogDebuffEnd] != 1 || c[LogDispel] != 1 || c[LogDeath] != 1 {
		t.Errorf("healer log = %v", c)
	}
	if len(r.Auras) != 2 || r.Auras[0].From != 2000 || r.Auras[0].To != 7000 || !r.Auras[0].Defensive || r.Auras[1].Defensive {
		t.Errorf("auras = %+v", r.Auras)
	}
	if len(r.Zones) != 1 || r.Zones[0].From != 9000 || r.Zones[0].To != 17000 || r.Zones[0].Follow != -1 {
		t.Errorf("zones = %+v", r.Zones)
	}
	if len(r.Bursts) != 1 || r.Bursts[0].Players != 3 {
		t.Errorf("bursts = %+v", r.Bursts)
	}
}
