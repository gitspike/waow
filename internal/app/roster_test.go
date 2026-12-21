package app

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/wcl"
)

func fp(f float64) *float64 { return &f }

func testParses() map[string][]data.KillParses {
	kill := func(id int, boss string, ps ...data.RaidParse) data.KillParses {
		return data.KillParses{FightID: id, Encounter: data.Encounter{ID: 100 + id, Name: boss}, Duration: 180000, Players: ps}
	}
	p := func(name, class, spec, role string, pct float64) data.RaidParse {
		return data.RaidParse{Name: name, Class: class, Spec: spec, Role: role, Percent: fp(pct)}
	}
	return map[string][]data.KillParses{
		"dps": {
			kill(1, "Alpha", p("Tank", "Warrior", "Protection", "tanks", 5), p("Mia", "Mage", "Arcane", "dps", 10), p("Rog", "Rogue", "Subtlety", "dps", 20), p("Moe", "Mage", "Arcane", "dps", 60), p("Heal", "Priest", "Holy", "healers", 99)),
			kill(2, "Beta", p("Mia", "Mage", "Arcane", "dps", 50), p("Rog", "Rogue", "Subtlety", "dps", 90), p("Moe", "Mage", "Arcane", "dps", 40)),
		},
		"hps": {kill(1, "Alpha", p("Heal", "Priest", "Holy", "healers", 30), p("Mia", "Mage", "Arcane", "dps", 99))},
	}
}

func names(js []RosterJob) string {
	var s []string
	for _, j := range js {
		s = append(s, j.Player+":"+j.Boss)
	}
	return strings.Join(s, " ")
}

func TestRosterPlan(t *testing.T) {
	players, jobs := rosterGrid(testParses())
	for _, p := range players {
		if p.Name == "Heal" && (p.Average != 30 || p.Parses[0].Metric != "hps") {
			t.Errorf("healer must be judged by HPS: %+v", p)
		}
		if p.Name == "Mia" && p.Average != 30 {
			t.Errorf("DPS player must not use HPS: %+v", p)
		}
	}
	got, err := pickJobs(players, jobs, RosterOpts{Worst: 1})
	if err != nil {
		t.Fatal(err)
	}
	// both mages together, no tank, worst boss of each
	if n := names(got); n != "Mia:Alpha Moe:Beta Rog:Alpha Heal:Alpha" {
		t.Errorf("plan = %s", n)
	}
	got, _ = pickJobs(players, jobs, RosterOpts{Players: []string{"tank"}})
	if n := names(got); n != "Tank:Alpha" {
		t.Errorf("named tank = %s", n)
	}
	if _, err = pickJobs(players, jobs, RosterOpts{Players: []string{"nobody"}}); err == nil {
		t.Error("unknown player must be an error")
	}
	if _, jobs := rosterGrid(testParses()); len(jobs) != 8 {
		t.Errorf("jobs = %d", len(jobs))
	}
}

func TestPinnedRefs(t *testing.T) {
	e := &Env{C: &wcl.Client{Host: "h", CacheDir: t.TempDir()}}
	k := func(name string, dps, sec float64) data.CharacterRanking {
		return data.CharacterRanking{Name: name, Amount: dps, Duration: sec * 1000, Report: data.ReportRef{Code: name, FightID: 1}}
	}
	o := CompareOpts{Metric: "dps", Top: 2, Window: 0.35}
	e.pinRefs(1, "Mage", "Arcane", o, []data.CharacterRanking{k("A", 900, 180), k("B", 800, 170)})
	e.pinRefs(1, "Mage", "Arcane", o, []data.CharacterRanking{k("A", 900, 180), k("C", 1000, 175), k("Short", 2000, 60)})
	got, _ := e.pinnedRefs(1, "Mage", "Arcane", 180, o, "")
	if len(got) != 2 || got[0].Name != "C" || got[1].Name != "A" {
		t.Errorf("pinned = %+v", got)
	}
	if got, _ = e.pinnedRefs(1, "Mage", "Arcane", 180, o, "C"); len(got) != 2 || got[0].Name != "A" {
		t.Errorf("the player must not be their own reference: %+v", got)
	}
	big := o
	big.Top = 5
	if got, _ = e.pinnedRefs(1, "Mage", "Arcane", 180, big, ""); got != nil {
		t.Error("too few pinned kills must fall back to the rankings")
	}
	fresh := o
	fresh.NewRefs = true
	if got, _ = e.pinnedRefs(1, "Mage", "Arcane", 180, fresh, ""); got != nil {
		t.Error("--new-refs must ignore the pinned kills")
	}
	path := e.refPath(1, "Mage", "Arcane", "dps")
	b, _ := os.ReadFile(path)
	old := strings.Replace(string(b), time.Now().Format("2006-"), "2001-", 1)
	os.WriteFile(path, []byte(old), 0o644)
	if got, _ = e.pinnedRefs(1, "Mage", "Arcane", 180, o, ""); got != nil {
		t.Error("an old set must expire")
	}
}
