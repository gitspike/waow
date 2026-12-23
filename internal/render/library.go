package render

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// LibraryPage is the start page of `waow replay`: saved pulls and a box to fetch new ones.
//
//go:embed library.html
var LibraryPage string

//go:embed deaths.html
var deathsPage string

// Deaths gives the page of a death review.
func Deaths(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return strings.Replace(deathsPage, "/*DATA*/", string(b), 1), nil
}
