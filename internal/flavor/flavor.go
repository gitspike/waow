// Package flavor loads flavor packs. A flavor is one WoW version on its own Warcraft Logs site
// (retail, classic, fresh, sod, forever). The analysis code is the same for all of them; a pack
// holds only the static facts the API does not give.
package flavor

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gitspike/waow/flavors"
)

type Rankings struct {
	Difficulty *int `json:"difficulty"`
	Size       *int `json:"size"`
	Partition  *int `json:"partition"`
}

type BuffWords struct {
	Self []string `json:"self"`
	Raid []string `json:"raid"`
}

type Flavor struct {
	Key       string    `json:"key"`
	Name      string    `json:"name"`
	Host      string    `json:"host"`
	Setup     string    `json:"setup"`
	Rankings  Rankings  `json:"rankings"`
	BuffWords BuffWords `json:"buff_words"`
	// EnemyIcons gives icons by enemy name, for enemies with no icon, or an unclear one, on
	// Warcraft Logs. The value is an icon name such as "ability_druid_forceofnature".
	EnemyIcons map[string]string `json:"enemy_icons,omitempty"`
	Notes      string            `json:"-"`
}

func (f *Flavor) APIURL() string { return "https://" + f.Host + "/api/v2/client" }

func (f *Flavor) LogURL(code string, fightID int) string {
	return fmt.Sprintf("https://%s/reports/%s#fight=%d", f.Host, code, fightID)
}

// All returns the built-in packs, with packs from <home>/flavors added or replacing them.
func All(homeFlavors string) (map[string]*Flavor, error) {
	out := map[string]*Flavor{}
	load := func(fsys fs.FS) error {
		dirs, err := fs.ReadDir(fsys, ".")
		if err != nil {
			return nil
		}
		for _, d := range dirs {
			if !d.IsDir() {
				continue
			}
			b, err := fs.ReadFile(fsys, d.Name()+"/flavor.json")
			if err != nil {
				continue
			}
			var f Flavor
			if err := json.Unmarshal(b, &f); err != nil {
				return fmt.Errorf("flavor %s: %w", d.Name(), err)
			}
			if f.Key == "" {
				f.Key = d.Name()
			}
			if n, err := fs.ReadFile(fsys, d.Name()+"/notes.md"); err == nil {
				f.Notes = string(n)
			}
			out[f.Key] = &f
		}
		return nil
	}
	if err := load(flavors.FS); err != nil {
		return nil, err
	}
	if homeFlavors != "" {
		if st, err := os.Stat(homeFlavors); err == nil && st.IsDir() {
			if err := load(os.DirFS(filepath.Clean(homeFlavors))); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func Keys(all map[string]*Flavor) []string {
	var ks []string
	for k := range all {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Get returns a flavor by key.
func Get(all map[string]*Flavor, key string) (*Flavor, error) {
	if f, ok := all[key]; ok {
		return f, nil
	}
	return nil, fmt.Errorf("unknown flavor %q (known: %s)", key, strings.Join(Keys(all), ", "))
}

// FromLink returns the flavor whose host is in a Warcraft Logs link, or nil.
func FromLink(all map[string]*Flavor, link string) *Flavor {
	if !strings.Contains(link, "://") {
		return nil
	}
	u, err := url.Parse(link)
	if err != nil {
		return nil
	}
	for _, f := range all {
		if strings.EqualFold(u.Host, f.Host) {
			return f
		}
	}
	return nil
}
