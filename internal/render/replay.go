package render

import (
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/gitspike/waow/internal/analysis"
)

//go:embed replay.html
var replayPage string

// Replay gives one HTML file that plays the pull. It needs no network and no other files.
// json.Marshal escapes <, > and &, so names from the log cannot end the script element.
func Replay(r *analysis.Replay) (string, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	return strings.Replace(replayPage, "/*DATA*/", string(b), 1), nil
}
