package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/gitspike/waow/internal/data"
)

// Pinned references: the top players used for one boss, spec and metric are remembered, so the
// next analysis compares with the same kills and reads them from the cache. A kill joins the
// set when a comparison picks it. The set expires after refTTL, because rankings move on.
const refTTL = 21 * 24 * time.Hour

type refSet struct {
	Saved time.Time               `json:"saved"`
	Kills []data.CharacterRanking `json:"kills"`
}

func (e *Env) refPath(enc int, class, spec, metric string) string {
	name := fmt.Sprintf("%d-%s-%s-%s", enc, Slug(class), Slug(spec), metric)
	add := func(k string, p *int) {
		if p != nil {
			name += fmt.Sprintf("-%s%d", k, *p)
		}
	}
	add("d", e.Filter.Difficulty)
	add("s", e.Filter.Size)
	add("p", e.Filter.Partition)
	return filepath.Join(e.C.CacheDir, "refs", e.C.Host, name+".json")
}

func loadRefs(path string) refSet {
	var s refSet
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &s) != nil || time.Since(s.Saved) > refTTL {
		return refSet{}
	}
	return s
}

// inWindow gives the kills within the window of a kill length, best first, one per player.
func inWindow(kills []data.CharacterRanking, dur, window float64, exclude string) []data.CharacterRanking {
	s := append([]data.CharacterRanking(nil), kills...)
	sort.SliceStable(s, func(i, j int) bool { return s[i].Amount > s[j].Amount })
	seen := map[string]bool{}
	var out []data.CharacterRanking
	for _, r := range s {
		if d := r.Duration / 1000; r.Name == exclude || seen[r.Name] || d < dur*(1-window) || d > dur*(1+window) {
			continue
		}
		seen[r.Name] = true
		out = append(out, r)
	}
	return out
}

// pinnedRefs gives the pinned kills if there are enough of them for this kill length.
func (e *Env) pinnedRefs(enc int, class, spec string, dur float64, o CompareOpts, exclude string) ([]data.CharacterRanking, string) {
	if o.NewRefs || o.Window == 0 || o.Top <= 0 {
		return nil, ""
	}
	s := loadRefs(e.refPath(enc, class, spec, o.Metric))
	near := inWindow(s.Kills, dur, o.Window, exclude)
	if len(near) < o.Top {
		return nil, ""
	}
	return near[:o.Top], fmt.Sprintf("best %d kills within ±%d%% of your kill length, pinned %s", o.Top, int(o.Window*100), s.Saved.Format("2006-01-02"))
}

// references picks the top kills to compare with: the pinned set, else the rankings.
func (e *Env) references(enc int, class, spec string, dur float64, o CompareOpts, exclude string) ([]data.CharacterRanking, string, error) {
	if r, how := e.pinnedRefs(enc, class, spec, dur, o, exclude); r != nil {
		return r, how, nil
	}
	rankings, err := data.TopRankings(e.C, enc, class, spec, o.Metric, 1, e.Filter)
	if err != nil {
		return nil, "", err
	}
	chosen, how := selectTops(rankings, dur, o.Top, o.Window, exclude)
	return chosen, how, nil
}

// pinRefs adds the kills that were read to the set. A failure only costs points later.
func (e *Env) pinRefs(enc int, class, spec string, o CompareOpts, kills []data.CharacterRanking) {
	if o.Window == 0 || len(kills) == 0 {
		return
	}
	path := e.refPath(enc, class, spec, o.Metric)
	s := loadRefs(path)
	if o.NewRefs || s.Saved.IsZero() {
		s = refSet{Saved: time.Now()}
	}
	have := map[string]bool{}
	for _, k := range s.Kills {
		have[fmt.Sprint(k.Name, k.Report)] = true
	}
	for _, k := range kills {
		if !have[fmt.Sprint(k.Name, k.Report)] {
			s.Kills = append(s.Kills, k)
		}
	}
	b, _ := json.MarshalIndent(s, "", " ")
	if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		_ = os.WriteFile(path, b, 0o644)
	}
}
