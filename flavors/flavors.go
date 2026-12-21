// Package flavors holds the built-in flavor packs: static facts about one WoW flavor that the
// Warcraft Logs API does not give (site host, ranking defaults, buff words, game notes).
package flavors

import "embed"

//go:embed */flavor.json */notes.md
var FS embed.FS
