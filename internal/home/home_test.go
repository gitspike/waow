package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitLayout(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "h")
	h, made, err := Init(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{h.EnvFile, h.ProfileFile, h.Cache, h.Reports} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("missing %s", p)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "notes")); err == nil {
		t.Error("init must not create notes/: the layout is up to the user")
	}
	if st, _ := os.Stat(h.EnvFile); st.Mode().Perm() != 0o600 {
		t.Errorf(".env mode = %v", st.Mode().Perm())
	}
	if len(made) != 2 {
		t.Errorf("made = %v", made)
	}
	for _, w := range []string{".env", "cache/", "reports/", "scratch/"} {
		if !strings.Contains(gitignore, w) {
			t.Errorf("gitignore lacks %s", w)
		}
	}
}
