package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestFromBuildInfo(t *testing.T) {
	// go install github.com/x/waow/cmd/waow@main
	in := fromBuildInfo(&debug.BuildInfo{Main: debug.Module{Path: "github.com/x/waow", Version: "v0.0.0-20261221162720-5862ebaa22bb"}}, "dev")
	if in.Commit != "5862ebaa22bb" || in.Repo() != "x/waow" {
		t.Errorf("pseudo-version: %+v repo %s", in, in.Repo())
	}
	if s := in.String(); s != "v0.0.0-20261221162720-5862ebaa22bb, commit 5862eba" {
		t.Errorf("String = %s", s)
	}
	// go build in a clone
	in = fromBuildInfo(&debug.BuildInfo{Main: debug.Module{Path: "github.com/x/waow", Version: "(devel)"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abcdef1234567890"}, {Key: "vcs.modified", Value: "true"}}}, "dev")
	if in.Version != "" || in.Commit != "abcdef1234567890" || !in.Dirty {
		t.Errorf("clone build: %+v", in)
	}
	if s := in.String(); s != "commit abcdef1 with uncommitted changes" {
		t.Errorf("String = %s", s)
	}
	// tagged release: no commit in the version
	if c := pseudoCommit("v1.2.3"); c != "" {
		t.Errorf("tag gave commit %q", c)
	}
	// module not on GitHub
	if r := (Info{Module: "example.com/waow"}).Repo(); r != "" {
		t.Errorf("Repo = %q", r)
	}
}
