package grade

import (
	"encoding/json"
	"testing"
)

// The numbers come from a trial on a real Fury Warrior kill (2:28) against 10 top players.

func TestRatio(t *testing.T) {
	cases := []struct {
		name string
		me   float64
		ref  Ref
		want Grade
	}{
		{"Heroic Strike casts/min", 10.51, Ref{Median: 13.94, P10: 9, P90: 16.93, N: 10}, B},
		{"Execute casts/min", 5.26, Ref{Median: 5.51, P90: 6.25, N: 10}, A},
		{"Overpower never used", 0, Ref{Median: 1.78, P90: 4.05, N: 10}, F},
		{"at p90", 17, Ref{Median: 13.94, P90: 16.93, N: 10}, SPlus},
		{"at median", 13.94, Ref{Median: 13.94, P90: 16.93, N: 10}, S},
		{"too few references", 20, Ref{Median: 13.94, P90: 16.93, N: 4}, Unknown},
	}
	for _, c := range cases {
		if got := Ratio(c.me, c.ref); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestInverse(t *testing.T) {
	// damage taken per second: 100 vs median 173, p10 110
	if g := Inverse(100.4, Ref{Median: 173.4, P10: 110, P90: 262, N: 10}); g != SPlus {
		t.Errorf("damage taken below p10: %v", g)
	}
	// boss melee 29/s vs median 18.7, p10 0
	if g := Inverse(29, Ref{Median: 18.7, P90: 50.2, N: 10}); g != C {
		t.Errorf("boss melee: %v, want C", g)
	}
	if g := Inverse(5, Ref{N: 10}); g != F {
		t.Errorf("nobody else takes it: %v, want F", g)
	}
}

func TestCeiling(t *testing.T) {
	ref := Ref{Median: 97.63, P10: 96.5, P90: 98.67, N: 10}
	if g := Ceiling(98.11, ref, 100); g != S {
		t.Errorf("active 98.1%%: %v, want S", g)
	}
	if g := Ceiling(98.8, ref, 100); g != SPlus {
		t.Errorf("active 98.8%%: %v, want S+", g)
	}
	if g := Ceiling(88, ref, 100); g != F {
		t.Errorf("active 88%%: %v, want F (a plain ratio would give A)", g)
	}
}

func TestUses(t *testing.T) {
	pct := func(v float64) *float64 { return &v }
	// Death Wish: 1 of 1, first use at 79% of the fight vs 66% for top players: on time
	if g := Uses(1, 1, pct(79), pct(66)); g != S {
		t.Errorf("on time: %v", g)
	}
	if g := Uses(1, 1, pct(90), pct(66)); g != A {
		t.Errorf("late: %v, want A", g)
	}
	if g := Uses(0, 1, nil, pct(66)); g != F {
		t.Errorf("never: %v, want F", g)
	}
	if g := Uses(1, 2, pct(60), pct(50)); g != D {
		t.Errorf("half: %v, want D", g)
	}
}

func TestChecklistStepCap(t *testing.T) {
	if g := Checklist(2, 0); g != B {
		t.Errorf("two missing elixirs: %v, want B", g)
	}
	if g := Checklist(0, 1); g != B {
		t.Errorf("missing flask: %v, want B", g)
	}
	if g := Checklist(9, 0); g != F {
		t.Errorf("floor: %v", g)
	}
	if g := Step(S, -3); g != SPlus {
		t.Errorf("ceiling: %v", g)
	}
	if g := Cap(SPlus, C); g != C {
		t.Errorf("cap: %v", g)
	}
	if Cap(Unknown, C) != Unknown || Step(Unknown, 1) != Unknown {
		t.Error("Unknown must stay Unknown")
	}
}

func TestCombine(t *testing.T) {
	// rotation, weighted by the top players' damage share
	rot := []Item{
		{Name: "Heroic Strike", Grade: B, Weight: 15.7},
		{Name: "Bloodthirst", Grade: B, Weight: 9.9},
		{Name: "Whirlwind", Grade: B, Weight: 9.5},
		{Name: "Execute", Grade: A, Weight: 15.9},
		{Name: "Overpower", Grade: F, Weight: 2.1},
		{Name: "Spearing Strike", Grade: F, Weight: 2.1},
		{Name: "no data", Grade: Unknown, Weight: 50},
	}
	g, p := Combine(rot)
	if g != B || p < 6.7 || p > 6.8 {
		t.Errorf("rotation: %v (%.2f), want B (6.76)", g, p)
	}
	if g, _ := Combine([]Item{{Grade: Unknown, Weight: 1}}); g != Unknown {
		t.Errorf("only unknown: %v", g)
	}
}

func TestJSON(t *testing.T) {
	b, _ := json.Marshal(Item{Name: "x", Grade: SPlus})
	if string(b) != `{"name":"x","grade":"S+","weight":0,"text":""}` {
		t.Errorf("json: %s", b)
	}
}
