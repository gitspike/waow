package app

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/home"
	"github.com/gitspike/waow/internal/render"
	"github.com/gitspike/waow/internal/wcl"
)

// Library is the local web page for replays: saved pulls, and a box to fetch new ones. It is
// for this computer only. The API secret stays in this process; the page never gets it.
type Library struct {
	Home *home.Home
	// Open makes the API client for a link (or a bare report code).
	Open func(link string) (*Env, error)
	mu   sync.Mutex // one fetch at a time: two clicks must not pay twice
}

// Handler serves the page. Other web sites in the same browser must not use it to read logs or
// to spend points. So the host must be local (against DNS rebinding), and /api needs a header
// that another site cannot send without a permission this server never gives.
func (l *Library) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { html(w, render.LibraryPage) })
	mux.HandleFunc("GET /replay/{code}/{fight}", l.page)
	mux.HandleFunc("GET /deaths/{code}", l.deaths)
	mux.HandleFunc("GET /compare/{code}/{fight}", l.versus)
	mux.HandleFunc("GET /compare/{code}/{fight}/{code2}/{fight2}", l.compare)
	mux.HandleFunc("GET /api/top/{code}/{fight}", l.top)
	mux.HandleFunc("GET /api/replays", func(w http.ResponseWriter, r *http.Request) { reply(w, data.ListReplays(l.Home.Replays), nil) })
	mux.HandleFunc("GET /portrait/{encounter}", l.portrait)
	mux.HandleFunc("GET /api/home", l.home)
	mux.HandleFunc("GET /api/guild/{code}", l.guild)
	mux.HandleFunc("POST /api/mine", l.mark)
	mux.HandleFunc("GET /api/floor", func(w http.ResponseWriter, r *http.Request) {
		reply(w, SavedFloor(l.Home, r.URL.Query().Get("boss")), nil)
	})
	mux.HandleFunc("GET /api/report", l.report)
	mux.HandleFunc("POST /api/fetch", l.fetch)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "local use only", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-Waow") == "" {
			http.Error(w, "missing X-Waow header", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

func html(w http.ResponseWriter, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(page))
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		v = map[string]string{"error": err.Error()}
	}
	_ = json.NewEncoder(w).Encode(v)
}

func (l *Library) page(w http.ResponseWriter, r *http.Request) {
	fight, _ := strconv.Atoi(r.PathValue("fight"))
	f, err := SavedReplay(l.Home, r.PathValue("code"), fight)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if f == nil {
		http.Error(w, "This pull is not saved. Fetch it from the start page.", http.StatusNotFound)
		return
	}
	m := buildReplay(f)
	addPortraits(l.Open, f, m)
	page, err := render.Replay(m)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	html(w, page)
}

// deaths is the review of the saved pulls of one boss.
func (l *Library) deaths(w http.ResponseWriter, r *http.Request) {
	d, err := SavedDeaths(l.Home, r.PathValue("code"), r.URL.Query().Get("boss"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if d == nil {
		http.Error(w, "No saved pulls of this boss. Fetch them from the start page.", http.StatusNotFound)
		return
	}
	page, err := render.Deaths(d)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	html(w, page)
}

// report tells what a pasted text means: the report and its boss pulls.
func (l *Library) report(w http.ResponseWriter, r *http.Request) {
	link := r.URL.Query().Get("link")
	code, fight, err := ParseKill(link)
	if err != nil {
		reply(w, nil, err)
		return
	}
	// a saved pull needs no API client
	if fight > 0 {
		if f, err := SavedReplay(l.Home, code, fight); f != nil || err != nil {
			reply(w, map[string]any{"code": code, "fight": fight, "pulls": []ReplayPull{}}, err)
			return
		}
	}
	e, err := l.Open(link)
	if err != nil {
		reply(w, nil, err)
		return
	}
	meta, pulls, err := e.ReplayPulls(code)
	if err == nil && len(pulls) == 0 {
		err = wcl.Errorf("This report has no boss pulls")
	}
	if err != nil {
		reply(w, nil, err)
		return
	}
	if fight == LastFight {
		fight = pulls[len(pulls)-1].ID
	}
	reply(w, map[string]any{"code": code, "fight": fight, "title": meta.Title, "pulls": pulls}, nil)
}

func (l *Library) fetch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Link  string `json:"link"`
		Fight int    `json:"fight"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		reply(w, nil, err)
		return
	}
	code, _, err := ParseKill(in.Link)
	if err == nil && in.Fight <= 0 {
		err = errors.New("no fight given")
	}
	if err != nil {
		reply(w, nil, err)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := SavedReplay(l.Home, code, in.Fight)
	if err != nil {
		reply(w, nil, err)
		return
	}
	if f == nil {
		e, err := l.Open(in.Link)
		if err == nil {
			_, err = e.FetchReplay(code, in.Fight, false)
		}
		if err != nil {
			reply(w, nil, err)
			return
		}
	}
	reply(w, map[string]string{"url": "/replay/" + code + "/" + strconv.Itoa(in.Fight)}, nil)
}
