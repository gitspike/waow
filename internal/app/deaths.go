package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/home"
)

// DeathsResult is the review of the deaths in all pulls of one boss in a report.
type DeathsResult struct {
	Schema string `json:"schema"`
	*analysis.NightReview
}

// SavedDeaths reviews the saved pulls of a boss, without the API. It gives nil if there are none.
func SavedDeaths(h *home.Home, code, boss string) (*DeathsResult, error) {
	var ids []int
	for _, m := range data.ListReplays(h.Replays) {
		if m.Code == code && m.Fight.Name == boss {
			ids = append(ids, m.Fight.ID)
		}
	}
	sort.Ints(ids)
	var pulls []*analysis.Replay
	for _, id := range ids {
		f, err := data.LoadReplay(h.Replays, code, id)
		if err != nil {
			return nil, fmt.Errorf("fight %d: %w", id, err)
		}
		pulls = append(pulls, buildReplay(f))
	}
	if len(pulls) == 0 {
		return nil, nil
	}
	return &DeathsResult{Schema: schema("deaths"), NightReview: analysis.ReviewDeaths(pulls)}, nil
}

// Deaths fetches the pulls of a boss that are not saved, then reviews all of them. The boss is
// part of a name, or empty: then the boss of the given fight, or the only boss of the report.
func (e *Env) Deaths(code string, fight int, boss string) (*DeathsResult, error) {
	_, pulls, err := e.ReplayPulls(code)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	var list []string
	for i, p := range pulls {
		match := boss != "" && strings.Contains(strings.ToLower(p.Name), strings.ToLower(boss))
		if boss == "" {
			match = fight == 0 || p.ID == fight || (fight == LastFight && i == len(pulls)-1)
		}
		if match && !names[p.Name] {
			names[p.Name] = true
			list = append(list, p.Name)
		}
	}
	if len(list) != 1 {
		if len(list) == 0 {
			for _, p := range pulls {
				if !names[p.Name] {
					names[p.Name] = true
					list = append(list, p.Name)
				}
			}
		}
		return nil, &ErrNoData{"Name one boss with --boss. Bosses: " + strings.Join(list, ", ")}
	}
	var todo []int
	for _, p := range pulls {
		if p.Name == list[0] && !p.Saved {
			todo = append(todo, p.ID)
		}
	}
	for i, id := range todo {
		e.Log("  fetching pull %d of %d (fight %d)\n", i+1, len(todo), id)
		if _, err := e.FetchReplay(code, id, false); err != nil {
			return nil, err
		}
	}
	return SavedDeaths(e.Home, code, list[0])
}
