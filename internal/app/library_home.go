package app

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/home"
	"github.com/gitspike/waow/internal/wcl"
)

// home gives the saved pulls, for the start page.
func (l *Library) home(w http.ResponseWriter, r *http.Request) {
	reply(w, map[string]any{"pulls": data.ListReplays(l.Home.Replays)}, nil)
}

// savedReport gives one saved pull of a report, a kill if there is one: the ranked kills can
// name the guild of a personal log.
func (l *Library) savedReport(code string) *data.ReplayMeta {
	var found *data.ReplayMeta
	for _, m := range data.ListReplays(l.Home.Replays) {
		if m.Code == code && (found == nil || m.Fight.Killed()) {
			found = &m
		}
	}
	return found
}

// guild names the guild of a saved report, and tells if the raid is the user's own: the guild of
// the profile, or a raid with one of the characters of the profile.
func (l *Library) guild(w http.ResponseWriter, r *http.Request) {
	m := l.savedReport(r.PathValue("code"))
	if m == nil {
		reply(w, nil, wcl.Errorf("no saved pull of this report"))
		return
	}
	name := m.Guild
	if name == "" {
		if e, err := l.Open("https://" + m.Host + "/reports/" + m.Code); err == nil {
			name = e.guildOf(*m)
		}
	}
	p := l.Home.Profile()
	mine := p.Guild != "" && strings.EqualFold(name, p.Guild)
	if f, err := data.LoadReplay(l.Home.Replays, m.Code, m.Fight.ID); err == nil && !mine {
		mine = hasCharacter(p, f.Info.MasterData.Actors)
	}
	if v, ok := l.marks()[m.Code]; ok {
		mine = v
	}
	reply(w, map[string]any{"guild": name, "mine": mine}, nil)
}

// marks are the raids that the user marked as their own, or not, by report code.
func (l *Library) marks() map[string]bool {
	out := map[string]bool{}
	if b, err := os.ReadFile(l.marksFile()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func (l *Library) marksFile() string { return filepath.Join(l.Home.Replays, "mine.json") }

func (l *Library) mark(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
		Mine bool   `json:"mine"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		reply(w, nil, err)
		return
	}
	if l.savedReport(in.Code) == nil {
		reply(w, nil, wcl.Errorf("no saved pull of this report"))
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	m := l.marks()
	m[in.Code] = in.Mine
	b, err := json.MarshalIndent(m, "", "  ")
	if err == nil {
		err = os.WriteFile(l.marksFile(), b, 0o644)
	}
	reply(w, map[string]bool{"mine": in.Mine}, err)
}

func hasCharacter(p home.Profile, actors []data.Actor) bool {
	for _, a := range actors {
		if a.Type != "Player" || a.Name == "" {
			continue
		}
		for alias, c := range p.Characters {
			if strings.EqualFold(a.Name, c.Name) || c.Name == "" && strings.EqualFold(a.Name, alias) {
				return true
			}
		}
	}
	return false
}

// portrait gives the picture of an encounter. An <img> cannot send the X-Waow header, so this is
// not under /api: it reads only public pictures, and only for bosses with a saved pull.
func (l *Library) portrait(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("encounter"))
	for _, m := range data.ListReplays(l.Home.Replays) {
		if id <= 0 || m.Fight.EncounterID != id {
			continue
		}
		b, err := wcl.Image(l.Home.Cache, "bosses/"+strconv.Itoa(id)+"-icon.jpg")
		if err != nil {
			break
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "max-age=86400")
		_, _ = w.Write(b)
		return
	}
	http.NotFound(w, r)
}
