package render

import (
	"fmt"
	"strings"

	"github.com/gitspike/waow/internal/analysis"
	"github.com/gitspike/waow/internal/flavor"
)

// FightResult is everything the fight report shows. It is also the JSON result of `waow fight`.
type FightResult struct {
	Schema    string `json:"schema"`
	Flavor    string `json:"flavor"`
	Encounter struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"encounter"`
	Code      string                  `json:"code"`
	PickLabel string                  `json:"pick_label"`
	RefsMeta  string                  `json:"refs_meta"`
	Night     []analysis.NightRow     `json:"night"`
	Pull      analysis.PullProfile    `json:"pull"`
	Kills     analysis.KillComparison `json:"kills"`
	Timeline  []analysis.TimelineRow  `json:"timeline"`
	Mana      map[string][]*int       `json:"mana"`
	ManaOrder []string                `json:"mana_order"`
	Findings  []analysis.Finding      `json:"findings"`
	Report    string                  `json:"report_file,omitempty"`
}

func first(s string) string { f, _, _ := strings.Cut(s, " "); return f }

func Fight(r FightResult, fl *flavor.Flavor) string {
	us, cmp, k, ft := r.Pull, r.Kills, analysis.K, analysis.FmtS
	var L []string
	add := func(format string, args ...any) { L = append(L, fmt.Sprintf(format, args...)) }
	state := "KILL"
	if !us.Kill {
		state = "wipe at " + pyFloat(us.BossPct) + "%"
	}
	add("# %s: why no kill yet", r.Encounter.Name)
	add("")
	add("Report [%s](%s) · %d pulls · analysed pull: **#%d** (%s), %s, %s", r.Code, fl.LogURL(r.Code, us.FightID),
		len(r.Night), us.FightID, r.PickLabel, ft(us.Duration), state)
	add("Benchmarked against **%d kills** by other raids (%s).", cmp.N, r.RefsMeta)
	add("")
	add("## Key findings")
	add("")
	for i, f := range r.Findings {
		add("%d. %s", i+1, f.Text)
	}
	add("")

	add("## The night")
	add("")
	add("| Pull | Fight | Length | Boss HP left | Raid DPS | Deaths | First death |")
	add("|---|---|---|---|---|---|---|")
	for _, row := range r.Night {
		fds := "—"
		if len(row.Deaths) > 0 {
			d := row.Deaths[0]
			kb := "?"
			if d.KB != nil {
				kb = *d.KB
			}
			fds = fmt.Sprintf("%s %s (%s)", ft(d.T), d.Name, kb)
		}
		hp := "KILL"
		if !row.Kill {
			hp = pyFloat(row.BossPct) + "%"
		}
		add("| %d | %d | %s | %s | %s | %d | %s |", row.N, row.FightID, ft(row.Duration), hp, k(row.RaidDPS), len(row.Deaths), fds)
	}
	if kb := analysis.KillingBlows(r.Night, 8); len(kb) > 0 {
		add("")
		add("Killing blows, all pulls: %s", strings.Join(kb, ", "))
	}
	add("")

	add("## This pull vs kills")
	add("")
	add("| | This pull | Kills (median) |")
	add("|---|---|---|")
	add("| Length | %s | %s |", ft(us.Duration), ft(cmp.Duration))
	add("| Damage to boss /s | %s | %s |", k(us.BossDPS), k(cmp.BossDPS))
	add("| Raid damage /s (all targets) | %s | %s |", k(us.RaidDPS), k(cmp.RaidDPS))
	add("| Raid healing /s | %s | %s |", k(us.RaidHPS), k(cmp.RaidHPS))
	add("| Raid damage taken /s | %s | %s |", k(us.TakenPS), k(cmp.TakenPS))
	add("| Deaths | %d | %.0f |", len(us.Deaths), cmp.Deaths)
	add("| Tanks / healers / DPS | %d / %d / %d | %.0f / %.0f / %.0f |", len(us.Comp["tanks"]), len(us.Comp["healers"]), len(us.Comp["dps"]),
		cmp.Comp["tanks"], cmp.Comp["healers"], cmp.Comp["dps"])
	add("")

	add("## Damage taken by ability (per second)")
	add("")
	add("| Ability | This pull | Kills (median) | Kills that take it | Hit hardest here |")
	add("|---|---|---|---|---|")
	for i, t := range cmp.Taken {
		if i >= 15 {
			break
		}
		var who []string
		for _, n := range t.TopPlayers(3) {
			who = append(who, fmt.Sprintf("%s %s", n, k(t.Players[n])))
		}
		add("| %s | %s | %s | %.0f%% | %s |", t.Ability, k(t.Us), k(t.Ref), t.RefPresent*100, strings.Join(who, ", "))
	}
	add("")

	add("## Boss ability timing (first cast)")
	add("")
	add("Earlier than kills = this phase arrived sooner; later = slower damage, or the raid wiped first.")
	add("")
	add("| Ability (caster) | This pull | Kills (median) | Casts here / in kills |")
	add("|---|---|---|---|")
	for _, t := range cmp.Timing {
		add("| %s | %s | %s | %d / %.0f |", t.Cast, ft(t.UsFirst), ft(t.RefFirst), t.UsCount, t.RefCount)
	}
	if len(cmp.OnlyUs) > 0 {
		add("")
		add("Only in this pull (not seen in kills): %s", strings.Join(cmp.OnlyUs, ", "))
	}
	add("")

	add("## Deaths this pull")
	add("")
	for _, d := range us.Deaths {
		kb := "unknown"
		if d.KB != nil {
			kb = *d.KB
		}
		add("- %s **%s** (%s): %s", ft(d.T), d.Name, d.Role, kb)
	}
	add("")

	if len(r.Timeline) > 0 {
		names := r.ManaOrder
		var hdr, sep []string
		for _, n := range names {
			hdr = append(hdr, first(n)+" mana")
			sep = append(sep, "---|")
		}
		head := "| Time | Boss HP (est.) | Damage to boss /s | Damage taken /s | Healing /s | " + strings.Join(hdr, " | ")
		if len(hdr) > 0 {
			head += " | Deaths |"
		} else {
			head += " | Deaths |"
		}
		add("## Timeline (15 s steps)")
		add("")
		L = append(L, head)
		L = append(L, "|---|---|---|---|---|"+strings.Join(sep, "")+"---|")
		for i, row := range r.Timeline {
			var dd []string
			for _, d := range us.Deaths {
				if row.T <= d.T && d.T < row.T+15 {
					dd = append(dd, first(d.Name))
				}
			}
			var ms []string
			for _, n := range names {
				if v := r.Mana[n][i]; v != nil {
					ms = append(ms, fmt.Sprintf("%d%%", *v))
				} else {
					ms = append(ms, "—")
				}
			}
			bp := "—"
			if row.BossPct != nil {
				bp = fmt.Sprintf("%.0f%%", *row.BossPct)
			}
			L = append(L, fmt.Sprintf("| %s | %s | %s | %s | %s | ", ft(row.T), bp, k(row.BossDPS), k(row.DTPS), k(row.HPS))+
				strings.Join(ms, " | ")+fmt.Sprintf(" | %s |", strings.Join(dd, ", ")))
		}
		add("")
	}

	add("## Composition this pull")
	add("")
	for _, rk := range analysis.RoleKeys {
		add("- **%s:** %s", strings.ToUpper(rk[:1])+rk[1:], strings.Join(us.Comp[rk], ", "))
	}
	add("")
	add("## Kills used as reference")
	add("")
	for _, ref := range cmp.Refs {
		add("- [%s](%s): %s, %s deaths, %s", ref.Guild, fl.LogURL(ref.Code, ref.FightID), ft(ref.Duration), pyInt(ref.Deaths), ref.Comp)
	}
	return strings.Join(L, "\n") + "\n"
}
