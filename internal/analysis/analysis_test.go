package analysis

import (
	"math"
	"strings"
	"testing"
)

func TestMedianQuantile(t *testing.T) {
	if m := Median([]float64{3, 1, 2}); m != 2 {
		t.Errorf("median odd = %v", m)
	}
	if m := Median([]float64{4, 1, 2, 3}); m != 2.5 {
		t.Errorf("median even = %v", m)
	}
	if m := Median(nil); m != 0 {
		t.Errorf("median empty = %v", m)
	}
	// Python: q([1,2,3,4], .25) = 1.75
	if q := Quantile([]float64{4, 3, 2, 1}, .25); q != 1.75 {
		t.Errorf("q25 = %v", q)
	}
	vals := []float64{10, 1, 9, 2, 8, 3, 7, 4, 6, 5}
	d := dist(vals)
	if math.Abs(d.P10-1.9) > 1e-9 || math.Abs(d.P90-9.1) > 1e-9 {
		t.Errorf("p10 = %v, p90 = %v, want 1.9 and 9.1", d.P10, d.P90)
	}
}

func TestFmt(t *testing.T) {
	cases := map[float64]string{0: "0:00", 59.4: "0:59", 59.5: "1:00", 60.5: "1:00", 61.5: "1:02", 320: "5:20"}
	for in, want := range cases {
		if got := FmtS(in); got != want {
			t.Errorf("FmtS(%v) = %s, want %s (Python rounds half to even)", in, got, want)
		}
	}
	if FmtT(nil) != "never" {
		t.Error("FmtT(nil) should be never")
	}
	if K(1530) != "1.5k" || K(999) != "999" {
		t.Errorf("K: %s %s", K(1530), K(999))
	}
}

func TestBuffOwner(t *testing.T) {
	w := NewBuffWords([]string{"juju"}, []string{"songflower"})
	casts := map[string]bool{"Death Wish": true}
	cases := map[string]string{"Death Wish": "self", "Juju Power": "self", "Elixir of the Mongoose": "self",
		"Songflower Serenade": "raid", "Blessing of Might": "raid", "Flurry": "proc"}
	for name, want := range cases {
		if got := w.Owner(name, casts); got != want {
			t.Errorf("Owner(%s) = %s, want %s", name, got, want)
		}
	}
}

func prof(name string, dps, dur float64, cpm map[string]float64, first map[string]float64) Profile {
	p := Profile{Name: name, Amount: dps, Duration: dur, ActivePct: 98, CPM: cpm, Casts: map[string]int{},
		Timeline: map[string][]float64{}, Abilities: map[string]AbilityStat{}, Buffs: map[string]float64{}, TakenBy: map[string]float64{}}
	for a, c := range cpm {
		p.Casts[a] = int(c * dur / 60)
	}
	for a, t := range first {
		p.Timeline[a] = []float64{t}
	}
	return p
}

func TestCompareFindsMissedCooldown(t *testing.T) {
	cpm := map[string]float64{"Bloodthirst": 9, "Death Wish": 0.4}
	tops := []Profile{
		prof("A", 1200, 180, cpm, map[string]float64{"Death Wish": 10}),
		prof("B", 1100, 200, cpm, map[string]float64{"Death Wish": 12}),
		prof("C", 1000, 190, cpm, map[string]float64{"Death Wish": 8}),
	}
	me := prof("Me", 600, 300, map[string]float64{"Bloodthirst": 5}, nil)
	res := Compare(me, tops, NewBuffWords(nil, nil))
	if len(res.Findings) == 0 {
		t.Fatal("no findings")
	}
	f := res.Findings[0]
	if f.Kind != "cooldown" || f.Subject != "Death Wish" || f.Severity != 8 {
		t.Errorf("first finding = %+v", f)
	}
	var rot bool
	for _, f := range res.Findings {
		if f.Kind == "rotation" && f.Subject == "Bloodthirst" && strings.Contains(f.Text, "5.0 casts/min") {
			rot = true
		}
	}
	if !rot {
		t.Errorf("missing Bloodthirst rotation finding: %+v", res.Findings)
	}
}

func TestPartialReferences(t *testing.T) {
	me := prof("Me", 600, 300, nil, nil)
	me.TakenPS, me.Deaths = 500, []int{120}
	top := prof("A", 1200, 300, nil, nil)
	top.Partial = true
	res := Compare(me, []Profile{top}, NewBuffWords(nil, nil))
	for _, f := range res.Findings {
		if f.Kind == "damage_taken" || strings.Contains(f.Text, "top players died") {
			t.Errorf("finding from data that was not read: %s", f.Text)
		}
	}
	if res.NDefense != 0 || res.Findings[0].Kind != "death" {
		t.Errorf("own death must stay a finding: %+v", res)
	}
}

func TestTakenByAbility(t *testing.T) {
	me := prof("Me", 600, 200, nil, nil)
	me.TakenBy = map[string]float64{"Pulse": 2000, "Cleave": 1000}
	a := prof("A", 1200, 100, nil, nil)
	a.TakenBy = map[string]float64{"Pulse": 1000, "Swirl": 5000}
	b := prof("B", 1100, 100, nil, nil)
	b.TakenBy = map[string]float64{"Pulse": 1200}
	c := prof("C", 1000, 100, nil, nil)
	c.Partial = true // damage taken was not read: must not count
	c.TakenBy = map[string]float64{"Pulse": 9000}
	res := Compare(me, []Profile{a, b, c}, NewBuffWords(nil, nil))
	rows := map[string]AbilityTakenRow{}
	var order []string
	for _, r := range res.TakenBy {
		rows[r.Ability] = r
		order = append(order, r.Ability)
	}
	if len(order) != 3 || order[0] != "Swirl" {
		t.Fatalf("rows = %v, want 3 with Swirl first (biggest median)", order)
	}
	if p := rows["Pulse"]; p.Me != 10 || p.Median != 11 {
		t.Errorf("Pulse per second: me %v, median %v; want 10 and 11", p.Me, p.Median)
	}
	if s := rows["Swirl"]; s.Me != 0 || s.Present != 0.5 {
		t.Errorf("Swirl: me %v, present %v; want 0 and 0.5", s.Me, s.Present)
	}
	if res := Compare(me, []Profile{c}, NewBuffWords(nil, nil)); res.TakenBy != nil {
		t.Errorf("no full references: TakenBy = %+v, want nil", res.TakenBy)
	}
}

func TestAbilityName(t *testing.T) {
	for in, want := range map[string]string{"Cleave (Rank 5)": "Cleave", "Cleave": "Cleave", "Gift of the Wild (Rank 2)": "Gift of the Wild", "Form (Bear)": "Form (Bear)"} {
		if got := abilityName(in); got != want {
			t.Errorf("abilityName(%s) = %s", in, got)
		}
	}
}
