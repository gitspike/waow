package wcl

import "testing"

func TestPyJSON(t *testing.T) {
	cases := []struct {
		in   map[string]any
		want string
	}{
		{map[string]any{"c": "AbCdEfGh12345678", "f": []int{61}}, "{\"c\": \"AbCdEfGh12345678\", \"f\": [61]}"},
		{map[string]any{"n": "Testchar Jr", "s": "pvp", "r": "EU"}, "{\"n\": \"Testchar Jr\", \"r\": \"EU\", \"s\": \"pvp\"}"},
		{map[string]any{"e": 3012, "c": "Warrior", "s": nil, "m": "dps", "p": 1}, "{\"c\": \"Warrior\", \"e\": 3012, \"m\": \"dps\", \"p\": 1, \"s\": null}"},
		{map[string]any{"x": "Bj\u00f8rn \u2603 \U0001d11e \"q\" \\ \n\t\x01\u007f"}, "{\"x\": \"Bj\\u00f8rn \\u2603 \\ud834\\udd1e \\\"q\\\" \\\\ \\n\\t\\u0001\\u007f\"}"},
		{map[string]any{"st": 1234, "et": 5678.5, "r": true, "h": "Friendlies", "dt": "Casts"}, "{\"dt\": \"Casts\", \"et\": 5678.5, \"h\": \"Friendlies\", \"r\": true, \"st\": 1234}"},
		{map[string]any{}, "{}"},
	}
	for _, c := range cases {
		if got := PyJSON(c.in); got != c.want {
			t.Errorf("PyJSON(%v)\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

func TestCacheKey(t *testing.T) {
	c := &Client{Host: "forever.warcraftlogs.com", CacheDir: "/x"}
	want := "/x/q/forever.warcraftlogs.com/e8f29c1df6108401775064ded52d532d.json"
	if got := c.CachePath(`{worldData{zones{id name encounters{id name}}}}`, nil); got != want {
		t.Errorf("got %s want %s", got, want)
	}
}
