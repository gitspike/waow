// Package render writes analysis results as Markdown reports.
package render

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/flavor"
)

// CompareContext is what the comparison report needs besides the result.
type CompareContext struct {
	Spec      string `json:"spec"`
	ClassName string `json:"class_name"`
	Metric    string `json:"metric"`
	Selection string `json:"selection"`
	Parse     int    `json:"parse"`
}

func pct(v float64) string { return fmt.Sprintf("%.0f%%", v) }

// pyFloat prints a float like Python's str(): 34.0, 0.01, 12.5.
func pyFloat(f *float64) string {
	if f == nil {
		return "None"
	}
	s := strconv.FormatFloat(*f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eEn") {
		s += ".0"
	}
	return s
}

func pyInt(p *int) string {
	if p == nil {
		return "None"
	}
	return strconv.Itoa(*p)
}

func Compare(res analysis.Comparison, ctx CompareContext, fl *flavor.Flavor) string {
	me, a := res.Me, res.Amount
	unit := strings.ToUpper(ctx.Metric)
	ft := analysis.FmtS
	var L []string
	add := func(format string, args ...any) { L = append(L, fmt.Sprintf(format, args...)) }
	add("# %s vs top %s %ss: %s", me.Name, ctx.Spec, ctx.ClassName, me.Boss)
	add("")
	add("Your kill: [%s #%d](%s) · %s · parse **%d** · #%s of %d in your raid", me.Code, me.FightID,
		fl.LogURL(me.Code, me.FightID), ft(me.Duration), ctx.Parse, pyInt(me.RaidRank), me.RaidPlayers)
	add("Compared with **%d top %s %ss** (%s).", res.N, ctx.Spec, ctx.ClassName, ctx.Selection)
	add("")
	add("| | You | Top median | Top middle half |")
	add("|---|---|---|---|")
	add("| %s | **%.0f** | %.0f | %.0f–%.0f |", unit, me.Amount, a.Median, a.P25, a.P75)
	add("| Kill length | %s | %s | %s–%s |", ft(me.Duration), ft(res.Duration.Median), ft(res.Duration.P25), ft(res.Duration.P75))
	if me.Ilvl != nil && *me.Ilvl != 0 {
		add("| Item level | %.1f | %.1f | %.1f–%.1f |", *me.Ilvl, res.Ilvl.Median, res.Ilvl.P25, res.Ilvl.P75)
	}
	add("| Active time | %s | %s | %s–%s |", pct(me.ActivePct), pct(res.Active.Median), pct(res.Active.P25), pct(res.Active.P75))
	if res.NDefense > 0 {
		add("| Damage taken /s | %.0f | %.0f | %.0f–%.0f |", me.TakenPS, res.TakenPS.Median, res.TakenPS.P25, res.TakenPS.P75)
	} else {
		add("| Damage taken /s | %.0f | not read | (use `--full-refs`) |", me.TakenPS)
	}
	add("")
	add("You did **%.0f%%** of the top median %s.", 100*me.Amount/a.Median, unit)
	add("")
	add("## Biggest differences")
	add("")
	if len(res.Findings) > 0 {
		for i, f := range res.Findings {
			add("%d. %s", i+1, f.Text)
		}
	} else {
		add("Nothing stands out: your profile is inside the top players' range on every measure.")
	}
	add("")
	add("## Cooldowns and consumables")
	add("")
	add("| Ability | Your uses (times) | Top: expected uses for your kill length | Top first use (median) | Top players using it |")
	add("|---|---|---|---|---|")
	for _, r := range res.Cooldowns {
		var ts []string
		for i, t := range r.MeTimes {
			if i >= 6 {
				break
			}
			ts = append(ts, ft(t))
		}
		times := strings.Join(ts, ", ")
		if times == "" {
			times = "—"
		}
		add("| %s | %d (%s) | %.1f | %s | %s |", r.Ability, r.MeUses, times, r.ExpectedUses, analysis.FmtT(r.TopFirst), pct(100*r.Present))
	}
	add("")
	add("## Rotation: casts per minute")
	add("")
	add("| Ability | You | Top median | Top middle half |")
	add("|---|---|---|---|")
	for _, r := range res.Rotation {
		add("| %s | %.1f | %.1f | %.1f–%.1f |", r.Ability, r.Me, r.Median, r.P25, r.P75)
	}
	add("")
	add("## Where the damage comes from (%% of own total)")
	add("")
	add("| Source | You | Top median | Top middle half |")
	add("|---|---|---|---|")
	for _, r := range res.Sources {
		add("| %s | %.1f%% | %.1f%% | %.1f–%.1f%% |", r.Ability, r.Me, r.Median, r.P25, r.P75)
	}
	add("")
	add("## Buffs (uptime)")
	add("")
	add("| Buff | Source | You | Top median | Top players with it |")
	add("|---|---|---|---|---|")
	who := map[string]string{"self": "you", "raid": "raid", "proc": "proc/talent"}
	for _, r := range res.Buffs {
		add("| %s | %s | %s | %s | %s |", r.Buff, who[r.Owner], pct(r.Me), pct(r.Median), pct(100*r.Present))
	}
	add("")
	add("## Top players compared")
	add("")
	for _, t := range res.Tops {
		add("- [%s](%s): %.0f %s, %s", t.Name, fl.LogURL(t.Code, t.FightID), t.Amount, unit, ft(t.Duration))
	}
	add("")
	add("*Rates are per minute and uptimes are %% of the fight, so kills of different lengths compare fairly. " +
		"Raid buffs depend partly on your raid's composition, not only on you.*")
	return strings.Join(L, "\n") + "\n"
}
