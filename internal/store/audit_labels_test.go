package store

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

// Every audit event has a label in the web app's languages, so an activity
// log never shows a raw event name such as "signup".
func TestAuditEventsHaveLabels(t *testing.T) {
	src, err := os.ReadFile("audit.go")
	if err != nil {
		t.Fatal(err)
	}
	events := regexp.MustCompile(`(?m)^\s+Audit\w+\s+= "([a-z_]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(events) < 40 {
		t.Fatalf("found only %d audit events in audit.go", len(events))
	}
	for _, lang := range []string{"en", "nl", "de", "fr", "es"} {
		raw, err := os.ReadFile("../../web/src/lib/i18n/" + lang + "/account.json")
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]any
		if err := json.Unmarshal(raw, &keys); err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if _, ok := keys["audit."+e[1]]; !ok {
				t.Errorf("%s: no label audit.%s", lang, e[1])
			}
		}
	}
}
