package data

import "encoding/json"

// ---- world and character data

type Class struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Specs []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
		Slug string `json:"slug"`
	} `json:"specs"`
}

type Encounter struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Zone struct {
	ID         int         `json:"id"`
	Name       string      `json:"name"`
	Encounters []Encounter `json:"encounters"`
}

type Character struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	ClassID int    `json:"classID"`
	Level   int    `json:"level"`
	Faction struct {
		Name string `json:"name"`
	} `json:"faction"`
	Guilds []struct {
		Name string `json:"name"`
	} `json:"guilds"`
	Server struct {
		Name   string `json:"name"`
		Slug   string `json:"slug"`
		Region struct {
			Slug string `json:"slug"`
		} `json:"region"`
	} `json:"server"`
	ClassName string `json:"className"`
}

type ReportRef struct {
	Code    string `json:"code"`
	FightID int    `json:"fightID"`
}

// EncounterRank is one ranked kill of a character (encounterRankings.ranks).
type EncounterRank struct {
	Amount      float64   `json:"amount"`
	StartTime   int64     `json:"startTime"`
	Spec        string    `json:"spec"`
	RankPercent *float64  `json:"rankPercent"`
	Duration    float64   `json:"duration"`
	Report      ReportRef `json:"report"`
}

// CharacterRanking is one entry of an encounter's characterRankings.
type CharacterRanking struct {
	Name     string    `json:"name"`
	Class    string    `json:"class"`
	Spec     string    `json:"spec"`
	Amount   float64   `json:"amount"`
	Duration float64   `json:"duration"` // ms
	Report   ReportRef `json:"report"`
}

type ZoneRankings struct {
	BestPerformanceAverage *float64 `json:"bestPerformanceAverage"`
	Rankings               []struct {
		Encounter struct {
			Name string `json:"name"`
		} `json:"encounter"`
		TotalKills    int      `json:"totalKills"`
		RankPercent   *float64 `json:"rankPercent"`
		MedianPercent *float64 `json:"medianPercent"`
		BestAmount    float64  `json:"bestAmount"`
		Spec          string   `json:"spec"`
	} `json:"rankings"`
}

// FightRanking is one entry of an encounter's fightRankings (a whole raid's kill).
type FightRanking struct {
	Report   ReportRef `json:"report"`
	Duration float64   `json:"duration"` // ms
	Deaths   *int      `json:"deaths"`
	Guild    *struct {
		Name string `json:"name"`
	} `json:"guild"`
	Tanks   *int `json:"tanks"`
	Healers *int `json:"healers"`
	Melee   *int `json:"melee"`
	Ranged  *int `json:"ranged"`
}

// ---- reports

type Fight struct {
	ID              int      `json:"id"`
	Name            string   `json:"name"`
	Kill            *bool    `json:"kill"`
	StartTime       int64    `json:"startTime"`
	EndTime         int64    `json:"endTime"`
	EncounterID     int      `json:"encounterID"`
	Size            *int     `json:"size"`
	BossPercentage  *float64 `json:"bossPercentage"`
	FightPercentage *float64 `json:"fightPercentage"`
}

func (f Fight) Killed() bool     { return f.Kill != nil && *f.Kill }
func (f Fight) Seconds() float64 { return float64(f.EndTime-f.StartTime) / 1000 }

type Actor struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	SubType  string `json:"subType"`
	PetOwner *int   `json:"petOwner"`
	Server   string `json:"server"`
}

type Ability struct {
	GameID int    `json:"gameID"`
	Name   string `json:"name"`
}

type MasterData struct {
	Abilities []Ability `json:"abilities"`
	Actors    []Actor   `json:"actors"`
}

type ReportMeta struct {
	Title      string     `json:"title"`
	StartTime  int64      `json:"startTime"`
	EndTime    int64      `json:"endTime"`
	Fights     []Fight    `json:"fights"`
	MasterData MasterData `json:"masterData"`
}

// Flex is a JSON field that is a string in some tables and a number in others
// (player rows: "Warrior"; ability rows: a spell school number).
type Flex string

func (f *Flex) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = Flex(s)
		return nil
	}
	*f = Flex(b)
	return nil
}

// Entry is one row of a Warcraft Logs table. Different tables fill different fields.
type Entry struct {
	Name         string   `json:"name"`
	ID           int      `json:"id"`
	Type         Flex     `json:"type"`
	Total        float64  `json:"total"`
	ActiveTime   float64  `json:"activeTime"`
	ItemLevel    *float64 `json:"itemLevel"`
	HitCount     float64  `json:"hitCount"`
	CritHitCount float64  `json:"critHitCount"`
	Overheal     float64  `json:"overheal"`
	Abilities    []Entry  `json:"abilities"`
	Timestamp    int64    `json:"timestamp"`
	KillingBlow  *struct {
		Name string `json:"name"`
	} `json:"killingBlow"`
}

type Aura struct {
	Name        string  `json:"name"`
	TotalUptime float64 `json:"totalUptime"`
}

type PlayerDetail struct {
	Name  string `json:"name"`
	ID    int    `json:"id"`
	Type  string `json:"type"`
	Specs []struct {
		Spec  string `json:"spec"`
		Count int    `json:"count"`
	} `json:"specs"`
}

type Table struct {
	Data struct {
		Entries       []Entry                   `json:"entries"`
		Auras         []Aura                    `json:"auras"`
		TotalTime     float64                   `json:"totalTime"`
		PlayerDetails map[string][]PlayerDetail `json:"playerDetails"`
	} `json:"data"`
}

type Resource struct {
	Amount float64 `json:"amount"`
	Max    float64 `json:"max"`
}

type Event struct {
	Timestamp      int64      `json:"timestamp"`
	Type           string     `json:"type"`
	SourceID       int        `json:"sourceID"`
	TargetID       int        `json:"targetID"`
	AbilityGameID  int        `json:"abilityGameID"`
	Amount         float64    `json:"amount"`
	Absorbed       float64    `json:"absorbed"`
	ClassResources []Resource `json:"classResources"`
}

type eventsPage struct {
	Data              []Event `json:"data"`
	NextPageTimestamp *int64  `json:"nextPageTimestamp"`
}

// PlayerFightTables are the tables for one player in one fight.
type PlayerFightTables struct {
	All        Table      `json:"all"`
	Mine       Table      `json:"mine"`
	Casts      Table      `json:"casts"`
	Buffs      Table      `json:"buffs"`
	Taken      Table      `json:"taken"`
	Deaths     Table      `json:"deaths"`
	MasterData MasterData `json:"masterData"`
}

// PlayerFight is everything needed to profile one player in one fight.
type PlayerFight struct {
	Code       string
	Fight      Fight
	Name       string
	SourceID   int
	Metric     string
	Tables     PlayerFightTables
	CastEvents []Event
	// Partial: damage taken and deaths were not read (see GetRefFight).
	Partial bool
}

type PullTables struct {
	PD         Table      `json:"pd"`
	Deaths     Table      `json:"deaths"`
	Done       Table      `json:"done"`
	Taken      Table      `json:"taken"`
	Heal       Table      `json:"heal"`
	EnemyTaken Table      `json:"enemyTaken"`
	MasterData MasterData `json:"masterData"`
}

// ManaPoint is a healer's mana at one moment: seconds into the pull, percent of max.
type ManaPoint struct {
	T   float64
	Pct int
}

// Pull is the raw data of one boss pull.
type Pull struct {
	Code       string
	Fight      Fight
	T          PullTables
	EnemyCasts []Event
	TakenEv    []Event
	HealEv     []Event
	DoneEv     []Event
	Mana       map[string][]ManaPoint
	ManaOrder  []string
}

type LightPull struct {
	Deaths Table `json:"deaths"`
	Done   Table `json:"done"`
}

type Points struct {
	LimitPerHour        float64 `json:"limitPerHour"`
	PointsSpentThisHour float64 `json:"pointsSpentThisHour"`
	PointsResetIn       float64 `json:"pointsResetIn"`
}
