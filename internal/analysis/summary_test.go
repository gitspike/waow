package analysis

import "testing"

func TestSummary(t *testing.T) {
	still := func(x int, hp ...int) [][5]int {
		var out [][5]int
		for i, h := range hp {
			out = append(out, [5]int{i * 5000, x, 0, 0, h})
		}
		return out
	}
	r := &Replay{Duration: 10000, Kill: true, Abilities: []string{"Melee"}, Units: []ReplayUnit{
		{Name: "A", Kind: "boss", Track: still(0, 100, 50, 0), Log: [][10]int{{0, LogDamage, 2, 0, 5000}}},
		{Name: "B", Kind: "boss", Track: still(3000, 100, 60, 70)}, // healed at the end
		{Name: "T", Kind: "player", Role: "tank", Track: still(0, 100)},
		{Name: "H", Kind: "player", Role: "healer", Track: still(0, 100), Dead: [][2]int64{{1, 2}}, Log: [][10]int{{0, LogHeal, 3, 0, 2000}}},
		{Name: "Add", Kind: "add", Track: still(0, 100), From: 1000, To: 5000, Log: [][10]int{{0, LogDamage, 2, 0, 1000}}},
	}, Hits: []ReplayHit{{0, 4, 3, 0, 300}, {0, 4, 2, 0, 700}}, Moments: []ReplayMoment{{Kind: "kick"}}}
	s := Summary(r)
	if s.BossDmg != 500 || s.AddDmg != 100 || s.Healing != 200 || s.Taken != 100 || s.LooseAdds != 30 || s.Adds != 1 || s.AddLife != 4 {
		t.Errorf("amounts: %+v", s)
	}
	if s.Tanks != 1 || s.Healers != 1 || s.DPS != 0 || s.Deaths != 1 || s.Kicks != 1 || s.Spread == nil || *s.Spread != 30 {
		t.Errorf("counts: %+v", s)
	}
	// the mean health is 100, 55, 35; the kill gives the rest
	if h := s.Health; h[100] != 0 || h[99] != 5000 || h[55] != 5000 || h[54] != 10000 || h[0] != 10000 {
		t.Errorf("health times: %v", h)
	}
	r.Kill = false
	if h := Summary(r).Health; h[29] != -1 {
		t.Errorf("a wipe never gets there: %v", h[29])
	}
}
