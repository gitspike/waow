package app

import (
	"reflect"
	"testing"

	"github.com/gitspike/waow/internal/analysis"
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
