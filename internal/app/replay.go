package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/home"
	"github.com/gitspike/waow/internal/render"
	"github.com/gitspike/waow/internal/wcl"
)

// LastFight is the fight ID for "the last boss pull of the report".
const LastFight = -1

var killRef = regexp.MustCompile(`^([A-Za-z0-9]{16})(?:[:#/ ](?:fight=)?(\d+|last))?$`)
var linkRef = regexp.MustCompile(`/reports/([A-Za-z0-9]{16})(?:[/?#]|$)`)
var fightRef = regexp.MustCompile(`[?#&]fight=(\d+|last)`)

// ParseKill reads a Warcraft Logs link, a report code, or CODE:FIGHTID. The fight is 0 if the
// text does not name one, and LastFight for fight=last.
func ParseKill(s string) (code string, fight int, err error) {
	s = strings.TrimSpace(s)
	id := ""
	if m := killRef.FindStringSubmatch(s); m != nil {
		code, id = m[1], m[2]
	} else if m := linkRef.FindStringSubmatch(s); m != nil {
		code = m[1]
		if f := fightRef.FindStringSubmatch(s); f != nil {
			id = f[1]
		}
	} else {
		return "", 0, wcl.Errorf("Not a Warcraft Logs link, a report code or CODE:FIGHTID: %q", s)
	}
	switch id {
	case "":
	case "last":
		fight = LastFight
	default:
		fight, err = strconv.Atoi(id)
	}
	return code, fight, err
}

// ReplayPull is one boss pull of a report, and whether it is saved.
type ReplayPull struct {
	ID       int      `json:"id"`
	Name     string   `json:"name"`
	Kill     bool     `json:"kill"`
	BossPct  *float64 `json:"bossPct"`
	Duration int64    `json:"duration"`
	Saved    bool     `json:"saved"`
}

// ReplayPulls lists the boss pulls of a report.
func (e *Env) ReplayPulls(code string) (data.ReportMeta, []ReplayPull, error) {
	meta, err := data.ReportMetaOf(e.C, code, false)
	if err != nil {
		return meta, nil, err
	}
	saved := map[int]bool{}
	for _, m := range data.ListReplays(e.Home.Replays) {
		if m.Code == code {
			saved[m.Fight.ID] = true
		}
	}
	out := []ReplayPull{}
	for _, f := range meta.Fights {
		if f.EncounterID != 0 {
			out = append(out, ReplayPull{f.ID, f.Name, f.Killed(), f.BossPercentage, f.EndTime - f.StartTime, saved[f.ID]})
		}
	}
	return meta, out, nil
}

// FetchReplay gives a pull from the replay folder. If it is not there, it reads it from
// Warcraft Logs and saves it.
// refresh reads it from Warcraft Logs also when it is there.
func (e *Env) FetchReplay(code string, fight int, refresh bool) (*data.ReplayFile, error) {
	if fight > 0 && !refresh {
		r, err := data.LoadReplay(e.Home.Replays, code, fight)
		if err == nil || errors.Is(err, data.ErrNewerReplay) {
			return r, err
		}
		if !errors.Is(err, fs.ErrNotExist) {
			e.Log("  reading the pull again: %v\n", err)
		}
	}
	meta, pulls, err := e.ReplayPulls(code)
	if err != nil {
		return nil, err
	}
	if fight == LastFight && len(pulls) > 0 {
		return e.FetchReplay(code, pulls[len(pulls)-1].ID, refresh)
	}
	if fight <= 0 {
		var b strings.Builder
		for _, p := range pulls {
			end := "kill"
			if !p.Kill {
				end = "wipe"
			}
			fmt.Fprintf(&b, "\n  %3d  %s, %d s, %s", p.ID, p.Name, p.Duration/1000, end)
		}
		return nil, &ErrNoData{"Name a fight: --fight N, CODE:N, or a link with fight=N. Boss pulls in this report:" + b.String()}
	}
	f, ok := meta.FightByID(fight)
	if !ok {
		return nil, wcl.Errorf("Fight %d not in report %s", fight, code)
	}
	guild, _ := data.ReportGuild(e.C, code) // only a label: a pull without it is fine
	raw, err := data.FetchRawReplay(e.C, data.ReplayMeta{Guild: guild, Code: code, Host: e.Flavor.Host, Title: meta.Title, Start: meta.StartTime + f.StartTime, Fight: f, Saved: time.Now()})
	if err != nil {
		return nil, err
	}
	r, err := raw.Parse()
	if err != nil {
		return nil, err
	}
	if len(r.Events) == 0 {
		return nil, &ErrNoData{fmt.Sprintf("Fight %d of %s has no events", fight, code)}
	}
	if err := data.SaveRawReplay(e.Home.Replays, raw); err != nil {
		return nil, err
	}
	_, err = data.SaveReplay(e.Home.Replays, r)
	return r, err
}

// SavedFloor gives the ground that units walked on in all saved pulls of a boss, from all reports.
func SavedFloor(h *home.Home, boss string) *analysis.Floor {
	var pulls []*analysis.Replay
	for _, m := range data.ListReplays(h.Replays) {
		if m.Fight.Name != boss {
			continue
		}
		if f, err := data.LoadReplay(h.Replays, m.Code, m.Fight.ID); err == nil {
			pulls = append(pulls, buildReplay(f))
		}
	}
	return analysis.WalkedFloor(pulls)
}

// ReplayModel gives a pull as units, casts and moments, and fetches it if it is not saved.
func (e *Env) ReplayModel(code string, fight int) (*analysis.Replay, error) {
	f, err := e.FetchReplay(code, fight, false)
	if err != nil {
		return nil, err
	}
	return buildReplay(f), nil
}

func buildReplay(f *data.ReplayFile) *analysis.Replay {
	r := analysis.BuildReplay(f.Meta.Code, f.Meta.Fight, f.Info, f.Events)
	r.Host = f.Meta.Host
	return r
}

// ReplayResult is what the CLI prints. The replay itself is in the HTML file.
type ReplayResult struct {
	Schema   string                  `json:"schema"`
	Code     string                  `json:"code"`
	FightID  int                     `json:"fight_id"`
	Boss     string                  `json:"boss"`
	Duration float64                 `json:"duration_s"`
	Moments  []analysis.ReplayMoment `json:"moments"` // t is ms from the pull
	File     string                  `json:"file"`
}

// SavedReplay gives a pull from the replay folder without the API. It gives nil if the pull must
// be fetched, and an error if it must not be: a newer waow saved it.
func SavedReplay(h *home.Home, code string, fight int) (*data.ReplayFile, error) {
	r, err := data.LoadReplay(h.Replays, code, fight)
	if errors.Is(err, data.ErrNewerReplay) {
		return nil, err
	}
	if err != nil {
		return nil, nil
	}
	return r, nil
}

// WriteReplay writes a pull as one HTML file that plays without waow and without a network.
func WriteReplay(h *home.Home, open func(link string) (*Env, error), out string, f *data.ReplayFile) (*ReplayResult, error) {
	r, m := buildReplay(f), f.Meta
	r.Floor = SavedFloor(h, m.Fight.Name)
	addPortraits(open, f, r)
	page, err := render.Replay(r)
	if err != nil {
		return nil, err
	}
	dir, file := h.Reports, fmt.Sprintf("%s_replay_%s_%s_%d.html", time.Now().Format("2006-01-02"), Slug(m.Fight.Name), m.Code, m.Fight.ID)
	if out != "" {
		dir = out
		if strings.HasSuffix(strings.ToLower(out), ".html") {
			dir, file = filepath.Dir(out), filepath.Base(out)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	p, err := filepath.Abs(filepath.Join(dir, file))
	if err != nil {
		return nil, err
	}
	return &ReplayResult{Schema: schema("replay"), Code: m.Code, FightID: m.Fight.ID, Boss: m.Fight.Name, Duration: m.Fight.Seconds(), Moments: r.Moments, File: p},
		os.WriteFile(p, []byte(page), 0o644)
}
