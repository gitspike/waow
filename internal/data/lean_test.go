package data

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gitspike/waow/internal/wcl"
)

func TestCastsTable(t *testing.T) {
	ab := []Ability{{1, "Hemorrhage"}, {2, "Vanish"}}
	ev := []Event{
		{Type: "cast", SourceID: 3, AbilityGameID: 1},
		{Type: "begincast", SourceID: 3, AbilityGameID: 1}, // started, not finished
		{Type: "cast", SourceID: 3, AbilityGameID: 1},
		{Type: "cast", SourceID: 4, AbilityGameID: 2}, // another raider
		{Type: "cast", SourceID: 3, AbilityGameID: 9}, // no name
	}
	es := castsTable(ev, 3, ab).Data.Entries
	if len(es) != 1 || es[0].Name != "Hemorrhage" || es[0].Total != 2 {
		t.Errorf("casts = %+v", es)
	}
}

func TestSavedKillNeedsNoNewRead(t *testing.T) {
	// The client has no keys, so any network read fails.
	c := &wcl.Client{Host: "h", CacheDir: t.TempDir()}
	path := c.CachePath(qReportMeta, map[string]any{"c": "X"})
	os.MkdirAll(filepath.Dir(path), 0o755)
	now := time.Now()
	body := fmt.Sprintf(`{"reportData":{"report":{"endTime":%d,"fights":[{"id":1,"kill":true},{"id":2,"kill":false}],
		"masterData":{"actors":[{"id":7,"name":"Ann"}]}}}}`, now.UnixMilli())
	os.WriteFile(path, []byte(body), 0o644)
	os.Chtimes(path, now.Add(-time.Hour), now.Add(-time.Hour)) // older than LiveTTL
	if f, sid, err := playerInFight(c, "X", 1, "Ann"); err != nil || f.ID != 1 || sid != 7 {
		t.Errorf("saved kill: %v %d %v", f, sid, err)
	}
}
