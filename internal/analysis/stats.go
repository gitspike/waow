// Package analysis turns raw fight data into profiles, compares them, and writes findings.
// Everything is normalised by fight length (per minute, % of fight), so a 2-minute top kill
// can be compared with a 4-minute kill. The analysis is fixed code: it never calls a model.
package analysis

import (
	"fmt"
	"math"
	"sort"
)

// Median is Python's statistics.median: the mean of the two middle values for an even count.
func Median(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	s := append([]float64(nil), vals...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// Quantile uses linear interpolation between the closest ranks.
func Quantile(vals []float64, p float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	s := append([]float64(nil), vals...)
	sort.Float64s(s)
	k := float64(len(s)-1) * p
	lo := int(k)
	hi := lo + 1
	if hi > len(s)-1 {
		hi = len(s) - 1
	}
	return s[lo] + (s[hi]-s[lo])*(k-float64(lo))
}

// Dist describes the top players on one measure.
type Dist struct {
	Median  float64 `json:"median"`
	P10     float64 `json:"p10"`
	P25     float64 `json:"p25"`
	P75     float64 `json:"p75"`
	P90     float64 `json:"p90"`
	Present float64 `json:"present"` // share of top players with a non-zero value
}

func dist(vals []float64) Dist {
	d := Dist{Median: Median(vals), P10: Quantile(vals, .1), P25: Quantile(vals, .25), P75: Quantile(vals, .75), P90: Quantile(vals, .9)}
	if len(vals) > 0 {
		n := 0
		for _, v := range vals {
			if v != 0 {
				n++
			}
		}
		d.Present = float64(n) / float64(len(vals))
	}
	return d
}

// FmtT formats seconds as m:ss, or "never" for nil.
func FmtT(t *float64) string {
	if t == nil {
		return "never"
	}
	return FmtS(*t)
}

func FmtS(t float64) string {
	s := int(math.RoundToEven(t))
	return fmt.Sprintf("%d:%02d", floorDiv(s, 60), ((s%60)+60)%60)
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func ptr(f float64) *float64 { return &f }
