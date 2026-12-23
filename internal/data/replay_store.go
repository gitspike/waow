package data

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// A saved pull has two files:
//
//	<replays>/raw/<code>_<fight>.json.gz   the API's answers, unchanged. Written once, never edited.
//	<replays>/<code>_<fight>.json.gz       the efficient form, made from the raw file. waow reads this.
//
// Both are gzip with one JSON value per line, and ReplayMeta first. So a list of the folder
// reads only first lines. The efficient form has the events as columns of integers.

// replayVersion is the version of the efficient form. Rules, so that old files always work:
//
//   - Raise it by one for every change, also for a new column.
//   - ReplayMeta is the same in all versions: add fields to it, but never change or remove one.
//   - An old file is made again from its raw file. If there is no raw file, replayUpgrades
//     changes it step by step. A step is needed only if the old data must change; a column that
//     an old file does not have reads as zeros.
//   - A file from a newer waow gives ErrNewerReplay, and is never written over.
//   - Add a file of the new version to testdata (go test ./internal/data -run Golden -update).
var replayVersion = 1

// replayUpgrades[n] changes a body from version n to n+1.
var replayUpgrades = map[int]func(*replayBody) error{}

var ErrNewerReplay = errors.New("this pull was saved by a newer waow: update waow to open it")

type ReplayMeta struct {
	Format int       `json:"format"` // replayVersion of the file; 0 in a raw file
	Code   string    `json:"code"`
	Host   string    `json:"host"`
	Title  string    `json:"title"`
	Guild  string    `json:"guild,omitempty"` // not in files from before 2026-12-23
	Start  int64     `json:"start"`           // time of the pull, Unix ms
	Fight  Fight     `json:"fight"`
	Saved  time.Time `json:"saved"`
}

type ReplayFile struct {
	Meta   ReplayMeta
	Info   ReplayInfo
	Events []ReplayEvent
}

type replayBody struct {
	Info  ReplayInfo       `json:"info"`
	Types []string         `json:"types"`
	N     int              `json:"n"`
	Cols  map[string][]int `json:"cols"`
}

type replayColumn struct {
	name string
	get  func(*ReplayEvent) int
	set  func(*ReplayEvent, int)
}

func intCol(name string, f func(*ReplayEvent) *int) replayColumn {
	return replayColumn{name, func(e *ReplayEvent) int { return *f(e) }, func(e *ReplayEvent, v int) { *f(e) = v }}
}

func numCol(name string, f func(*ReplayEvent) *float64) replayColumn {
	return replayColumn{name, func(e *ReplayEvent) int { return int(*f(e)) }, func(e *ReplayEvent, v int) { *f(e) = float64(v) }}
}

func boolCol(name string, f func(*ReplayEvent) *bool) replayColumn {
	return replayColumn{name, func(e *ReplayEvent) int {
		if *f(e) {
			return 1
		}
		return 0
	}, func(e *ReplayEvent, v int) { *f(e) = v == 1 }}
}

// posCol is x, y or facing. The API gives them only when ResourceActor is set.
func posCol(name string, f func(*ReplayEvent) **int) replayColumn {
	return replayColumn{name, func(e *ReplayEvent) int {
		if p := *f(e); p != nil {
			return *p
		}
		return 0
	}, func(e *ReplayEvent, v int) {
		if e.ResourceActor > 0 {
			*f(e) = &v
		}
	}}
}

// The actor column comes before the positions, which need it. Timestamp and type are apart.
var replayColumns = []replayColumn{
	intCol("source", func(e *ReplayEvent) *int { return &e.SourceID }),
	intCol("sourceInst", func(e *ReplayEvent) *int { return &e.SourceInstance }),
	intCol("target", func(e *ReplayEvent) *int { return &e.TargetID }),
	intCol("targetInst", func(e *ReplayEvent) *int { return &e.TargetInstance }),
	intCol("ability", func(e *ReplayEvent) *int { return &e.AbilityGameID }),
	intCol("extra", func(e *ReplayEvent) *int { return &e.ExtraAbility }),
	intCol("killAbility", func(e *ReplayEvent) *int { return &e.KillingAbility }),
	intCol("killer", func(e *ReplayEvent) *int { return &e.KillerID }),
	intCol("killerInst", func(e *ReplayEvent) *int { return &e.KillerInstance }),
	boolCol("feign", func(e *ReplayEvent) *bool { return &e.Feign }),
	boolCol("melee", func(e *ReplayEvent) *bool { return &e.Melee }),
	intCol("hit", func(e *ReplayEvent) *int { return &e.HitType }),
	numCol("amount", func(e *ReplayEvent) *float64 { return &e.Amount }),
	numCol("absorbed", func(e *ReplayEvent) *float64 { return &e.Absorbed }),
	numCol("overkill", func(e *ReplayEvent) *float64 { return &e.Overkill }),
	numCol("overheal", func(e *ReplayEvent) *float64 { return &e.Overheal }),
	numCol("blocked", func(e *ReplayEvent) *float64 { return &e.Blocked }),
	numCol("unmitigated", func(e *ReplayEvent) *float64 { return &e.Unmitigated }),
	boolCol("tick", func(e *ReplayEvent) *bool { return &e.Tick }),
	boolCol("aoe", func(e *ReplayEvent) *bool { return &e.AoE }),
	intCol("stack", func(e *ReplayEvent) *int { return &e.Stack }),
	intCol("sourceMark", func(e *ReplayEvent) *int { return &e.SourceMarker }),
	intCol("targetMark", func(e *ReplayEvent) *int { return &e.TargetMarker }),
	intCol("actor", func(e *ReplayEvent) *int { return &e.ResourceActor }),
	posCol("x", func(e *ReplayEvent) **int { return &e.X }),
	posCol("y", func(e *ReplayEvent) **int { return &e.Y }),
	posCol("facing", func(e *ReplayEvent) **int { return &e.Facing }),
	numCol("hp", func(e *ReplayEvent) *float64 { return &e.HitPoints }),
	numCol("maxHp", func(e *ReplayEvent) *float64 { return &e.MaxHitPoints }),
	intCol("mana", func(e *ReplayEvent) *int { return &e.Mana }),
	intCol("maxMana", func(e *ReplayEvent) *int { return &e.MaxMana }),
}

var reportCode = regexp.MustCompile(`^[A-Za-z0-9]{16}$`)

// ValidCode tells if s has the form of a report code. Codes are used in file names.
func ValidCode(s string) bool { return reportCode.MatchString(s) }

func replayPath(dir, code string, fight int) (string, error) {
	if !ValidCode(code) {
		return "", fmt.Errorf("%q is not a report code", code)
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d.json.gz", code, fight)), nil
}

func SaveReplay(dir string, f *ReplayFile) (string, error) {
	path, err := replayPath(dir, f.Meta.Code, f.Meta.Fight.ID)
	if err != nil {
		return "", err
	}
	if m, err := readReplay(path, nil); err == nil && m.Format > replayVersion {
		return "", ErrNewerReplay
	}
	f.Meta.Format = replayVersion
	body := replayBody{N: len(f.Events), Cols: map[string][]int{}}
	types, used, units := map[string]int{}, map[int]bool{}, map[int]bool{}
	ts, ty := make([]int, body.N), make([]int, body.N)
	last := f.Meta.Fight.StartTime
	for i := range f.Events {
		e := &f.Events[i]
		ts[i], last = int(e.Timestamp-last), e.Timestamp // differences are small numbers
		n, ok := types[e.Type]
		if !ok {
			n = len(body.Types)
			types[e.Type] = n
			body.Types = append(body.Types, e.Type)
		}
		ty[i] = n
		used[e.AbilityGameID], used[e.ExtraAbility], used[e.KillingAbility] = true, true, true
		units[e.SourceID], units[e.TargetID], units[e.KillerID] = true, true, true
	}
	body.Cols["time"], body.Cols["type"] = ts, ty
	for _, c := range replayColumns {
		v, any := make([]int, body.N), false
		for i := range f.Events {
			v[i] = c.get(&f.Events[i])
			any = any || v[i] != 0
		}
		if any {
			body.Cols[c.name] = v
		}
	}
	// the report's lists cover the whole raid night: keep what this pull uses
	body.Info.PD = f.Info.PD
	for _, a := range f.Info.MasterData.Abilities {
		if used[a.GameID] {
			body.Info.MasterData.Abilities = append(body.Info.MasterData.Abilities, a)
		}
	}
	for _, a := range f.Info.MasterData.Actors {
		if units[a.ID] {
			body.Info.MasterData.Actors = append(body.Info.MasterData.Actors, a)
		}
	}
	return path, writeLines(dir, path, f.Meta, body)
}

// writeLines writes a gzip file with one JSON value per line. The file appears when it is whole.
func writeLines(root, path string, lines ...any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// the files name other players: keep them out of the tool home's git repo
	if gi := filepath.Join(root, ".gitignore"); !exists(gi) {
		_ = os.WriteFile(gi, []byte("*\n"), 0o644)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".saving-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	z := gzip.NewWriter(tmp)
	enc := json.NewEncoder(z)
	enc.SetEscapeHTML(false)
	for _, l := range lines {
		if err := enc.Encode(l); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func rawPath(dir, code string, fight int) (string, error) {
	return replayPath(filepath.Join(dir, "raw"), code, fight)
}

// SaveRawReplay writes the archive file of a pull.
func SaveRawReplay(dir string, r *RawReplay) error {
	path, err := rawPath(dir, r.Meta.Code, r.Meta.Fight.ID)
	if err != nil {
		return err
	}
	lines := []any{r.Meta, r.Info}
	for _, p := range r.Pages {
		lines = append(lines, p)
	}
	return writeLines(dir, path, lines...)
}

func LoadRawReplay(dir, code string, fight int) (*RawReplay, error) {
	path, err := rawPath(dir, code, fight)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	z, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	r, dec := &RawReplay{}, json.NewDecoder(z)
	if err := dec.Decode(&r.Meta); err != nil {
		return nil, err
	}
	if err := dec.Decode(&r.Info); err != nil {
		return nil, err
	}
	for {
		var p json.RawMessage
		if err := dec.Decode(&p); err == io.EOF {
			return r, nil
		} else if err != nil {
			return nil, err
		}
		r.Pages = append(r.Pages, p)
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// readReplay reads the first line, and the body if it is asked for.
func readReplay(path string, body *replayBody) (ReplayMeta, error) {
	var m ReplayMeta
	file, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer file.Close()
	z, err := gzip.NewReader(file)
	if err != nil {
		return m, err
	}
	r := bufio.NewReader(z)
	line, err := r.ReadBytes('\n')
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(line, &m); err != nil {
		return m, err
	}
	if body == nil {
		return m, nil
	}
	if m.Format > replayVersion {
		return m, ErrNewerReplay // the next line can have any form
	}
	b, err := io.ReadAll(r) // to the end, so gzip checks the file
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, body)
}

// LoadReplay reads a saved pull. If the efficient file is old, broken or gone, it makes it again
// from the raw file. The error is fs.ErrNotExist if the pull is not saved at all.
func LoadReplay(dir, code string, fight int) (*ReplayFile, error) {
	path, err := replayPath(dir, code, fight)
	if err != nil {
		return nil, err
	}
	m, err := readReplay(path, nil)
	if err == nil && m.Format > replayVersion {
		return nil, ErrNewerReplay
	}
	if err == nil && m.Format == replayVersion {
		if f, err := decodeReplay(path); err == nil {
			return f, nil
		}
	}
	raw, rawErr := LoadRawReplay(dir, code, fight)
	if rawErr == nil {
		f, err := raw.Parse()
		if err != nil {
			return nil, err
		}
		if _, err := SaveReplay(dir, f); err != nil {
			return nil, err
		}
		return decodeReplay(path)
	}
	return decodeReplay(path) // no usable raw file: the old efficient file can still be good
}

// decodeReplay reads an efficient file of this version or an older one.
func decodeReplay(path string) (*ReplayFile, error) {
	var b replayBody
	m, err := readReplay(path, &b)
	if err != nil {
		return nil, err
	}
	for v := m.Format; v < replayVersion; v++ {
		if up := replayUpgrades[v]; up != nil {
			if err := up(&b); err != nil {
				return nil, fmt.Errorf("%s: from version %d: %w", filepath.Base(path), v, err)
			}
		}
	}
	for name, v := range b.Cols {
		if len(v) != b.N {
			return nil, fmt.Errorf("%s: column %s has %d rows, not %d", filepath.Base(path), name, len(v), b.N)
		}
	}
	ts, ty := b.Cols["time"], b.Cols["type"]
	if ts == nil || ty == nil {
		return nil, fmt.Errorf("%s has no events", filepath.Base(path))
	}
	f := &ReplayFile{Meta: m, Info: b.Info, Events: make([]ReplayEvent, b.N)}
	at := m.Fight.StartTime
	for i := range f.Events {
		at += int64(ts[i])
		if ty[i] < 0 || ty[i] >= len(b.Types) {
			return nil, fmt.Errorf("%s: unknown event type", filepath.Base(path))
		}
		f.Events[i].Timestamp, f.Events[i].Type = at, b.Types[ty[i]]
	}
	for _, c := range replayColumns {
		if v := b.Cols[c.name]; v != nil {
			for i := range f.Events {
				c.set(&f.Events[i], v[i])
			}
		}
	}
	return f, nil
}

// ListReplays gives the saved pulls, newest first. Files it cannot read are left out.
func ListReplays(dir string) []ReplayMeta {
	paths, _ := filepath.Glob(filepath.Join(dir, "*.json.gz"))
	out := []ReplayMeta{}
	for _, p := range paths {
		if m, err := readReplay(p, nil); err == nil {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start > out[j].Start })
	return out
}
