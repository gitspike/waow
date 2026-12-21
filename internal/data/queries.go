// Copied byte for byte from the Python tool (wow-forever-analyzer/wowa/*.py) by a script.
//
// The query strings must stay byte for byte the same as in Python: the cache key is a hash of the
// query text, so the same strings let the Go tool read the cache the Python tool wrote.
// Do not reformat them. A changed query is fine; it only means a new cache entry.

package data

const (
	qDeepPull = `query($c:String!,$f:[Int]){reportData{report(code:$c){
      pd: playerDetails(fightIDs:$f)
      deaths: table(dataType:Deaths, fightIDs:$f)
      done: table(dataType:DamageDone, fightIDs:$f)
      taken: table(dataType:DamageTaken, fightIDs:$f)
      heal: table(dataType:Healing, fightIDs:$f)
      enemyTaken: table(dataType:DamageTaken, fightIDs:$f, hostilityType:Enemies)
      masterData{abilities{gameID name} actors{id name type subType petOwner}}
    }}}`
	qEncounterRankings = `query($id:Int!,$e:Int!,$m:CharacterRankingMetricType){characterData{character(id:$id){encounterRankings(encounterID:$e,metric:$m)}}}`
	qEvents            = `query($c:String!,$f:[Int],$dt:EventDataType,$h:HostilityType,$s:Int,$st:Float,$et:Float,$r:Boolean){
      reportData{report(code:$c){events(fightIDs:$f,dataType:$dt,hostilityType:$h,sourceID:$s,startTime:$st,
      endTime:$et,includeResources:$r,limit:10000){data nextPageTimestamp}}}}`
	qFightRankings = `query($e:Int!,$m:FightRankingMetricType,$p:Int){worldData{encounter(id:$e){fightRankings(metric:$m,page:$p)}}}`
	qFindCharacter = `query($n:String!,$s:String!,$r:String!){characterData{character(name:$n,serverSlug:$s,serverRegion:$r){
      id name classID level faction{name} guilds{name} server{name slug region{slug}}}}}`
	qGameClasses = `{gameData{classes{id name slug specs{id name slug}}}}`
	qLightPull   = `query($c:String!,$f:[Int]){reportData{report(code:$c){
      deaths: table(dataType:Deaths, fightIDs:$f)
      done: table(dataType:DamageDone, fightIDs:$f)
    }}}`
	qPlayerCastEvents = `query($c:String!,$f:[Int],$s:Int,$st:Float,$et:Float){reportData{report(code:$c){
      events(fightIDs:$f,dataType:Casts,sourceID:$s,startTime:$st,endTime:$et,limit:5000){data nextPageTimestamp}}}}`
	qPoints     = `{rateLimitData{limitPerHour pointsSpentThisHour pointsResetIn}}`
	qReportMeta = `query($c:String!){reportData{report(code:$c){title startTime endTime
      fights{id name kill startTime endTime encounterID size bossPercentage fightPercentage}
      masterData{actors(type:"Player"){id name subType server}}}}}`
	qTopRankings = `query($e:Int!,$c:String,$s:String,$m:CharacterRankingMetricType,$p:Int){worldData{encounter(id:$e){
      characterRankings(className:$c,specName:$s,metric:$m,page:$p)}}}`
	qZoneRankings = `query($id:Int!,$z:Int!,$m:CharacterPageRankingMetricType){characterData{character(id:$id){zoneRankings(zoneID:$z,metric:$m)}}}`
	qZones        = `{worldData{zones{id name encounters{id name}}}}`
)

// qPlayerFight returns the player-fight query for "DamageDone" or "Healing" (an f-string in Python).
func qPlayerFight(outType string) string {
	return `query($c:String!,$f:[Int],$s:Int){reportData{report(code:$c){
      all: table(dataType:` + outType + `, fightIDs:$f)
      mine: table(dataType:` + outType + `, fightIDs:$f, sourceID:$s)
      casts: table(dataType:Casts, fightIDs:$f, sourceID:$s)
      buffs: table(dataType:Buffs, fightIDs:$f, sourceID:$s)
      taken: table(dataType:DamageTaken, fightIDs:$f, sourceID:$s)
      deaths: table(dataType:Deaths, fightIDs:$f)
      masterData{abilities{gameID name}}
    }}}`
}
