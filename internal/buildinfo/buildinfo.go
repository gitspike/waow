// Package buildinfo tells which version of waow is running and whether a newer one is on GitHub.
//
// The version comes from what Go records in every binary: the module version for
// `go install <module>/cmd/waow@<version>`, and the git commit for a build in a clone.
package buildinfo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

// Info is the version of this binary.
type Info struct {
	Module  string // for example github.com/gitspike/waow
	Version string // module version, or "" for a build in a clone
	Commit  string // full commit hash, or "" when unknown
	Dirty   bool   // built from a clone with uncommitted changes
	Time    string // commit time (RFC 3339), when known
}

// Read returns the version of this binary. ldflagsVersion is the value set with
// -ldflags "-X main.version=..." ("dev" when not set).
func Read(ldflagsVersion string) Info {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return Info{Version: ldflagsVersion}
	}
	return fromBuildInfo(bi, ldflagsVersion)
}

func fromBuildInfo(bi *debug.BuildInfo, ldflagsVersion string) Info {
	in := Info{Module: bi.Main.Path}
	if v := bi.Main.Version; v != "" && v != "(devel)" {
		in.Version = v
		in.Commit = pseudoCommit(v)
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			in.Commit = s.Value
		case "vcs.modified":
			in.Dirty = s.Value == "true"
		case "vcs.time":
			in.Time = s.Value
		}
	}
	if in.Commit == "" && ldflagsVersion != "" && ldflagsVersion != "dev" {
		in.Commit = ldflagsVersion
	}
	return in
}

// pseudoCommit gets the commit prefix from a pseudo-version such as
// v0.0.0-20261221162720-5862ebaa22bb. Tagged versions (v1.2.3) have none.
func pseudoCommit(v string) string {
	v = strings.TrimSuffix(v, "+incompatible")
	i := strings.LastIndex(v, "-")
	if i < 0 {
		return ""
	}
	c := v[i+1:]
	if len(c) != 12 {
		return ""
	}
	for _, r := range c {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return ""
		}
	}
	return c
}

func short(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

// String is the human-readable version line.
func (in Info) String() string {
	var parts []string
	if in.Version != "" {
		parts = append(parts, in.Version)
	}
	if in.Commit != "" {
		c := "commit " + short(in.Commit)
		if in.Dirty {
			c += " with uncommitted changes"
		}
		parts = append(parts, c)
	}
	if len(parts) == 0 {
		return "dev (unknown commit)"
	}
	return strings.Join(parts, ", ")
}

// Repo is the GitHub owner/name of the module, or "" when the module is not on GitHub.
func (in Info) Repo() string {
	p := strings.TrimPrefix(in.Module, "github.com/")
	if p == in.Module || strings.Count(p, "/") < 1 {
		return ""
	}
	parts := strings.SplitN(p, "/", 3)
	return parts[0] + "/" + parts[1]
}

// Status is how this binary relates to the newest commit on GitHub.
type Status struct {
	State  string // "current", "behind", "ahead", "diverged", "not-on-github", "unknown"
	Behind int    // commits on GitHub that this build lacks
	Latest string // newest commit on the branch (short)
	Detail string // reason when State is "unknown"
}

// Check asks GitHub's compare API how this build relates to the branch. It sends only the
// commit hash to api.github.com; there is no other network use.
func Check(ctx context.Context, in Info, branch string) Status {
	repo := in.Repo()
	if repo == "" || in.Commit == "" {
		return Status{State: "unknown", Detail: "this build does not know its commit or GitHub repo"}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	url := fmt.Sprintf("https://api.github.com/repos/%s/compare/%s...%s", repo, in.Commit, branch)
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Status{State: "unknown", Detail: "GitHub not reachable"}
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return Status{State: "not-on-github"}
	}
	if resp.StatusCode != 200 {
		return Status{State: "unknown", Detail: fmt.Sprintf("GitHub answered HTTP %d", resp.StatusCode)}
	}
	var c struct {
		Status   string `json:"status"` // identical, behind, ahead, diverged (branch relative to base)
		AheadBy  int    `json:"ahead_by"`
		BehindBy int    `json:"behind_by"`
		Commits  []struct {
			SHA string `json:"sha"`
		} `json:"commits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		return Status{State: "unknown", Detail: "could not read GitHub's answer"}
	}
	st := Status{Behind: c.AheadBy}
	if n := len(c.Commits); n > 0 {
		st.Latest = short(c.Commits[n-1].SHA)
	}
	// The compare is base=this build, head=branch: "ahead" means the branch has newer commits.
	switch c.Status {
	case "identical":
		st.State = "current"
	case "ahead":
		st.State = "behind"
	case "behind":
		st.State = "ahead"
	default:
		st.State = "diverged"
	}
	return st
}

// Message is a short human-readable line for a Status.
func (s Status) Message(in Info, branch string) string {
	install := fmt.Sprintf("go install %s/cmd/waow@%s", in.Module, branch)
	switch s.State {
	case "current":
		if in.Dirty {
			return fmt.Sprintf("Same commit as GitHub %s, plus uncommitted local changes.", branch)
		}
		return fmt.Sprintf("Up to date with GitHub %s.", branch)
	case "behind":
		return fmt.Sprintf("A newer version is on GitHub %s (%d new commit(s), latest %s). Update: %s", branch, s.Behind, s.Latest, install)
	case "ahead":
		return fmt.Sprintf("This build is newer than GitHub %s (not pushed yet).", branch)
	case "diverged":
		return fmt.Sprintf("This build and GitHub %s have different commits. Update: %s", branch, install)
	case "not-on-github":
		return fmt.Sprintf("This build's commit is not on GitHub (local or unpushed work). Published version: %s", install)
	default:
		return "Could not check for updates: " + s.Detail + "."
	}
}
