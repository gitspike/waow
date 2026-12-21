package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitspike/waow/internal/home"
)

func TestWriteReportOut(t *testing.T) {
	tmp := t.TempDir()
	e := &Env{Home: home.New(filepath.Join(tmp, "home"))}
	p, err := e.writeReport("x_boss", "a")
	if err != nil || filepath.Dir(p) != e.Home.Reports || !strings.HasSuffix(p, "_x_boss.md") {
		t.Errorf("default: %s %v", p, err)
	}
	e.Out = filepath.Join(tmp, "scratch", "thread")
	if p, _ = e.writeReport("x_boss", "b"); filepath.Dir(p) != e.Out {
		t.Errorf("folder out: %s", p)
	}
	e.Out = filepath.Join(tmp, "scratch", "pull-43.md")
	if p, _ = e.writeReport("x_boss", "c"); p != e.Out {
		t.Errorf("file out: %s", p)
	}
	if b, _ := os.ReadFile(e.Out); string(b) != "c" {
		t.Errorf("file content %q", b)
	}
	e.multi = true
	if p, _ = e.writeReport("y_boss", "d"); filepath.Dir(p) != filepath.Dir(e.Out) || p == e.Out {
		t.Errorf("multi with .md out must use its folder: %s", p)
	}
}
