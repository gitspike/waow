package data

import (
	"encoding/json"

	"github.com/gitspike/waow/internal/wcl"
)

// ReplayEvent is an event with the fields a fight replay needs. With includeResources, x, y,
// facing and hit points describe one unit: the source (ResourceActor 1) or the target (2).
// Hit points are the value after the event. Amount leaves out what was absorbed and overkill.
type ReplayEvent struct {
	Timestamp      int64   `json:"timestamp"`
	Type           string  `json:"type"`
	SourceID       int     `json:"sourceID"`
	SourceInstance int     `json:"sourceInstance"`
	TargetID       int     `json:"targetID"`
	TargetInstance int     `json:"targetInstance"`
	AbilityGameID  int     `json:"abilityGameID"`
	ExtraAbility   int     `json:"extraAbilityGameID"` // the spell that was interrupted or dispelled
	KillingAbility int     `json:"killingAbilityGameID"`
	KillerID       int     `json:"killerID"`
	KillerInstance int     `json:"killerInstance"`
	Feign          bool    `json:"feign"`
	Melee          bool    `json:"melee"`
	HitType        int     `json:"hitType"`
	Amount         float64 `json:"amount"`
	Absorbed       float64 `json:"absorbed"`
	Overkill       float64 `json:"overkill"`
	Overheal       float64 `json:"overheal"`
	ResourceActor  int     `json:"resourceActor"`
	X              *int    `json:"x"`
	Y              *int    `json:"y"`
	Facing         *int    `json:"facing"`
	HitPoints      float64 `json:"hitPoints"`
	MaxHitPoints   float64 `json:"maxHitPoints"`
	Tick           bool    `json:"tick"`
	AoE            bool    `json:"isAoE"`
	Stack          int     `json:"stack"`
	Blocked        float64 `json:"blocked"`
	Unmitigated    float64 `json:"unmitigatedAmount"`
	SourceMarker   int     `json:"sourceMarker"`
	TargetMarker   int     `json:"targetMarker"`
	Power          []struct {
		Amount float64 `json:"amount"`
		Max    float64 `json:"max"`
		Type   int     `json:"type"` // 0 is mana
	} `json:"classResources"`
	Mana, MaxMana int `json:"-"` // from Power, of the same unit as the hit points
}

// ReplayInfo has the roles of the players, and the units and spells of the report.
type ReplayInfo struct {
	PD         Table `json:"pd"`
	MasterData struct {
		Abilities []ReplayAbility `json:"abilities"`
		Actors    []Actor         `json:"actors"`
	} `json:"masterData"`
}

type ReplayAbility struct {
	GameID int    `json:"gameID"`
	Name   string `json:"name"`
	School Flex   `json:"type"` // spell school bits: 1 physical, 2 holy, 4 fire, ...
}

const qReplayInfo = `query($c:String!,$f:[Int]){reportData{report(code:$c){
      pd: playerDetails(fightIDs:$f)
      masterData{abilities{gameID name type} actors{id name type subType petOwner}}}}}`

// RawReplay is a pull exactly as the API gave it: the "data" field of each answer.
type RawReplay struct {
	Meta  ReplayMeta
	Info  json.RawMessage   // answer to qReplayInfo
	Pages []json.RawMessage // answers to qEvents, in order
}

type rawEventsPage struct {
	ReportData struct {
		Report struct {
			Events struct {
				Data              []ReplayEvent `json:"data"`
				NextPageTimestamp *int64        `json:"nextPageTimestamp"`
			} `json:"events"`
		} `json:"report"`
	} `json:"reportData"`
}

// FetchRawReplay reads every event of a pull with positions, and the names. Type "All" gives
// the events of both sides, whatever the hostility. The answers do not go to the API cache:
// SaveRawReplay keeps them, compressed.
func FetchRawReplay(c *wcl.Client, m ReplayMeta) (*RawReplay, error) {
	o := &wcl.Opts{TTL: wcl.Forever, Refresh: true, NoStore: true}
	raw := &RawReplay{Meta: m}
	var err error
	if raw.Info, err = c.Query(qReplayInfo, map[string]any{"c": m.Code, "f": []int{m.Fight.ID}}, o); err != nil {
		return nil, err
	}
	for cur := &m.Fight.StartTime; cur != nil; {
		b, err := c.Query(qEvents, map[string]any{"c": m.Code, "f": []int{m.Fight.ID}, "dt": "All", "h": "Friendlies", "s": nil,
			"st": *cur, "et": m.Fight.EndTime, "r": true}, o)
		if err != nil {
			return nil, err
		}
		var p struct {
			ReportData struct {
				Report struct {
					Events struct {
						NextPageTimestamp *int64 `json:"nextPageTimestamp"`
					} `json:"events"`
				} `json:"report"`
			} `json:"reportData"`
		}
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		raw.Pages = append(raw.Pages, b)
		cur = p.ReportData.Report.Events.NextPageTimestamp
	}
	return raw, nil
}

// Parse makes the efficient form. It is the only way from API data to a ReplayFile, so a file
// made again from the archive is the same as one from a new fetch.
func (r *RawReplay) Parse() (*ReplayFile, error) {
	out := &ReplayFile{Meta: r.Meta}
	var info struct {
		ReportData struct {
			Report ReplayInfo `json:"report"`
		} `json:"reportData"`
	}
	if err := json.Unmarshal(r.Info, &info); err != nil {
		return nil, err
	}
	out.Info = info.ReportData.Report
	for _, b := range r.Pages {
		var p rawEventsPage
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		out.Events = append(out.Events, p.ReportData.Report.Events.Data...)
	}
	for i := range out.Events {
		e := &out.Events[i]
		for _, r := range e.Power {
			if r.Type == 0 {
				e.Mana, e.MaxMana = int(r.Amount), int(r.Max)
			}
		}
		e.Power = nil
	}
	return out, nil
}

// EnemyIcons gives the icon that Warcraft Logs shows for each NPC of a report, by name.
func EnemyIcons(c *wcl.Client, code string) (map[string]string, error) {
	var r struct {
		ReportData struct {
			Report struct {
				MasterData struct {
					Actors []struct {
						Name string `json:"name"`
						Icon string `json:"icon"`
					} `json:"actors"`
				} `json:"masterData"`
			} `json:"report"`
		} `json:"reportData"`
	}
	// a report that is still being uploaded can get new enemies, so not forever
	err := c.Into(`query($c:String!){reportData{report(code:$c){masterData{actors(type:"NPC"){name icon}}}}}`, map[string]any{"c": code}, ttl(30*wcl.Day), &r)
	out := map[string]string{}
	for _, a := range r.ReportData.Report.MasterData.Actors {
		out[a.Name] = a.Icon
	}
	return out, err
}

// ReportGuild gives the guild of a report, or "" for a report in a personal log.
func ReportGuild(c *wcl.Client, code string) (string, error) {
	var r struct {
		ReportData struct {
			Report struct {
				Guild *struct {
					Name string `json:"name"`
				} `json:"guild"`
			} `json:"report"`
		} `json:"reportData"`
	}
	err := c.Into(`query($c:String!){reportData{report(code:$c){guild{name}}}}`, map[string]any{"c": code}, ttl(30*wcl.Day), &r)
	if g := r.ReportData.Report.Guild; g != nil {
		return g.Name, err
	}
	return "", err
}
