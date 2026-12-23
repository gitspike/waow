package wcl

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestImage(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path == "/bosses/1-icon.jpg" {
			_, _ = w.Write([]byte{0xff, 0xd8, 0xff, 1})
			return
		}
		_, _ = w.Write([]byte("<html>")) // a page, not an image
	}))
	defer srv.Close()
	old := ImageHost
	ImageHost = srv.URL + "/"
	defer func() { ImageHost = old }()
	dir := t.TempDir()
	for i := 0; i < 2; i++ {
		if b, err := Image(dir, "bosses/1-icon.jpg"); err != nil || len(b) != 4 {
			t.Fatalf("%v %v", b, err)
		}
	}
	if calls != 1 {
		t.Errorf("%d calls, want 1: the second comes from the cache", calls)
	}
	if _, err := Image(dir, "abilities/a.jpg"); err == nil {
		t.Error("a page is not an image")
	}
	for _, bad := range []string{"../x.jpg", "abilities/../../x.jpg", "abilities/a.png", "abilities/a.jpg?x", "http://x/a.jpg"} {
		if _, err := Image(dir, bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if calls != 2 {
		t.Errorf("a bad path must not reach the network: %d calls", calls)
	}
}
