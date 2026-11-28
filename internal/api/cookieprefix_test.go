package api

import (
	"net/http"
	"strings"
	"testing"
)

// https at the root path: __Host- cookies (BB-03); a sub-path or plain http
// keeps the plain names; a browser's old plain cookies are expired.
func TestCookieNamesUseHostPrefixWhenPossible(t *testing.T) {
	setCookies := func(e *env, path string, old bool) map[string]*http.Cookie {
		req, _ := http.NewRequest("GET", e.ts.URL+path, nil)
		if old {
			req.AddCookie(&http.Cookie{Name: csrfCookieBase, Value: strings.Repeat("a", 40)})
			req.AddCookie(&http.Cookie{Name: sessionCookieBase, Value: "stale"})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		out := map[string]*http.Cookie{}
		for _, c := range resp.Cookies() {
			out[c.Name] = c
		}
		return out
	}

	e := newEnv(t, func(o *Options) { o.BaseURL = "https://gunkly.example" })
	cs := setCookies(e, "/api/v1/session", true)
	c := cs["__Host-gunkly_csrf"]
	if c == nil || !c.Secure || c.Path != "/" || c.Domain != "" {
		t.Fatalf("https root: %v", cs)
	}
	for _, n := range []string{csrfCookieBase, sessionCookieBase} { // old ones expired
		if o := cs[n]; o == nil || o.MaxAge >= 0 {
			t.Fatalf("old %s not cleared: %v", n, cs)
		}
	}

	sub := newEnv(t, func(o *Options) { o.BaseURL = "https://gunkly.example/chores" })
	if cs := setCookies(sub, "/chores/api/v1/session", false); cs[csrfCookieBase] == nil || cs["__Host-gunkly_csrf"] != nil {
		t.Fatalf("sub-path: %v", cs)
	}
	plain := newEnv(t)
	if cs := setCookies(plain, "/api/v1/session", false); cs[csrfCookieBase] == nil || cs["__Host-gunkly_csrf"] != nil {
		t.Fatalf("plain http: %v", cs)
	}
}
