package schedule

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// The cases in testdata/next.json are also run against the web editor's copy
// of this logic (web/scripts/rule-check.mjs), so its preview stays truthful.
func TestNextSharedCases(t *testing.T) {
	b, err := os.ReadFile("testdata/next.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Rule, Start, After, Next string }
	if err := json.Unmarshal(b, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("cases: %d, %v", len(cases), err)
	}
	for _, c := range cases {
		var r Rule
		var iv Interval
		var unit string
		if n, _ := fmt.Sscanf(c.Rule, "every %d %s", &iv.Every, &unit); n == 2 {
			iv.Unit = map[string]Unit{"day": Days, "week": Weeks, "month": Months}[unit]
			r = iv
		} else if r, err = ParseRRule(c.Rule); err != nil {
			t.Fatalf("%s: %v", c.Rule, err)
		}
		start, err1 := ParseDate(c.Start)
		after, err2 := ParseDate(c.After)
		if err1 != nil || err2 != nil {
			t.Fatalf("%+v: bad date", c)
		}
		got := ""
		if d, ok := r.Next(start, after); ok {
			got = d.String()
		}
		if got != c.Next {
			t.Errorf("%s from %s after %s: got %q, want %q", c.Rule, c.Start, c.After, got, c.Next)
		}
	}
}
