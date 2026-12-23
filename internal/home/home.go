// Package home finds and creates the tool home: the folder that holds one user's data.
// The tool itself holds only code.
//
//	<home>/
//	  .env           WCL_CLIENT_ID, WCL_CLIENT_SECRET (your own API keys)
//	  profile.json   flavor, region, server, guild, characters (aliases such as "main")
//	  cache/         API responses, one folder per Warcraft Logs site
//	  replays/       saved pulls for `waow replay`, and the raw API answers in raw/
//	  reports/       Markdown reports written by the commands (default place; --out writes elsewhere)
//
// Everything else is up to the user or their agent: scratch folders per analysis, notes, any
// layout. The tool does not create or expect them. init gitignores .env, cache/, reports/ and
// scratch/, so only what the user chooses to keep (for example notes) goes into git.
//
//	flavors/       optional: your own flavor packs, or changes to the built-in ones
//
// Lookup, first match wins: WAOW_HOME; the current directory or a parent of it that contains
// profile.json; ~/waow.
package home

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const Marker = "profile.json"

type Character struct {
	Name   string `json:"name"`
	Class  string `json:"class,omitempty"`
	Spec   string `json:"spec,omitempty"`
	Race   string `json:"race,omitempty"`
	Flavor string `json:"flavor,omitempty"`
	Region string `json:"region,omitempty"`
	Server string `json:"server,omitempty"`
}

type Profile struct {
	Flavor     string               `json:"flavor,omitempty"`
	Region     string               `json:"region,omitempty"`
	Server     string               `json:"server,omitempty"`
	Guild      string               `json:"guild,omitempty"`
	Characters map[string]Character `json:"characters,omitempty"`
	RaidGroups map[string]string    `json:"raid_groups,omitempty"`
}

type Home struct {
	Path, Cache, Reports, Replays, Flavors, EnvFile, ProfileFile string
}

func New(path string) *Home {
	return &Home{
		Path: path, Cache: filepath.Join(path, "cache"), Reports: filepath.Join(path, "reports"),
		Flavors: filepath.Join(path, "flavors"), Replays: filepath.Join(path, "replays"),
		EnvFile: filepath.Join(path, ".env"), ProfileFile: filepath.Join(path, Marker),
	}
}

func Find() *Home {
	if p := os.Getenv("WAOW_HOME"); p != "" {
		return New(expand(p))
	}
	if cwd, err := os.Getwd(); err == nil {
		for d := cwd; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, Marker)); err == nil {
				return New(d)
			}
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	h, _ := os.UserHomeDir()
	return New(filepath.Join(h, "waow"))
}

func expand(p string) string {
	if strings.HasPrefix(p, "~/") {
		h, _ := os.UserHomeDir()
		p = filepath.Join(h, p[2:])
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

func (h *Home) Profile() Profile {
	var p Profile
	if b, err := os.ReadFile(h.ProfileFile); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}

// Character resolves an alias ("main", an alt key) or a name. Unknown names pass through.
func (h *Home) Character(name string) (string, Character) {
	p := h.Profile()
	if c, ok := p.Characters[name]; ok {
		if c.Name == "" {
			c.Name = name
		}
		return c.Name, c
	}
	for _, c := range p.Characters {
		if strings.EqualFold(c.Name, name) {
			return c.Name, c
		}
	}
	return name, Character{}
}

// Env reads .env, then lets WCL_* and WAOW_* environment variables override it.
func (h *Home) Env() map[string]string {
	env := map[string]string{}
	if f, err := os.Open(h.EnvFile); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
				continue
			}
			k, v, _ := strings.Cut(line, "=")
			env[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
		f.Close()
	}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "WCL_") || strings.HasPrefix(k, "WAOW_") {
			env[k] = v
		}
	}
	return env
}

// gitignore keeps secrets and everything the tool or a scratch session can make again out of git.
const gitignore = ".env\ncache/\nreports/\nscratch/\n"

const envTemplate = `# Your own Warcraft Logs API client: https://www.warcraftlogs.com/api/clients/
# (redirect URL http://localhost, not public). Never share these values.
WCL_CLIENT_ID=
WCL_CLIENT_SECRET=
`

var profileTemplate = Profile{
	Flavor: "retail", Region: "EU", Server: "", Guild: "",
	Characters: map[string]Character{"main": {Name: "", Class: "", Spec: ""}},
}

// Init creates a tool home. Existing files are kept. It returns the names it created.
func Init(path string, git bool) (*Home, []string, error) {
	h := New(expand(path))
	for _, d := range []string{h.Path, h.Cache, h.Reports} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, nil, err
		}
	}
	var made []string
	if _, err := os.Stat(h.EnvFile); os.IsNotExist(err) {
		if err := os.WriteFile(h.EnvFile, []byte(envTemplate), 0o600); err != nil {
			return nil, nil, err
		}
		made = append(made, ".env")
	}
	if _, err := os.Stat(h.ProfileFile); os.IsNotExist(err) {
		b, _ := json.MarshalIndent(profileTemplate, "", "  ")
		if err := os.WriteFile(h.ProfileFile, append(b, '\n'), 0o644); err != nil {
			return nil, nil, err
		}
		made = append(made, Marker)
	}
	if git {
		gi := filepath.Join(h.Path, ".gitignore")
		if _, err := os.Stat(gi); os.IsNotExist(err) {
			if err := os.WriteFile(gi, []byte(gitignore), 0o644); err != nil {
				return nil, nil, err
			}
			made = append(made, ".gitignore")
		}
		if _, err := os.Stat(filepath.Join(h.Path, ".git")); os.IsNotExist(err) {
			if out, err := exec.Command("git", "init", "-q", h.Path).CombinedOutput(); err != nil {
				return nil, nil, fmt.Errorf("git init: %v: %s", err, out)
			}
			made = append(made, ".git")
		}
	}
	return h, made, nil
}
