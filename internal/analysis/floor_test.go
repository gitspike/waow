package analysis

import "testing"

func TestWalkedFloor(t *testing.T) {
	line := func(origin int) *Replay { // walks 20 yards east from world x 1000 at world y 0
		r := &Replay{Origin: [2]int{origin, 0}, Units: []ReplayUnit{{Kind: "player"}, {Kind: "pet", Track: [][5]int{{0, 90000, 0, 0, 100}}}}}
		for i := 0; i <= 20; i++ {
			r.Units[0].Track = append(r.Units[0].Track, [5]int{i * 200, 1000 - origin + i*100, 0, 0, 100})
		}
		return r
	}
	a, b := line(0), line(5000) // the same walk, with another middle of the fight
	f := WalkedFloor([]*Replay{a, b})
	if f.Pulls != 2 || f.X != 800 || f.W != 49 || f.H != 9 || f.Y != -200 {
		t.Fatalf("two pulls must cover the same ground: %d pulls, x %d y %d, %d by %d", f.Pulls, f.X, f.Y, f.W, f.H)
	}
	mid := f.Cells[4*f.W+24]
	if mid == 0 || f.Cells[0] != 0 {
		t.Errorf("middle %d, corner %d", mid, f.Cells[0])
	}
	// a teleport is not ground, and a small island is left out
	a.Units[0].Track = append(a.Units[0].Track, [5]int{4200, 30000, 0, 0, 100})
	for i := 0; i < 300; i++ {
		a.Units[0].Track = append(a.Units[0].Track, [5]int{10000 + i*200, 1000 + i*20, 500 * (i % 3), 0, 100})
	}
	if f := WalkedFloor([]*Replay{a}); f.X+f.W*f.Cell > 10000 {
		t.Errorf("the island at 30000 must not be in the floor: up to %d", f.X+f.W*f.Cell)
	}
	if WalkedFloor([]*Replay{{}}) != nil {
		t.Error("no tracks, no floor")
	}
}
