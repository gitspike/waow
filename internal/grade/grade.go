// Package grade turns measured values into report card grades from S+ to F.
//
// A grade compares a player with a reference group (top players or the own raid):
//   - S+: at or better than the best tenth of the group (p90, or p10 when lower is better)
//   - S: at or better than the median
//   - A, B, C, D: at least 90%, 75%, 60%, 40% of the median
//   - F: below 40%, or not done
//   - ?: not enough data
//
// The package has no API calls and no game knowledge. Callers decide what to grade.
package grade

import (
	"encoding/json"
	"math"
)

type Grade int

const (
	Unknown Grade = iota
	F
	D
	C
	B
	A
	S
	SPlus
)

var names = [...]string{"?", "F", "D", "C", "B", "A", "S", "S+"}

func (g Grade) String() string {
	if g < Unknown || g > SPlus {
		return "?"
	}
	return names[g]
}

func (g Grade) MarshalJSON() ([]byte, error) { return json.Marshal(g.String()) }

// points of each grade, for weighted means. D and F are far apart: a missing part weighs more.
var points = [...]float64{0, 0, 4, 6, 7, 8, 9, 10}

// Points gives the grade as a number for weighted means. Unknown gives 0; callers skip it.
func (g Grade) Points() float64 {
	if g <= Unknown || g > SPlus {
		return 0
	}
	return points[g]
}

// FromPoints gives the grade nearest to a weighted mean of points.
func FromPoints(p float64) Grade {
	switch {
	case p >= 9.5:
		return SPlus
	case p >= 8.5:
		return S
	case p >= 7.5:
		return A
	case p >= 6.5:
		return B
	case p >= 5:
		return C
	case p >= 2:
		return D
	}
	return F
}

// Step moves a grade n steps down (n > 0) or up (n < 0), within F to S+. Unknown stays Unknown.
func Step(g Grade, n int) Grade {
	if g == Unknown {
		return g
	}
	g -= Grade(n)
	return min(max(g, F), SPlus)
}

// Cap gives g, but not better than top.
func Cap(g, top Grade) Grade {
	if g == Unknown {
		return g
	}
	return min(g, top)
}

// MinRefs is the smallest reference group that gives a grade.
const MinRefs = 5

// Ref describes the reference group on one measure.
type Ref struct {
	Median float64 `json:"median"`
	P10    float64 `json:"p10"`
	P90    float64 `json:"p90"`
	N      int     `json:"n"`
}

func fromRatio(r float64) Grade {
	switch {
	case r >= 1:
		return S
	case r >= .9:
		return A
	case r >= .75:
		return B
	case r >= .6:
		return C
	case r >= .4:
		return D
	}
	return F
}

// Ratio grades a value where higher is better.
func Ratio(me float64, r Ref) Grade {
	if r.N < MinRefs {
		return Unknown
	}
	if r.P90 > 0 && me >= r.P90 {
		return SPlus
	}
	if r.Median <= 0 {
		return S
	}
	return fromRatio(me / r.Median)
}

// Inverse grades a value where lower is better (damage taken, idle time).
func Inverse(me float64, r Ref) Grade {
	if r.N < MinRefs {
		return Unknown
	}
	if me <= r.P10 || me <= 0 {
		return SPlus
	}
	if r.Median <= 0 {
		// Nobody in the group has it, the player does.
		return F
	}
	return fromRatio(r.Median / me)
}

// Ceiling grades a value near a ceiling (active time near 100%) by its distance to the ceiling,
// where lower is better. A ratio of 88% to 98% would give A; the idle share 12% to 2% gives F.
func Ceiling(me float64, r Ref, ceiling float64) Grade {
	idle := Ref{Median: ceiling - r.Median, P10: ceiling - r.P90, P90: ceiling - r.P10, N: r.N}
	return Inverse(ceiling-me, idle)
}

// TimingWindow is the distance in % of the fight from the reference first use that is on time.
const TimingWindow = 15.0

// Uses grades the use count of a cooldown in whole uses, and the time of the first use in % of
// the fight. expected is the count of the reference group for this fight length. mePct and
// refPct are nil when there is no use.
func Uses(me, expected int, mePct, refPct *float64) Grade {
	if expected <= 0 {
		return Unknown
	}
	g := fromRatio(float64(me) / float64(expected))
	if mePct != nil && refPct != nil && math.Abs(*mePct-*refPct) > TimingWindow {
		g = Step(g, 1)
	}
	return g
}

// Checklist grades a list of things to have. Each missing item costs one step, each heavy
// missing item (a flask) two.
func Checklist(missing, heavy int) Grade {
	return Step(S, missing+2*heavy)
}

// Item is one graded measure.
type Item struct {
	Name   string  `json:"name"`
	Grade  Grade   `json:"grade"`
	Weight float64 `json:"weight"`
	Text   string  `json:"text"` // the numbers behind the grade
}

// Combine gives the weighted mean of the items. Unknown items and items with weight 0 do not
// count. Only Unknown items give Unknown.
func Combine(items []Item) (Grade, float64) {
	var sum, w float64
	for _, it := range items {
		if it.Grade == Unknown || it.Weight <= 0 {
			continue
		}
		sum += it.Grade.Points() * it.Weight
		w += it.Weight
	}
	if w == 0 {
		return Unknown, 0
	}
	p := sum / w
	return FromPoints(p), p
}
