package analysis

import (
	"fmt"
	"sort"
	"strings"
)

// DeathCooldown is a big defensive that the player used on oneself in these pulls, but that was
// not active at the death. The log has no cooldowns. Ready compares the time since the last use
// with the shortest time between two uses by any player in these pulls. It is nil if no such
// time is known. Uses outside these pulls are not known.
type DeathCooldown struct {
	Name     string `json:"name"`
	Pulls    int    `json:"pulls"`     // pulls in which the player used it
	Ago      *int64 `json:"ago"`       // ms since the last use, also in an earlier pull; nil if not used before
	ThisPull bool   `json:"this_pull"` // the last use was in this pull
	Ready    *bool  `json:"ready"`
	Gap      int64  `json:"gap"` // the shortest time seen between two uses, ms; 0 if not known
}

// NightTank is the player who took most swings of a boss in a pull.
type NightTank struct {
	Boss   string `json:"boss"`
	Player string `json:"player"`
	Pct    int    `json:"pct"` // share of the swings
}

func (r *Replay) mainTargets() []NightTank {
	count, total := map[[2]int]int{}, map[int]int{}
	for _, h := range r.Hits {
		if h.Source >= 0 && r.Units[h.Source].Kind == "boss" && r.Abilities[h.Ability] == "Melee" {
			count[[2]int{h.Source, h.Target}]++
			total[h.Source]++
		}
	}
	out := []NightTank{}
	for i, u := range r.Units {
		best, c := -1, 0
		for k := range r.Units {
			if n := count[[2]int{i, k}]; n > c {
				best, c = k, n
			}
		}
		if best >= 0 && total[i] >= 5 {
			out = append(out, NightTank{u.Name, r.Units[best].Name, 100 * c / total[i]})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Boss < out[b].Boss })
	return out
}

// nightUses is, for each pull, the uses of big defensives: player, name, times in the pull.
type nightUses []map[string]map[string][]int64

// useGaps gives the shortest time between two uses of a defensive by the same player: inside one
// pull, and over all pulls. The second can be shorter, because a wipe can reset cooldowns.
func useGaps(pulls []*Replay, uses nightUses) (in, over map[string]int64) {
	in, over = map[string]int64{}, map[string]int64{}
	low := func(m map[string]int64, name string, v int64) {
		if old, ok := m[name]; !ok || v < old {
			m[name] = v
		}
	}
	last := map[[2]string]int64{}
	for i, r := range pulls {
		for player, m := range uses[i] {
			for name, ts := range m {
				for k, t := range ts {
					if k > 0 {
						low(in, name, t-ts[k-1])
						low(over, name, t-ts[k-1])
					} else if p, ok := last[[2]string{player, name}]; ok {
						low(over, name, r.Start+t-p)
					}
					last[[2]string{player, name}] = r.Start + t
				}
			}
		}
	}
	return in, over
}

// ownCooldowns lists the player's big defensives that were not active at a death in pull i.
func ownCooldowns(pulls []*Replay, uses nightUses, i int, x *DeathReview, gapIn, gapOver map[string]int64) []DeathCooldown {
	active, seen := nameSet(x.Active...), map[string]*DeathCooldown{}
	for j := range pulls {
		for name, ts := range uses[j][x.Name] {
			if active[name] {
				continue
			}
			c := seen[name]
			if c == nil {
				c = &DeathCooldown{Name: name}
				seen[name] = c
			}
			c.Pulls++
			for _, t := range ts {
				if ago := pulls[i].Start + x.T - pulls[j].Start - t; ago >= 0 && (c.Ago == nil || ago < *c.Ago) {
					c.Ago, c.ThisPull = &ago, i == j
				}
			}
		}
	}
	out := []DeathCooldown{}
	for name, c := range seen {
		c.Gap = gapOver[name]
		if c.ThisPull {
			c.Gap = gapIn[name]
		}
		if c.Ago == nil {
			yes := true // not used before in these pulls
			c.Ready = &yes
		} else if c.Gap > 0 {
			ready := *c.Ago >= c.Gap
			c.Ready = &ready
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

func agoText(ms int64) string {
	if ms < 120000 {
		return fmt.Sprintf("%d s", ms/1000)
	}
	return fmt.Sprintf("%d min", ms/60000)
}

func (c DeathCooldown) text(pulls int) string {
	var s string
	switch {
	case c.Ago == nil:
		return fmt.Sprintf("%s not used yet (this player used it later, in %d of %d pulls)", c.Name, c.Pulls, pulls)
	case c.ThisPull:
		s = c.Name + " used " + agoText(*c.Ago) + " before"
	default:
		s = c.Name + " not used in this pull, last used " + agoText(*c.Ago) + " before"
	}
	switch {
	case c.Ready == nil:
	case *c.Ready:
		s += fmt.Sprintf(": probably ready (seen again after %s)", agoText(c.Gap))
	default:
		s += fmt.Sprintf(": probably on cooldown (never seen again before %s)", agoText(c.Gap))
	}
	return s
}

// ready tells if the player probably had a big defensive to use. Potions and healthstones do not
// count: the log does not show if the player had one in the bags.
func (x *DeathReview) ready() bool {
	for _, c := range x.Own {
		if c.Ready != nil && *c.Ready && !strings.HasSuffix(c.Name, "Potion") && !strings.HasSuffix(c.Name, "stone") && !strings.HasSuffix(c.Name, "Stoneshield") {
			return true
		}
	}
	return false
}
