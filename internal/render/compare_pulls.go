package render

import (
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/gitspike/waow/internal/analysis"
)

//go:embed compare.html
var comparePage string

//go:embed versus.html
var versusPage string

// ComparePulls gives one HTML file with two replays that play together. Like Replay, it needs no
// network and no other files.
func ComparePulls(r [2]*analysis.Replay, s [2]analysis.PullSummary) (string, error) {
	var d struct {
		Pulls [2]analysis.PullSummary `json:"pulls"`
		Pages [2]string               `json:"pages"`
	}
	d.Pulls = s
	for i := range r {
		c := *r[i]
		c.Embed = true
		p, err := Replay(&c)
		if err != nil {
			return "", err
		}
		d.Pages[i] = p
	}
	return fill(comparePage, d)
}

// Versus gives the page that picks the pull to compare with.
func Versus(v any) (string, error) { return fill(versusPage, v) }

func fill(page string, v any) (string, error) {
	b, err := json.Marshal(v) // escapes < and >, so a name cannot end the script element
	if err != nil {
		return "", err
	}
	return strings.Replace(page, "/*DATA*/", string(b), 1), nil
}
