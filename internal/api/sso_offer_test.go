package api

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/sso"
)

const ssoOfferPath = "/api/v1/account/sso/offer"

// offered is the account named in a sign-in answer's ssoOffer ("" for none).
func offered(v any) string {
	a, _ := field(field(v, "ssoOffer"), "account").(string)
	return a
}

// strangerThenPassword tries single sign-on as sub (no account linked), then
// signs in as name with a password in the same browser.
func (e *ssoEnv) strangerThenPassword(sub, name string) (*client, any) {
	e.t.Helper()
	c, loc := e.signIn(claims(sub))
	if loc != "/signin?sso=no_account" {
		e.t.Fatalf("stranger landed on %q", loc)
	}
	st, v := c.login(name, nil)
	expect(e.t, st, v, 200, "")
	return c, v
}

func (e *ssoEnv) linked(c *client) bool {
	e.t.Helper()
	st, v := c.do("GET", "/api/v1/account/sso", nil)
	expect(e.t, st, v, 200, "")
	return field(v, "linked") == true
}

// offerCookie returns the raw offer cookie of a client's browser.
func (c *client) offerCookie() *http.Cookie {
	u, _ := url.Parse(c.e.ts.URL + "/api/v1/session")
	for _, k := range c.c.Jar.Cookies(u) {
		if k.Name == ssoOfferCookie {
			return k
		}
	}
	return nil
}

func (c *client) setOfferCookie(v string) {
	u, _ := url.Parse(c.e.ts.URL + "/api/v1/session")
	c.c.Jar.SetCookies(u, []*http.Cookie{{Name: ssoOfferCookie, Value: v, Path: "/api/v1"}})
}

func TestSSOOfferLinksAfterPasswordSignIn(t *testing.T) {
	e := newSSOEnv(t)
	e.user("ann", false)
	other := e.signedIn("ann")
	c, v := e.strangerThenPassword("sub-ann", "ann")
	if offered(v) != "sub-ann" {
		t.Fatalf("offer: %v", v)
	}
	if e.linked(c) {
		t.Fatal("linked without asking")
	}
	st, v := c.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 204, "")
	if !e.linked(c) {
		t.Fatal("not linked after accepting")
	}
	if st, _ := other.do("GET", "/api/v1/me", nil); st != 401 {
		t.Fatalf("linking must sign out other sessions: %d", st)
	}
	sc, loc := e.signIn(claims("sub-ann"))
	if loc != "/" || signedInAs(t, sc) != "ann" {
		t.Fatalf("single sign-on after linking landed on %q", loc)
	}
	// Once: the offer is spent, and linked accounts are not asked again.
	st, v = c.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 409, "sso_offer_expired")
	if _, v := e.strangerThenPassword("sub-second", "ann"); offered(v) != "" {
		t.Fatalf("a linked account got an offer: %v", v)
	}
}

func TestSSOOfferDeclinedOrNeverMade(t *testing.T) {
	e := newSSOEnv(t)
	e.user("ann", false)
	// An ordinary sign-in carries no offer, and there is nothing to accept.
	c := e.client()
	st, v := c.login("ann", nil)
	expect(t, st, v, 200, "")
	if offered(v) != "" {
		t.Fatalf("offer out of nowhere: %v", v)
	}
	st, v = c.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 409, "sso_offer_expired")

	c, _ = e.strangerThenPassword("sub-ann", "ann")
	st, v = c.do("DELETE", ssoOfferPath, nil)
	expect(t, st, v, 204, "")
	st, v = c.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 409, "sso_offer_expired")
	if e.linked(c) {
		t.Fatal("linked after declining")
	}
	if _, v := c.login("ann", nil); offered(v) != "" {
		t.Fatalf("asked again after declining: %v", v)
	}
}

// The offer is only worth something to the session that signed in with it.
func TestSSOOfferIsBoundToTheSession(t *testing.T) {
	e := newSSOEnv(t)
	e.user("ann", false)
	e.user("bob", false)

	// Not yet bound (no sign-in since the attempt): an existing session cannot use it.
	stranger, _ := e.signIn(claims("sub-thief"))
	victim := e.signedIn("ann")
	victim.setOfferCookie(stranger.offerCookie().Value)
	st, v := victim.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 409, "sso_offer_expired")

	// Bound to bob's session: useless in ann's, and not bound again by her sign-in.
	bob, _ := e.strangerThenPassword("sub-thief", "bob")
	bound := bob.offerCookie().Value
	victim.setOfferCookie(bound)
	st, v = victim.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 409, "sso_offer_expired")
	fresh := e.client()
	fresh.setOfferCookie(bound)
	if _, v := fresh.login("ann", nil); offered(v) != "" {
		t.Fatalf("a bound offer moved to another sign-in: %v", v)
	}

	// Forged or damaged cookies are ignored.
	victim.setOfferCookie("nonsense")
	st, v = victim.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 409, "sso_offer_expired")
	if e.linked(victim) {
		t.Fatal("linked to the thief's identity")
	}
}

func TestSSOOfferExpiresAndLosesARace(t *testing.T) {
	e := newSSOEnv(t)
	e.user("ann", false)
	e.user("bob", false)
	// Too long before signing in.
	c, _ := e.signIn(claims("sub-1"))
	raw := c.offerCookie().Value
	e.clock.Add(ssoOfferTTL + time.Minute)
	c.setOfferCookie(raw)
	if _, v := c.login("ann", nil); offered(v) != "" {
		t.Fatalf("expired offer: %v", v)
	}
	// Too long before answering.
	c, _ = e.strangerThenPassword("sub-1", "ann")
	raw = c.offerCookie().Value
	e.clock.Add(ssoOfferTTL + time.Minute)
	c.setOfferCookie(raw)
	st, v := c.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 409, "sso_offer_expired")
	// Someone else linked the same provider user meanwhile.
	c, _ = e.strangerThenPassword("sub-1", "ann")
	b, _ := e.strangerThenPassword("sub-1", "bob")
	st, v = b.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 204, "")
	st, v = c.do("POST", ssoOfferPath, nil)
	expect(t, st, v, 409, "sso_already_linked")
}

// With a second factor on the account, the password alone brings no offer.
func TestSSOOfferOnlyAfterTheSecondFactor(t *testing.T) {
	e := newSSOEnv(t)
	e.user("ann", false)
	a := e.signedInStepUp("ann")
	_, sv := a.do("POST", "/api/v1/account/totp/setup", nil)
	secret := field(sv, "secret").(string)
	st, v := a.do("POST", "/api/v1/account/totp/confirm", map[string]string{"code": totpCode(secret, e.clock.Now())})
	expect(t, st, v, 200, "")
	e.clock.Add(time.Minute) // a new code
	c, v := e.strangerThenPassword("sub-ann", "ann")
	if field(v, "twoFactorRequired") != true || offered(v) != "" {
		t.Fatalf("first step: %v", v)
	}
	st, v = c.do("POST", "/api/v1/session", map[string]string{"login": "ann", "password": "password-ann", "totp": totpCode(secret, e.clock.Now())})
	expect(t, st, v, 200, "")
	if offered(v) != "sub-ann" {
		t.Fatalf("after the second factor: %v", v)
	}
}

func TestSSOAccountLabel(t *testing.T) {
	for want, id := range map[string]sso.Identity{
		"sam":                          {Username: " sam ", Email: "s@example.com", Subject: "1"},
		"s@example.com":                {Email: "s@example.com", Name: "Sam", Subject: "1"},
		"Sam":                          {Name: "Sam", Subject: "1"},
		"1":                            {Username: "\u202e\n", Subject: "1"},
		"annbob":                       {Username: "ann\u202e\x00bob"},
		strings.Repeat("x", 100) + "…": {Username: strings.Repeat("x", 300)},
	} {
		if got := ssoAccount(id); got != want {
			t.Errorf("%+v: %q, want %q", id, got, want)
		}
	}
}
