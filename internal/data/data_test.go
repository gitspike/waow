package data

import (
	"encoding/json"
	"testing"
)

func TestParseReport(t *testing.T) {
	cases := []struct {
		in   string
		code string
		fid  int
	}{
		{"https://forever.warcraftlogs.com/reports/AbCdEfGh12345678?fight=61", "AbCdEfGh12345678", 61},
		{"https://www.warcraftlogs.com/reports/AbCdEfGh12345678#fight=7&type=damage-done", "AbCdEfGh12345678", 7},
		{"AbCdEfGh12345678", "AbCdEfGh12345678", 0},
	}
	for _, c := range cases {
		code, fid := ParseReport(c.in)
		if code != c.code || fid != c.fid {
			t.Errorf("ParseReport(%s) = %s, %d", c.in, code, fid)
		}
	}
}

func TestRound(t *testing.T) {
	if RoundInt(2.5) != 2 || RoundInt(3.5) != 4 {
		t.Error("RoundInt must round half to even, like Python")
	}
	if Round1(1.25) != 1.2 {
		t.Errorf("Round1(1.25) = %v", Round1(1.25))
	}
}

func TestFlex(t *testing.T) {
	var e Entry
	for _, in := range []string{`{"type":"Warrior"}`, `{"type":1}`} {
		if err := json.Unmarshal([]byte(in), &e); err != nil {
			t.Errorf("%s: %v", in, err)
		}
	}
}
