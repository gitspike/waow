package main

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/app"
	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/home"
)

const code = "AbCdEfGh12345678"

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestReplayPage(t *testing.T) {
	t.Setenv("WAOW_HOME", t.TempDir())
	f := &data.ReplayFile{Meta: data.ReplayMeta{Code: code, Fight: data.Fight{ID: 5, Name: "Boss", EndTime: 9}}, Events: []data.ReplayEvent{{Type: "cast", SourceID: 1}}}
	if _, err := data.SaveReplay(home.Find().Replays, f); err != nil {
		t.Fatal(err)
	}
	path := "/replay/" + code + "/5"
	a := &replayPage{port: freePort(t)}
	base, err := a.url(path)
	if err != nil || base != fmt.Sprintf("http://127.0.0.1:%d", a.port) || !answers(base+path) {
		t.Fatalf("%s %v", base, err)
	}
	// a second chat uses the page that is there
	if b, err := (&replayPage{port: a.port}).url(path); b != base || err != nil {
		t.Errorf("second = %s %v, want %s", b, err, base)
	}
	// another program has the port: use another one
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	other := &http.Server{Handler: http.NotFoundHandler()}
	go func() { _ = other.Serve(ln) }()
	defer other.Close()
	c := &replayPage{port: ln.Addr().(*net.TCPAddr).Port}
	if b, err := c.url(path); err != nil || strings.HasSuffix(b, fmt.Sprint(c.port)) || !answers(b+path) {
		t.Errorf("busy port: %s %v", b, err)
	}
}

func TestDeathsSummary(t *testing.T) {
	r := &app.DeathsResult{NightReview: &analysis.NightReview{Boss: "A & B", Code: code, Deaths: []analysis.DeathReview{
		{FightID: 5, T: 65000, Order: 1, Name: "Anna", Unit: 3}, {FightID: 5, T: 4000, Order: 2, Name: "Bert", Unit: 4}, {FightID: 5, T: 90000, Order: 5, Late: true, Name: "Anna", Unit: 3}}}}
	out := deathsSummary(r, "http://x", deathsIn{})
	d := out["deaths"].([]map[string]any)
	if len(d) != 2 || d[0]["watch"] != "http://x/replay/"+code+"/5#t=55&u=3" || d[1]["watch"] != "http://x/replay/"+code+"/5#t=0&u=4" || out["late_deaths_left_out"] != 1 {
		t.Errorf("%+v", out)
	}
	if out["review_page"] != "http://x/deaths/"+code+"?boss=A+%26+B" {
		t.Errorf("page = %v", out["review_page"])
	}
	if d := deathsSummary(r, "", deathsIn{Player: "ann", All: true})["deaths"].([]map[string]any); len(d) != 2 {
		t.Errorf("one player, all deaths: %d", len(d))
	}
}
