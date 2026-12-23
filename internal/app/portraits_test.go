package app

import (
	"reflect"
	"testing"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/data"
)

func TestPortraitPaths(t *testing.T) {
	icons := map[string]string{"A": "custom-icon-a.jpg", "B": "custom-icon-b.jpg", "Add": "custom-icon-c.jpg", "Plain": "NPC", "Anna": "custom-icon-d.jpg"}
	one := &analysis.Replay{Units: []analysis.ReplayUnit{{Name: "A", Kind: "boss"}, {Name: "Add", Kind: "add"}, {Name: "Plain", Kind: "add"}, {Name: "Anna", Kind: "player"}}}
	if got, want := portraitPaths(one, 7, icons, map[string]string{"Plain": "tree", "Other": "x"}), map[string]string{"A": "bosses/7-icon.jpg", "Add": "abilities/c.jpg", "Plain": "abilities/tree.jpg"}; !reflect.DeepEqual(got, want) {
		t.Errorf("one boss: %v", got)
	}
	council := &analysis.Replay{Units: []analysis.ReplayUnit{{Name: "A", Kind: "boss"}, {Name: "B", Kind: "boss"}}}
	if got, want := portraitPaths(council, 7, icons, nil), map[string]string{"A": "abilities/a.jpg", "B": "abilities/b.jpg"}; !reflect.DeepEqual(got, want) {
		t.Errorf("council: %v", got)
	}
}

func TestRankedGuild(t *testing.T) {
	k := make([]data.FightRanking, 2)
	k[0].Report = data.ReportRef{Code: "A", FightID: 1} // a kill without a guild
	k[1].Report = data.ReportRef{Code: "A", FightID: 2}
	k[1].Guild = &struct {
		Name string `json:"name"`
	}{"G"}
	for fight, want := range map[int]string{1: "", 2: "G", 3: ""} {
		if got := rankedGuild(k, "A", fight); got != want {
			t.Errorf("fight %d: %q", fight, got)
		}
	}
}
