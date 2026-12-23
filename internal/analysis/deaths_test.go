package analysis

import (
	"strings"
	"testing"
)

// deathPull is a pull in which the boss kills a tank from 90% in 2 s, at 20 s.
func deathPull(id int, start int64, kill bool, tank string, defensive int64) *Replay {
	at := func(x int) [][5]int { return [][5]int{{0, x, 0, 0, 100}, {19500, x, 0, 0, 100}, {30000, x, 0, 0, 100}} }
	r := &Replay{Boss: "Boss", FightID: id, Start: start, Duration: 30000, Kill: kill, Abilities: []string{"Melee", "Maul", "Shield Wall", "Heal", "Healing Potion"},
		Units: []ReplayUnit{
			{Name: "Boss", Kind: "boss", Track: at(0)},
			{Name: tank, Kind: "player", Role: "tank", Track: at(0), Dead: [][2]int64{{20000, 30000}},
				Log: [][10]int{{17000, LogDamage, 0, 0, 100, 0, 0, 900, 90, 1}, {19000, LogDamage, 0, 0, 400, 0, 0, 500, 50, 1}, {20000, LogDamage, 0, 1, 500, 0, 200, 0, 0, 1}, {20000, LogDeath, 0, 1, 0, 0, 0, 0, 0, 0}}},
			{Name: "Near", Kind: "player", Role: "healer", Track: at(3000), Mana: [][2]int64{{0, 100}, {15000, 12}}},
			{Name: "Far", Kind: "player", Role: "healer", Track: at(6000)},
		},
		Casts: []ReplayCast{{Start: 19000, End: 20500, Source: 2, Target: -1, Ability: 3, Finished: true}, {Start: 18500, End: 19500, Source: 3, Target: 1, Ability: 3, Finished: true}},
	}
	for i := 0; i < 5; i++ {
		r.Hits = append(r.Hits, ReplayHit{int64(i * 1000), 0, 1, 0, 1})
	}
	if defensive > 0 {
		r.Units[1].Log = append([][10]int{{int(defensive), LogDefensive, 1, 2, 0, 0, 0, 900, 90, 0}}, r.Units[1].Log...)
	}
	return r
}

func TestReviewDeaths(t *testing.T) {
	n := ReviewDeaths([]*Replay{
		deathPull(1, 0, false, "Anna", 1000),
		deathPull(2, 60000, false, "Anna", 0),
		deathPull(3, 600000, false, "Anna", 1000), // 10 min after the first use
		deathPull(4, 1500000, true, "Bert", 0),
	})
	d := n.Deaths[1]
	if d.Verdict != "burst" || d.FromPct != 90 || d.Millis != 3000 || d.Overkill != 200 || d.Ability != "Maul" || d.Killer != "Boss" {
		t.Errorf("sequence = %+v", d)
	}
	if h := d.Healers; h[0].Name != "Near" || *h[0].Yards != 30 || *h[0].Mana != 12 || h[0].OnHim || !h[0].Unclear || !h[1].OnHim || *h[1].Yards != 60 {
		t.Errorf("healers = %+v", h)
	}
	// 79 s after a use in the pull before: two uses were never nearer than 10 min
	if c := d.Own[0]; c.Name != "Shield Wall" || c.ThisPull || *c.Ago != 79000 || c.Ready == nil || *c.Ready {
		t.Errorf("cooldown = %+v", c)
	}
	// used in this pull, and never two times in one pull: not known
	if c := n.Deaths[2].Own[0]; !c.ThisPull || c.Ready != nil {
		t.Errorf("cooldown in this pull = %+v", c)
	}
	all := strings.Join(n.Patterns, "\n")
	for _, want := range []string{"First death: Anna (tank) in 3 of 4", "In 3 of those 4, Anna took most of its swings. In the kill it was Bert.", "Burst: 4 of 4", "A tank dies first in 4 of 4"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "probably had one ready") {
		t.Error("a defensive on cooldown, or of unknown state, is not ready")
	}
}

func TestReviewNoDeaths(t *testing.T) {
	r := deathPull(1, 0, true, "Anna", 0)
	r.Units[1].Dead = nil
	if n := ReviewDeaths([]*Replay{r}); len(n.Deaths) != 0 || len(n.Patterns) != 0 || len(n.Pulls) != 1 {
		t.Errorf("%+v", n)
	}
}
