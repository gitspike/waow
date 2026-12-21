package flavor

import "testing"

func TestBuiltinsAndLink(t *testing.T) {
	all, err := All("")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"retail", "classic", "fresh", "sod", "forever"} {
		f, err := Get(all, k)
		if err != nil {
			t.Fatalf("missing flavor %s", k)
		}
		if f.Host == "" || f.Notes == "" {
			t.Errorf("flavor %s: empty host or notes", k)
		}
	}
	if f := FromLink(all, "https://sod.warcraftlogs.com/reports/abcdABCD12345678?fight=3"); f == nil || f.Key != "sod" {
		t.Errorf("FromLink sod = %v", f)
	}
	if f := FromLink(all, "abcdABCD12345678"); f != nil {
		t.Errorf("a bare code has no flavor, got %v", f.Key)
	}
	f, _ := Get(all, "forever")
	if got := f.LogURL("abc", 4); got != "https://forever.warcraftlogs.com/reports/abc#fight=4" {
		t.Errorf("LogURL = %s", got)
	}
}
