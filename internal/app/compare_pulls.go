package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/home"
	"github.com/gitspike/waow/internal/render"
	"github.com/gitspike/waow/internal/wcl"
)

// ComparePage makes the page with two pulls side by side.
func ComparePage(h *home.Home, open func(link string) (*Env, error), files [2]*data.ReplayFile) (string, [2]analysis.PullSummary, error) {
	var r [2]*analysis.Replay
	var s [2]analysis.PullSummary
	if a, b := files[0].Meta.Fight, files[1].Meta.Fight; a.EncounterID != b.EncounterID {
		return "", s, wcl.Errorf("These are two bosses: %s and %s", a.Name, b.Name)
	}
	floor := SavedFloor(h, files[0].Meta.Fight.Name)
	for i, f := range files {
		r[i] = buildReplay(f)
		r[i].Floor = floor
		addPortraits(open, f, r[i])
		s[i] = analysis.Summary(r[i])
		s[i].Title, s[i].Guild = f.Meta.Title, f.Meta.Guild
		if s[i].Guild == "" && open != nil {
			if e, err := open("https://" + f.Meta.Host + "/reports/" + f.Meta.Code); err == nil {
				s[i].Guild = e.guildOf(f.Meta)
			}
		}
	}
	page, err := render.ComparePulls(r, s)
	return page, s, err
}

// WriteCompare writes the page as one file and gives its path.
func WriteCompare(h *home.Home, open func(link string) (*Env, error), out string, files [2]*data.ReplayFile) (string, [2]analysis.PullSummary, error) {
	page, s, err := ComparePage(h, open, files)
	if err != nil {
		return "", s, err
	}
	a, b := files[0].Meta, files[1].Meta
	dir, file := h.Reports, fmt.Sprintf("%s_compare_%s_%s_%d_%s_%d.html", time.Now().Format("2006-01-02"), Slug(a.Fight.Name), a.Code, a.Fight.ID, b.Code, b.Fight.ID)
	if out != "" {
		dir = out
		if strings.HasSuffix(strings.ToLower(out), ".html") {
			dir, file = filepath.Dir(out), filepath.Base(out)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", s, err
	}
	p, err := filepath.Abs(filepath.Join(dir, file))
	if err != nil {
		return "", s, err
	}
	return p, s, os.WriteFile(p, []byte(page), 0o644)
}

// TopKills gives the fastest ranked kills of the boss of a pull.
func (e *Env) TopKills(encounter, n int) ([]data.FightRanking, error) {
	return data.ReferenceKills(e.C, encounter, "speed", n, e.Filter)
}

// guildOf finds the guild of a pull: from the report, or for a personal log from the ranked kills.
func (e *Env) guildOf(m data.ReplayMeta) string {
	if g, err := data.ReportGuild(e.C, m.Code); err == nil && g != "" {
		return g
	}
	if !m.Fight.Killed() {
		return ""
	}
	kills, _ := e.TopKills(m.Fight.EncounterID, 100)
	return rankedGuild(kills, m.Code, m.Fight.ID)
}

func rankedGuild(kills []data.FightRanking, code string, fight int) string {
	for _, k := range kills {
		if k.Report.Code == code && k.Report.FightID == fight && k.Guild != nil {
			return k.Guild.Name
		}
	}
	return ""
}

// ParseWith reads what to compare with: a pull, or "top" or "top3" for a ranked kill (from 1).
func ParseWith(s string) (rank int, ok bool) {
	n, found := strings.CutPrefix(strings.ToLower(strings.TrimSpace(s)), "top")
	if !found {
		return 0, false
	}
	if n == "" {
		return 1, true
	}
	rank, err := strconv.Atoi(n)
	return rank, err == nil && rank >= 1 && rank <= 50
}

func (l *Library) saved(w http.ResponseWriter, r *http.Request, code, fight string) *data.ReplayFile {
	n, _ := strconv.Atoi(r.PathValue(fight))
	f, err := SavedReplay(l.Home, r.PathValue(code), n)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return nil
	}
	if f == nil {
		http.Error(w, "This pull is not saved. Fetch it from the start page.", http.StatusNotFound)
	}
	return f
}

func (l *Library) versus(w http.ResponseWriter, r *http.Request) {
	f := l.saved(w, r, "code", "fight")
	if f == nil {
		return
	}
	page, err := render.Versus(f.Meta)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	html(w, page)
}

func (l *Library) compare(w http.ResponseWriter, r *http.Request) {
	a := l.saved(w, r, "code", "fight")
	if a == nil {
		return
	}
	b := l.saved(w, r, "code2", "fight2")
	if b == nil {
		return
	}
	page, _, err := ComparePage(l.Home, l.Open, [2]*data.ReplayFile{a, b})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	html(w, page)
}

func (l *Library) top(w http.ResponseWriter, r *http.Request) {
	f := l.saved(w, r, "code", "fight")
	if f == nil {
		return
	}
	e, err := l.Open("https://" + f.Meta.Host + "/reports/" + f.Meta.Code)
	if err != nil {
		reply(w, nil, err)
		return
	}
	k, err := e.TopKills(f.Meta.Fight.EncounterID, 5)
	if k == nil {
		k = []data.FightRanking{}
	}
	reply(w, k, err)
}
