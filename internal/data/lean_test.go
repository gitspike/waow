package data

import "testing"

func TestCastsTable(t *testing.T) {
	ab := []Ability{{1, "Hemorrhage"}, {2, "Vanish"}}
	ev := []Event{
		{Type: "cast", SourceID: 3, AbilityGameID: 1},
		{Type: "begincast", SourceID: 3, AbilityGameID: 1}, // started, not finished
		{Type: "cast", SourceID: 3, AbilityGameID: 1},
		{Type: "cast", SourceID: 4, AbilityGameID: 2}, // another raider
		{Type: "cast", SourceID: 3, AbilityGameID: 9}, // no name
	}
	es := castsTable(ev, 3, ab).Data.Entries
	if len(es) != 1 || es[0].Name != "Hemorrhage" || es[0].Total != 2 {
		t.Errorf("casts = %+v", es)
	}
}
