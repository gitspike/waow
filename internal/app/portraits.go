package app

import (
	"encoding/base64"
	"fmt"
	"strings"
	"sync"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/wcl"
)

// portraitPaths gives the picture of each enemy, by name. icons is the icon that Warcraft Logs
// chose for each enemy, mostly a spell. own has the better icons of the flavor pack. The site has a portrait for each encounter, so it is used
// when the encounter has one boss. The bosses of a council keep their own icons.
func portraitPaths(r *analysis.Replay, encounter int, icons, own map[string]string) map[string]string {
	out, bosses := map[string]string{}, map[string]bool{}
	for _, u := range r.Units {
		if u.Kind != "boss" && u.Kind != "add" {
			continue
		}
		if u.Kind == "boss" {
			bosses[u.Name] = true
		}
		if i, ok := strings.CutPrefix(icons[u.Name], "custom-icon-"); ok {
			out[u.Name] = "abilities/" + i
		}
		if i := own[u.Name]; i != "" {
			out[u.Name] = "abilities/" + i + ".jpg"
		}
	}
	if len(bosses) == 1 && encounter > 0 {
		for name := range bosses {
			out[name] = fmt.Sprintf("bosses/%d-icon.jpg", encounter)
		}
	}
	return out
}

// addPortraits puts the pictures of the enemies in the replay. They are an extra: without a
// network or an API key the replay has its plain dots. About 1 point for each report, once.
func addPortraits(open func(link string) (*Env, error), f *data.ReplayFile, r *analysis.Replay) {
	if open == nil {
		return
	}
	e, err := open("https://" + f.Meta.Host + "/reports/" + f.Meta.Code)
	if err != nil {
		return
	}
	icons, err := data.EnemyIcons(e.C, f.Meta.Code)
	if err != nil {
		icons = nil // the portrait of the encounter needs no icons
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	r.Portraits = map[string]string{}
	for name, path := range portraitPaths(r, f.Meta.Fight.EncounterID, icons, e.Flavor.EnemyIcons) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, err := wcl.Image(e.Home.Cache, path)
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			r.Portraits[name] = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
		}()
	}
	wg.Wait()
}
