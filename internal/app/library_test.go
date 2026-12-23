package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/home"
)

func TestParseKill(t *testing.T) {
	const c = "AbCdEfGh12345678"
	for in, want := range map[string]int{
		c: 0, c + ":54": 54, c + "#fight=54": 54, c + ":last": LastFight, " " + c + " ": 0,
		"https://forever.warcraftlogs.com/reports/" + c:                               0,
		"https://forever.warcraftlogs.com/reports/" + c + "#fight=54&type=damage":     54,
		"https://forever.warcraftlogs.com/reports/" + c + "?fight=54":                 54,
		"https://www.warcraftlogs.com/reports/" + c + "/#type=healing&fight=last&x=1": LastFight,
	} {
		if code, f, err := ParseKill(in); code != c || f != want || err != nil {
			t.Errorf("%q = %q %d %v", in, code, f, err)
		}
	}
	for _, bad := range []string{"", "hello", "../../etc/passwd", "https://example.com/reports/short"} {
		if _, _, err := ParseKill(bad); err == nil {
			t.Errorf("%q must fail", bad)
		}
	}
}

func TestParseWith(t *testing.T) {
	for in, want := range map[string]int{"top": 1, "top1": 1, "Top3": 3, "top0": 0, "topx": 0, "AbCdEfGh12345678:5": 0} {
		if n, ok := ParseWith(in); ok != (want > 0) || ok && n != want {
			t.Errorf("%q = %d %v", in, n, ok)
		}
	}
}

func TestLibrary(t *testing.T) {
	h := home.New(t.TempDir())
	const code = "AbCdEfGh12345678"
	f := &data.ReplayFile{Meta: data.ReplayMeta{Code: code, Host: "h", Title: "Raid", Fight: data.Fight{ID: 54, Name: "Boss</script>", EndTime: 9}},
		Events: []data.ReplayEvent{{Type: "cast", SourceID: 1}}}
	if _, err := data.SaveReplay(h.Replays, f); err != nil {
		t.Fatal(err)
	}
	opened := 0
	srv := (&Library{Home: h, Open: func(string) (*Env, error) { opened++; return nil, errors.New("no keys") }}).Handler()
	do := func(method, path, host, header, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = host
		if header != "" {
			r.Header.Set("X-Waow", header)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	const local = "127.0.0.1:8737"
	if c, _ := do("GET", "/", "evil.example:8737", "", ""); c != http.StatusForbidden {
		t.Error("another host name must be refused")
	}
	if c, _ := do("POST", "/api/fetch", local, "", `{}`); c != http.StatusForbidden {
		t.Error("/api without the header must be refused")
	}
	if c, b := do("GET", "/api/replays", local, "1", ""); c != 200 || !strings.Contains(b, `"Raid"`) {
		t.Errorf("list: %d %s", c, b)
	}
	if c, b := do("GET", "/replay/"+code+"/54", local, "", ""); c != 200 || strings.Contains(b, "Boss</script>") {
		t.Errorf("page: %d, a name from the log must not end the script", c)
	}
	if c, b := do("GET", "/deaths/"+code+"?boss=Boss%3C%2Fscript%3E", local, "", ""); c != 200 || strings.Contains(b, "Boss</script>") {
		t.Errorf("deaths: %d", c)
	}
	for _, p := range []string{"", "/" + code + "/54"} {
		if c, b := do("GET", "/compare/"+code+"/54"+p, local, "", ""); c != 200 || strings.Contains(b, "Boss</script>") {
			t.Errorf("compare%s: %d", p, c)
		}
	}
	if c, _ := do("GET", "/compare/"+code+"/54/"+code+"/99", local, "", ""); c != 404 {
		t.Errorf("compare with a pull that is not saved: %d", c)
	}
	if c, _ := do("GET", "/deaths/"+code+"?boss=Other", local, "", ""); c != 404 {
		t.Errorf("deaths of a boss that is not saved: %d", c)
	}
	if c, _ := do("GET", "/replay/"+code+"/55", local, "", ""); c != 404 {
		t.Errorf("not saved: %d", c)
	}
	before := opened
	if c, b := do("POST", "/api/fetch", local, "1", `{"link":"`+code+`","fight":54}`); c != 200 || opened != before || !strings.Contains(b, "/replay/"+code+"/54") {
		t.Errorf("a saved pull must not use the API: %d %s, opened %d", c, b, opened)
	}
	if c, b := do("POST", "/api/fetch", local, "1", `{"link":"`+code+`","fight":55}`); c != 400 || !strings.Contains(b, "no keys") {
		t.Errorf("error: %d %s", c, b)
	}
}
