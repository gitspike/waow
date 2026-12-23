package analysis

import (
	"math"
	"sort"
)

// PullSummary is a pull in a few numbers, to put next to another pull. Amounts are per second.
type PullSummary struct {
	Boss      string      `json:"boss"`
	Code      string      `json:"code"`
	FightID   int         `json:"fight"`
	Title     string      `json:"title"`
	Guild     string      `json:"guild"`
	Duration  int64       `json:"duration"`
	Kill      bool        `json:"kill"`
	BossPct   *float64    `json:"bossPct"`
	Tanks     int         `json:"tanks"`
	Healers   int         `json:"healers"`
	DPS       int         `json:"dps"`
	BossDmg   float64     `json:"bossDmg"`
	AddDmg    float64     `json:"addDmg"`
	Healing   float64     `json:"healing"`
	Taken     float64     `json:"taken"`
	LooseAdds float64     `json:"looseAdds"` // damage of adds to players who are not tanks
	Adds      int         `json:"adds"`
	AddLife   float64     `json:"addLife"` // mean seconds that an add lives
	Spread    *int        `json:"spread"`  // yards between the two bosses that are furthest apart, median; nil for one boss
	Deaths    int         `json:"deaths"`
	Kicks     int         `json:"kicks"`
	HeldBy    []NightTank `json:"heldBy"`
	// Health[p] is the first ms at which the bosses together had p% health or less; -1 if never.
	Health []int64 `json:"health"`
}

func Summary(r *Replay) PullSummary {
	s := PullSummary{Boss: r.Boss, Code: r.Code, FightID: r.FightID, Duration: r.Duration, Kill: r.Kill, BossPct: r.BossPct, HeldBy: r.mainTargets(), Health: r.healthTimes()}
	secs := math.Max(1, float64(r.Duration)/1000)
	life := 0.0
	var bosses []int
	for i, u := range r.Units {
		if len(u.Track) == 0 {
			continue
		}
		switch u.Kind {
		case "player":
			switch u.Role {
			case "tank":
				s.Tanks++
			case "healer":
				s.Healers++
			default:
				s.DPS++
			}
			s.Deaths += len(u.Dead)
		case "boss":
			bosses = append(bosses, i)
		case "add":
			s.Adds++
			life += float64(u.To-u.From) / 1000
		}
		for _, e := range u.Log {
			switch {
			case e[1] == LogDamage && u.Kind == "boss":
				s.BossDmg += float64(e[4])
			case e[1] == LogDamage && u.Kind == "add":
				s.AddDmg += float64(e[4])
			case e[1] == LogHeal && u.Kind == "player":
				s.Healing += float64(e[4])
			}
		}
	}
	for _, h := range r.Hits {
		s.Taken += float64(h.Amount)
		if h.Source >= 0 && r.Units[h.Source].Kind == "add" && r.Units[h.Target].Role != "tank" {
			s.LooseAdds += float64(h.Amount)
		}
	}
	for _, v := range []*float64{&s.BossDmg, &s.AddDmg, &s.Healing, &s.Taken, &s.LooseAdds} {
		*v = math.Round(*v / secs)
	}
	if s.Adds > 0 {
		s.AddLife = math.Round(life / float64(s.Adds))
	}
	for _, m := range r.Moments {
		if m.Kind == "kick" {
			s.Kicks++
		}
	}
	if len(bosses) > 1 {
		var far []float64
		b := replayBuilder{r: r}
		for t := int64(5000); t < r.Duration; t += 1000 { // the first seconds are the pull itself
			most := 0.0
			for i, p := range bosses {
				for _, q := range bosses[i+1:] {
					x, y, _ := b.posAt(p, t)
					x2, y2, _ := b.posAt(q, t)
					most = math.Max(most, math.Hypot(float64(x-x2), float64(y-y2))/100)
				}
			}
			far = append(far, most)
		}
		if len(far) > 0 {
			sort.Float64s(far)
			m := int(math.Round(far[len(far)/2]))
			s.Spread = &m
		}
	}
	return s
}

// healthTimes is the time at which the bosses first had each health %, from their mean. Healing
// does not turn it back.
func (r *Replay) healthTimes() []int64 {
	out := make([]int64, 101)
	for p := range out {
		out[p] = -1
	}
	out[100] = 0
	type sample struct {
		t       int64
		boss, h int
	}
	var all []sample
	n := 0
	for _, u := range r.Units {
		if u.Kind != "boss" || len(u.Track) == 0 {
			continue
		}
		for _, p := range u.Track {
			all = append(all, sample{int64(p[0]), n, p[4]})
		}
		n++
	}
	if n == 0 {
		return out
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].t < all[j].t })
	now, sum, low := make([]int, n), 100*n, 100
	for i := range now {
		now[i] = 100
	}
	for _, x := range all {
		sum += x.h - now[x.boss]
		now[x.boss] = x.h
		for p := int(math.Ceil(float64(sum) / float64(n))); low > p; {
			low--
			out[low] = x.t
		}
	}
	if r.Kill {
		for low > 0 {
			low--
			out[low] = r.Duration
		}
	}
	return out
}
