package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/ids"
	"github.com/NexusBetweenVoids/gunkly/internal/sso"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// onlyEnv is an SSO env with a linked, stepped-up admin "root" and SSO-only on.
func onlyEnv(t *testing.T, mutate ...func(*Options)) (*ssoEnv, *client) {
	t.Helper()
	e := newSSOEnv(t, mutate...)
	e.user("root", true)
	root := e.signedInStepUp("root")
	e.link(root, "sub-root")
	e.setOnly(root, true, 200, "")
	return e, root
}

func (e *ssoEnv) setOnly(c *client, on bool, want int, wantCode string) any {
	e.t.Helper()
	st, v := c.do("PATCH", "/api/v1/admin/settings", map[string]any{"ssoOnly": on})
	expect(e.t, st, v, want, wantCode)
	return v
}

func (e *ssoEnv) instance() any {
	e.t.Helper()
	st, v := e.client().do("GET", "/api/v1/instance", nil)
	expect(e.t, st, v, 200, "")
	return v
}

// Every public route that could let someone in without the provider must carry
// the policy. A new public route fails here until someone decides.
func TestSSOOnlyPolicyCoversEveryPublicRoute(t *testing.T) {
	e := newEnv(t, withMetrics)
	open := []string{ // public, and no way to a session without the provider
		"GET /api/v1/setup", "POST /api/v1/setup", // only while there is no account at all
		"GET /api/v1/session", "GET /api/v1/auth/oidc/start", "GET /api/v1/auth/oidc/callback", "GET /api/v1/sso/logo", "GET /api/v1/instance",
		"POST /api/v1/account/email/verify", "POST /api/v1/account/email/verify/preview", // sign in only while open (canSignInByVerify)
		"GET /api/v1/invites/{token}",
	}
	for _, r := range e.srv.routes {
		if r.policy.auth != authPublic || !strings.Contains(r.pattern, "/api/v1/") {
			continue
		}
		if r.policy.localLogin == slices.Contains(open, r.pattern) {
			t.Errorf("%s: closedBySSO is %v; decide whether it can let someone in without single sign-on", r.pattern, r.policy.localLogin)
		}
	}
}

func TestSSOOnlyClosesEveryOtherDoor(t *testing.T) {
	e, root := onlyEnv(t)
	e.user("ann", false)
	for _, r := range []string{"POST /api/v1/session", "POST /api/v1/session/passkey/login/options", "POST /api/v1/session/passkey/login",
		"POST /api/v1/session/passkey/options", "GET /api/v1/signup/challenge", "POST /api/v1/signup", "POST /api/v1/password-reset/request",
		"POST /api/v1/password-reset/confirm", "POST /api/v1/invites/abc/register"} {
		method, path, _ := strings.Cut(r, " ")
		st, v := e.client().do(method, path, map[string]string{"login": "ann", "password": "password-ann"})
		expect(t, st, v, 403, "sso_only")
	}
	if v := field(e.instance(), "sso"); field(v, "only") != true {
		t.Fatalf("instance: %v", v)
	}
	// The provider still signs in; sessions and confirming with the password keep working.
	if c, loc := e.signIn(claims("sub-root")); loc != "/" || signedInAs(t, c) != "root" {
		t.Fatalf("single sign-on: %q", loc)
	}
	e.stepUp(root, "root")
	// It cannot be unlinked: it is the only way in.
	st, v := root.do("DELETE", "/api/v1/account/sso", nil)
	expect(t, st, v, 409, "sso_only_unlink")
	// A stranger is not told to sign in with a password.
	if _, loc := e.signIn(claims("stranger")); loc != "/signin?sso=no_account_only" {
		t.Fatalf("stranger: %q", loc)
	}
	// Off again: the password works.
	e.setOnly(root, false, 200, "")
	if st, v := e.client().login("ann", nil); st != 200 {
		t.Fatalf("after switching off: %d %v", st, v)
	}
}

func TestSSOOnlyNeedsProof(t *testing.T) {
	e := newSSOEnv(t)
	e.user("root", true)
	e.user("ann", false)
	root := e.signedInStepUp("root")
	e.setOnly(root, true, 409, "sso_not_linked")
	e.link(root, "sub-root")
	e.clock.Add(ssoProofWindow + time.Minute)
	e.stepUp(root, "root")
	e.setOnly(root, true, 409, "sso_not_proven") // the password step-up proves nothing about the provider

	// Who would be locked out.
	st, v := root.do("GET", "/api/v1/admin/sso/unlinked", nil)
	expect(t, st, v, 200, "")
	if us, _ := field(v, "users").([]any); field(v, "count") != float64(1) || len(us) != 1 || field(us[0], "username") != "ann" {
		t.Fatalf("unlinked: %v", v)
	}

	// Confirming through the provider is proof.
	st, v = root.do("POST", "/api/v1/session/step-up/sso", map[string]string{"next": "/admin/signin"})
	expect(t, st, v, 200, "")
	cb, _ := e.idp.authorize(field(v, "url").(string), claims("sub-root"))
	if _, loc, _ := root.follow("GET", cb, nil); loc != "/admin/signin?sso=stepup" {
		t.Fatalf("step-up: %q", loc)
	}
	if v := e.setOnly(root, true, 200, ""); field(v, "ssoOnly") != true {
		t.Fatalf("settings: %v", v)
	}
	// Not for anyone but admins.
	ann := &client{e: e.env, c: e.client().c}
	if st, _ := ann.do("GET", "/api/v1/admin/sso/unlinked", nil); st != 401 {
		t.Fatalf("signed out: %d", st)
	}
}

func TestSSOOnlyFollowsTheProvider(t *testing.T) {
	e, _ := onlyEnv(t)
	e.user("ann", false)
	ctx := context.Background()
	// The provider being down does not bring passwords back.
	e.idp.srv.Close()
	if st, v := e.client().login("ann", nil); st != 403 || code(v) != "sso_only" {
		t.Fatalf("provider down: %d %v", st, v)
	}
	// Another issuer: nobody is linked there, so it does not apply.
	other := "https://other.example"
	if err := e.st.UpdateInstanceSettings(ctx, store.SettingsUpdate{SSOOnlyIssuer: &other}); err != nil {
		t.Fatal(err)
	}
	if st, v := e.client().login("ann", nil); st != 200 {
		t.Fatalf("another issuer: %d %v", st, v)
	}
}

// The command line and the environment variable are the ways back in.
func TestSSOOnlyRecovery(t *testing.T) {
	e, _ := onlyEnv(t)
	e.user("ann", false)
	if on, err := e.srv.AllowPasswordLogin(context.Background()); err != nil || !on {
		t.Fatalf("allow: %v %v", on, err)
	}
	if st, v := e.client().login("ann", nil); st != 200 {
		t.Fatalf("after the command: %d %v", st, v)
	}

	e = newSSOEnv(t, func(o *Options) { o.SSOOnlyOff = true })
	e.user("root", true)
	issuer := e.idp.srv.URL
	if err := e.st.UpdateInstanceSettings(context.Background(), store.SettingsUpdate{SSOOnlyIssuer: &issuer}); err != nil {
		t.Fatal(err)
	}
	root := e.signedInStepUp("root") // the variable overrules the setting
	_, v := root.do("GET", "/api/v1/admin/settings", nil)
	if field(v, "ssoOnly") != true || field(v, "ssoOnlyOverride") != true {
		t.Fatalf("admin must see both: %v", v)
	}
	// Switched off for good, so removing the variable does not lock anyone out again.
	e.setOnly(root, false, 200, "")
	if st, _ := e.st.InstanceSettings(context.Background()); st.SSOOnlyIssuer != "" {
		t.Fatal("the stored setting survived")
	}
	e.link(root, "sub-root")
	e.setOnly(root, true, 409, "set_by_environment")
}

// Changing the provider in Administration ends SSO-only: what was tested is gone.
func TestSSOOnlyEndsWhenProviderChanges(t *testing.T) {
	idp := newFakeIdP(t)
	e, root := adminEnv(t, func(o *Options) { o.BaseURL = "http://localhost:4865" })
	idp.now = e.clock.Now
	patchConfig(t, root, map[string]any{"sso.issuer": idp.srv.URL, "sso.client_id": idpClient, "sso.client_secret": idpSecret}, 200, "")
	se := &ssoEnv{env: e, idp: idp}
	se.link(root, "sub-root")
	se.setOnly(root, true, 200, "")
	patchConfig(t, root, map[string]any{"ai.model": "m"}, 200, "") // unrelated
	if v := field(se.instance(), "sso"); field(v, "only") != true {
		t.Fatalf("an unrelated setting ended it: %v", v)
	}
	patchConfig(t, root, map[string]any{"sso.client_secret": "another"}, 200, "")
	if v := field(se.instance(), "sso"); field(v, "only") == true {
		t.Fatalf("still on after the secret changed: %v", v)
	}
	if evs := adminAlertEvents(t, root); len(evs) != 2 || !strings.HasPrefix(evs[0], "sso_only_changed/") {
		t.Fatalf("alerts: %v", evs)
	}
}

func TestSSOButtonAndAuto(t *testing.T) {
	e := newSSOEnv(t)
	e.user("root", true)
	root := e.signedInStepUp("root")
	st, v := root.do("PATCH", "/api/v1/admin/settings", map[string]any{"ssoAuto": true,
		"ssoButton": map[string]any{"label": " Log in at home ", "background": "#112233", "darkText": "#ffffff", "first": true}})
	expect(t, st, v, 200, "")
	v = field(e.instance(), "sso")
	b := field(v, "button")
	if field(v, "auto") != true || field(b, "label") != "Log in at home" || field(b, "background") != "#112233" || field(b, "first") != true {
		t.Fatalf("instance: %v", v)
	}
	for _, bad := range []map[string]any{{"background": "red"}, {"text": "#fff"}, {"border": "#112233;x:url(//evil)"}, {"label": strings.Repeat("x", 61)}, {"label": "a\nb"}} {
		st, v := root.do("PATCH", "/api/v1/admin/settings", map[string]any{"ssoButton": bad})
		expect(t, st, v, 400, "invalid")
	}
}

func TestSSOLogo(t *testing.T) {
	e := newSSOEnv(t)
	e.user("root", true)
	root := e.signedInStepUp("root")
	pic := func(w, h int) string {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(b.Bytes())
	}
	good := pic(64, 32)
	svg := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	for name, bad := range map[string]string{"empty": "", "not base64": "%%%", "svg": svg, "cut off": good[:60], "too large a picture": pic(513, 10)} {
		st, v := root.do("POST", "/api/v1/admin/sso/logo", map[string]string{"png": bad})
		if st != 400 || code(v) != "logo_invalid" {
			t.Errorf("%s: %d %v", name, st, v)
		}
	}
	if st, _ := e.client().do("GET", "/api/v1/sso/logo", nil); st != 404 {
		t.Fatalf("no logo yet: %d", st)
	}
	st, v := root.do("POST", "/api/v1/admin/sso/logo", map[string]string{"png": good})
	expect(t, st, v, 200, "")
	path, _ := field(field(e.instance(), "sso"), "logo").(string)
	if path == "" || field(v, "logo") != path {
		t.Fatalf("path %q, answer %v", path, v)
	}
	resp, err := http.Get(e.ts.URL + "/api/v1" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, _ := io.ReadAll(resp.Body)
	if resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("X-Content-Type-Options") != "nosniff" || base64.StdEncoding.EncodeToString(got) != good {
		t.Fatalf("served: %v, %d bytes", resp.Header, len(got))
	}
	st, v = root.do("DELETE", "/api/v1/admin/sso/logo", nil)
	expect(t, st, v, 200, "")
	if p := field(field(e.instance(), "sso"), "logo"); p != nil {
		t.Fatalf("still there: %v", p)
	}
}

// Admins hear about every switch, and confirming an email address is no way in.
func TestSSOOnlyMailsAndEmailConfirmation(t *testing.T) {
	idp := newFakeIdP(t)
	e := newMailEnv(t, func(o *Options) {
		o.BaseURL = "http://localhost:4865"
		o.SSO = &sso.Config{Issuer: idp.srv.URL, ClientID: idpClient, ClientSecret: idpSecret, Scopes: []string{"openid"}}
	})
	idp.now = e.clock.Now
	se := &ssoEnv{env: e.env, idp: idp}
	e.user("root", true)
	e.verified("root")
	root := e.signedInStepUp("root")
	se.link(root, "sub-root")
	e.mails()
	told := func(subject, body string) {
		t.Helper()
		if m := e.oneMail("root@example.com"); !strings.Contains(m.Subject, subject) || !strings.Contains(m.Body, body) || strings.Contains(m.Body, "{") {
			t.Fatalf("mail: %+v", m)
		}
	}
	se.setOnly(root, true, 200, "")
	told("only way to sign in", "root")

	u := e.user("ann", false)
	token := strings.Repeat("a", len(ids.Token()))
	if err := e.st.IssueVerifyToken(context.Background(), u.ID, ids.Hash(token), "", e.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	ann := e.client()
	st, v := ann.do("POST", "/api/v1/account/email/verify/preview", map[string]string{"token": token})
	if expect(t, st, v, 200, ""); field(v, "continueAs") != nil {
		t.Fatalf("offers to sign in: %v", v)
	}
	st, v = ann.do("POST", "/api/v1/account/email/verify", map[string]any{"token": token, "signIn": true})
	if expect(t, st, v, 200, ""); field(v, "session") != nil || signedInAs(t, ann) != "" {
		t.Fatalf("confirming signed in: %v", v)
	}

	se.setOnly(root, false, 200, "")
	told("sign in again", "root")
	e.clock.Add(2 * time.Minute)
	se.setOnly(root, true, 200, "")
	told("only way to sign in", "root")
	if on, err := e.srv.AllowPasswordLogin(context.Background()); err != nil || !on {
		t.Fatal(on, err)
	}
	told("command line", "allow-password-login")
}
