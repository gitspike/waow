package data

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const testCode = "AbCdEfGh12345678"

func testFile() *ReplayFile {
	x, y, f, zero := -501120, 7, -482, 0
	in := &ReplayFile{Meta: ReplayMeta{Code: "AbCdEfGh12345678", Host: "h", Fight: Fight{ID: 54, Name: "Boss", StartTime: 1000, EndTime: 9000}}}
	in.Info.MasterData.Abilities = []ReplayAbility{{GameID: 5, Name: "Bolt", School: "8"}, {GameID: 6, Name: "Not used", School: "1"}}
	in.Info.MasterData.Actors = []Actor{{ID: 1, Name: "Kåre"}, {ID: 9, Name: "Not here"}}
	in.Events = []ReplayEvent{
		{Timestamp: 1000, Type: "damage", SourceID: -1, TargetID: 1, TargetInstance: 2, AbilityGameID: 5, Amount: 12, Absorbed: 3, Overkill: 4, ResourceActor: 2,
			X: &x, Y: &y, Facing: &f, HitPoints: 1, MaxHitPoints: 2, Tick: true, AoE: true, Mana: 8, MaxMana: 9, HitType: 2, Blocked: 1, Unmitigated: 20, TargetMarker: 4},
		{Timestamp: 1500, Type: "death", TargetID: 1, KillerID: 3, KillingAbility: 5, Feign: true},
		{Timestamp: 1500, Type: "cast", SourceID: 1, Melee: true, ResourceActor: 1, X: &zero, Y: &zero, Facing: &zero, Stack: 3},
	}
	return in
}

func TestReplayStore(t *testing.T) {
	in, dir := testFile(), filepath.Join(t.TempDir(), "replays")
	if _, err := SaveReplay(dir, in); err != nil {
		t.Fatal(err)
	}
	out, err := LoadReplay(dir, in.Meta.Code, 54)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in.Events, out.Events) {
		t.Errorf("events changed:\n%+v\n%+v", in.Events, out.Events)
	}
	if md := out.Info.MasterData; len(md.Abilities) != 1 || len(md.Actors) != 1 || md.Actors[0].Name != "Kåre" {
		t.Errorf("only the used names are kept: %+v", md)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json.gz"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if l := ListReplays(dir); len(l) != 1 || l[0].Fight.Name != "Boss" {
		t.Errorf("list = %+v", l)
	}
	if _, err := LoadReplay(dir, "../../etc/passwd", 1); err == nil {
		t.Error("a bad code must not become a path")
	}
}

// Every field of an event must be in the file, or be left out on purpose.
func TestReplayColumnsCoverEvent(t *testing.T) {
	if got, want := len(replayColumns)+2, reflect.TypeOf(ReplayEvent{}).NumField()-1; got != want { // Power is not saved
		t.Errorf("%d columns for %d fields: add a column for the new field", got, want)
	}
}

var update = flag.Bool("update", false, "write the testdata file of the current replay version")

// testdata has one file of each version that was ever in use. All of them must open.
func TestReplayGoldenFiles(t *testing.T) {
	name := func(v int) string { return filepath.Join("testdata", fmt.Sprintf("replay_v%d.json.gz", v)) }
	if *update {
		dir := t.TempDir()
		p, err := SaveReplay(dir, testFile())
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		_ = os.MkdirAll("testdata", 0o755)
		if err := os.WriteFile(name(replayVersion), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for v := 1; v <= replayVersion; v++ {
		f, err := decodeReplay(name(v))
		if err != nil {
			t.Errorf("version %d: %v (a new version needs a file: go test ./internal/data -run Golden -update)", v, err)
			continue
		}
		if f.Meta.Format != v || len(f.Events) != 3 || f.Events[0].Amount != 12 || *f.Events[0].X != -501120 || f.Events[1].KillerID != 3 {
			t.Errorf("version %d reads as %+v", v, f)
		}
	}
}

func testRaw() *RawReplay {
	return &RawReplay{Meta: ReplayMeta{Code: testCode, Fight: Fight{ID: 7, Name: "Boss", StartTime: 100, EndTime: 900}},
		Info: json.RawMessage(`{"reportData":{"report":{"masterData":{"abilities":[{"gameID":5,"name":"Bolt <1>","type":"8"}],"actors":[{"id":1,"name":"A"}]}}}}`),
		Pages: []json.RawMessage{
			json.RawMessage(`{"reportData":{"report":{"events":{"data":[{"timestamp":100,"type":"cast","sourceID":1,"abilityGameID":5,"newField":1,"classResources":[{"amount":3,"max":9,"type":0}]}],"nextPageTimestamp":200}}}}`),
			json.RawMessage(`{"reportData":{"report":{"events":{"data":[{"timestamp":200,"type":"death","targetID":1}],"nextPageTimestamp":null}}}}`)}}
}

func withVersion(t *testing.T, v int) {
	old := replayVersion
	replayVersion = v
	t.Cleanup(func() { replayVersion = old })
}

func TestReplayVersions(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadReplay(dir, testCode, 7); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("not saved: %v", err)
	}
	raw := testRaw()
	if err := SaveRawReplay(dir, raw); err != nil {
		t.Fatal(err)
	}
	back, err := LoadRawReplay(dir, testCode, 7)
	if err != nil || !reflect.DeepEqual(raw, back) {
		t.Fatalf("the raw file must keep the answers unchanged, also fields we do not know: %v\n%s", err, back.Pages)
	}
	// only a raw file: the efficient one is made from it
	f, err := LoadReplay(dir, testCode, 7)
	if err != nil || len(f.Events) != 2 || f.Events[0].Mana != 3 || f.Meta.Format != replayVersion {
		t.Fatalf("from raw: %+v %v", f, err)
	}
	path, _ := replayPath(dir, testCode, 7)
	// an old file with a raw file is made again in the new version
	withVersion(t, replayVersion+1)
	if f, err = LoadReplay(dir, testCode, 7); err != nil || f.Meta.Format != replayVersion {
		t.Fatalf("old with raw: %+v %v", f, err)
	}
	if m, _ := readReplay(path, nil); m.Format != replayVersion {
		t.Error("the new version must be on disk")
	}
	// a broken file too
	_ = os.WriteFile(path, []byte("x"), 0o644)
	if _, err = LoadReplay(dir, testCode, 7); err != nil {
		t.Errorf("broken with raw: %v", err)
	}
	// an old file without a good raw file goes through the upgrade steps
	rp, _ := rawPath(dir, testCode, 7)
	_ = os.WriteFile(rp, []byte("broken"), 0o644)
	from := replayVersion
	replayVersion++
	replayUpgrades[from] = func(b *replayBody) error { b.Types[0] = "changed"; return nil }
	defer delete(replayUpgrades, from)
	if f, err = LoadReplay(dir, testCode, 7); err != nil || f.Events[0].Type != "changed" {
		t.Errorf("old without raw: %+v %v", f, err)
	}
	// a newer file is not read and not written over
	replayVersion = 1
	if _, err = LoadReplay(dir, testCode, 7); !errors.Is(err, ErrNewerReplay) {
		t.Errorf("newer: %v", err)
	}
	if _, err = SaveReplay(dir, f); !errors.Is(err, ErrNewerReplay) {
		t.Errorf("a newer file must not be written over: %v", err)
	}
	if len(ListReplays(dir)) != 1 {
		t.Error("a newer file is still in the list")
	}
}
