package analysis

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/gitspike/waow/internal/data"
	"github.com/gitspike/waow/internal/wcl"
)

// Live coach: watch a live-logged report and print short feedback for one player after each
// finished boss pull.
//
// Cost control:
//   - Between pulls, only the report's fight list is read: about 2 points per poll
//     (measured 2026-12-21), so about 80 points per hour at the default 90 s interval.
//   - A pull is analysed once, after it has finished; its data is then cached forever.
//   - Top players are chosen once per boss and cached, so later pulls of the same boss are cheap.
//   - Output is a few lines per pull, so an agent that relays it reads little.

const MinPull = 15.0 // seconds; shorter boss fights are resets, not pulls

var boldRe = regexp.MustCompile(`\*\*(.+?)\*\*`)

func findingKey(f Finding) string {
	if m := boldRe.FindStringSubmatch(f.Text); m != nil {
		return m[1]
	}
	if len(f.Text) > 40 {
		return f.Text[:40]
	}
	return f.Text
}

type Coach struct {
	C        *wcl.Client
	Code     string
	Player   string
	Spec     string
	Top      int
	Words    BuffWordSet
	Rankings data.RankingFilter
	tops     map[int][]Profile
	prev     map[int]coachPrev
}

type coachPrev struct {
	me   Profile
	keys []string
}

func (co *Coach) topsFor(encID int, className string) []Profile {
	if co.tops == nil {
		co.tops = map[int][]Profile{}
	}
	if t, ok := co.tops[encID]; ok {
		return t
	}
	rankings, err := data.TopRankings(co.C, encID, className, co.Spec, "dps", 1, co.Rankings)
	var profs []Profile
	if err == nil {
		seen := map[string]bool{}
		for _, r := range rankings {
			if seen[r.Name] || r.Name == co.Player {
				continue
			}
			seen[r.Name] = true
			pf, err := data.GetPlayerFight(co.C, r.Report.Code, r.Report.FightID, r.Name, "dps")
			if err != nil {
				continue
			}
			profs = append(profs, BuildProfile(pf))
			if len(profs) >= co.Top {
				break
			}
		}
	}
	co.tops[encID] = profs
	return profs
}

// Pull analyses one finished pull and returns the feedback block.
func (co *Coach) Pull(meta data.ReportMeta, f data.Fight) string {
	if co.prev == nil {
		co.prev = map[int]coachPrev{}
	}
	enc := f.EncounterID
	n := 0
	for _, g := range meta.Fights {
		if g.EncounterID == enc && g.ID <= f.ID && g.Seconds() >= MinPull {
			n++
		}
	}
	state := "WIPE"
	if f.Killed() {
		state = "KILL"
	} else if f.BossPercentage != nil {
		state = fmt.Sprintf("WIPE, boss at %.0f%%", *f.BossPercentage)
	}
	L := []string{fmt.Sprintf("== %s · pull %d (fight %d) · %s · %s", f.Name, n, f.ID, state, FmtS(f.Seconds()))}

	var actor *data.Actor
	for i, a := range meta.MasterData.Actors {
		if a.Name == co.Player {
			actor = &meta.MasterData.Actors[i]
			break
		}
	}
	if actor == nil {
		return strings.Join(append(L, co.Player+" is not in this report."), "\n")
	}
	pf, err := data.GetPlayerFight(co.C, co.Code, f.ID, co.Player, "dps")
	if err != nil {
		return strings.Join(append(L, fmt.Sprintf("No data for %s: %v", co.Player, err)), "\n")
	}
	me := BuildProfile(pf)

	ds := append([]data.Entry(nil), pf.Tables.Deaths.Data.Entries...)
	if len(ds) > 0 {
		first := ds[0]
		for _, d := range ds[1:] {
			if d.Timestamp < first.Timestamp || (d.Timestamp == first.Timestamp && d.Name < first.Name) {
				first = d
			}
		}
		line := fmt.Sprintf("Raid: %d deaths. First: %s at %s", len(ds), first.Name, FmtS(float64(first.Timestamp-f.StartTime)/1000))
		if kb := kbName(first); kb != nil {
			line += fmt.Sprintf(" (%s)", *kb)
		}
		L = append(L, line+".")
	} else {
		L = append(L, "Raid: no deaths.")
	}

	tops := co.topsFor(enc, actor.SubType)
	if len(tops) == 0 {
		return strings.Join(append(L, fmt.Sprintf("No top %s %s data for this boss yet.", co.Spec, actor.SubType)), "\n")
	}
	res := Compare(me, tops, co.Words)
	med := res.Amount.Median
	if med == 0 {
		med = 1
	}
	line := fmt.Sprintf("You: %.0f DPS (%.0f%% of top median %.0f) · active %.0f%%", me.Amount, 100*me.Amount/med, med, me.ActivePct)
	prev, hasPrev := co.prev[enc]
	if hasPrev {
		line += fmt.Sprintf(" · %+.0f DPS vs last pull", me.Amount-prev.me.Amount)
	}
	L = append(L, line)

	var keys []string
	for _, x := range res.Findings {
		keys = append(keys, findingKey(x))
	}
	in := func(k string, list []string) bool {
		for _, x := range list {
			if x == k {
				return true
			}
		}
		return false
	}
	for i, x := range res.Findings {
		if i >= 3 {
			break
		}
		tag := ""
		if hasPrev && in(findingKey(x), prev.keys) {
			tag = " (again)"
		}
		L = append(L, fmt.Sprintf("  %d. %s%s", i+1, x.Plain(), tag))
	}
	if hasPrev {
		var fixed []string
		for i, k := range prev.keys {
			if i >= 3 {
				break
			}
			if !in(k, keys) {
				fixed = append(fixed, k)
			}
		}
		if len(fixed) > 0 {
			L = append(L, "  Fixed since last pull: "+strings.Join(fixed, ", ")+".")
		}
	}
	if len(me.Deaths) > 0 {
		var ts []string
		for _, d := range me.Deaths {
			ts = append(ts, FmtS(float64(d)))
		}
		L = append(L, "  You died at "+strings.Join(ts, ", ")+".")
	}
	co.prev[enc] = coachPrev{me, keys}
	return strings.Join(L, "\n")
}

type WatchOpts struct {
	Interval    time.Duration
	IdleStop    time.Duration
	MaxPolls    int
	LatestFirst bool
}

// Watch polls the report and writes one block per finished pull to w.
func Watch(co *Coach, o WatchOpts, w io.Writer) {
	done, lastEnd := map[int]bool{}, map[int]int64{}
	polls, lastNew := 0, time.Now()
	p0 := 0.0
	if p, err := data.GetPoints(co.C); err == nil {
		p0 = p.PointsSpentThisHour
	}
	fmt.Fprintf(w, "Watching %s for %s (%s). Poll every %.0fs, stop after %.0f min without a new pull.\n",
		co.Code, co.Player, co.Spec, o.Interval.Seconds(), o.IdleStop.Minutes())
	for {
		polls++
		meta, err := data.ReportMetaOf(co.C, co.Code, true)
		if err != nil {
			fmt.Fprintf(w, "poll failed: %v\n", err)
		} else {
			var pulls []data.Fight
			for _, f := range meta.Fights {
				if f.EncounterID != 0 && f.Seconds() >= MinPull {
					pulls = append(pulls, f)
				}
			}
			// finished = not the last fight, a kill, or its end did not move since the last poll
			var finished []data.Fight
			for i, f := range pulls {
				if done[f.ID] {
					continue
				}
				if e, ok := lastEnd[f.ID]; i < len(pulls)-1 || (ok && e == f.EndTime) || f.Killed() {
					finished = append(finished, f)
				}
			}
			lastEnd = map[int]int64{}
			for _, f := range pulls {
				lastEnd[f.ID] = f.EndTime
			}
			if polls == 1 && len(finished) > 0 {
				skip := finished
				if o.LatestFirst {
					skip = finished[:len(finished)-1]
				}
				for _, f := range skip {
					done[f.ID] = true
				}
				var keep []data.Fight
				for _, f := range finished {
					if !done[f.ID] {
						keep = append(keep, f)
					}
				}
				finished = keep
			}
			for _, f := range finished {
				done[f.ID] = true
				lastNew = time.Now()
				block := co.Pull(meta, f)
				pts := 0.0
				limit := 0.0
				if p, err := data.GetPoints(co.C); err == nil {
					pts, limit = p.PointsSpentThisHour, p.LimitPerHour
				}
				fmt.Fprintf(w, "%s\nAPI: %.0f/%.0f points this hour (%+.0f since start)\n\n", block, pts, limit, pts-p0)
			}
		}
		if o.MaxPolls > 0 && polls >= o.MaxPolls {
			return
		}
		if time.Since(lastNew) > o.IdleStop {
			fmt.Fprintf(w, "No new pull for %.0f min. Stopped.\n", o.IdleStop.Minutes())
			return
		}
		time.Sleep(o.Interval)
	}
}
