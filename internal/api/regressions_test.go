package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/db/dbtest"
	"github.com/NexusBetweenVoids/gunkly/internal/limits"
	"github.com/NexusBetweenVoids/gunkly/internal/sso"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

func TestPasswordChangeCancelsEmailChange(t *testing.T) {
	for _, how := range []string{"change", "reset"} {
		e := newMailEnv(t)
		e.user("ann", false)
		e.verified("ann")
		evil := e.signedInStepUp("ann")
		st, v := evil.do("PATCH", "/api/v1/account/email", map[string]string{"email": "evil@example.com"})
		expect(t, st, v, 202, "")
		var tok string
		for _, m := range e.mails() {
			if m.To == "evil@example.com" {
				tok = tokenIn(t, m)
			}
		}
		if how == "change" {
			own := e.signedInStepUp("ann")
			st, v = own.do("POST", "/api/v1/account/password", map[string]string{"newPassword": "a brand new passphrase 1"})
			if st != 204 {
				t.Fatalf("password change: %d %v", st, v)
			}
		} else {
			c := e.client()
			c.do("POST", "/api/v1/password-reset/request", map[string]string{"login": "ann"})
			st, v = c.do("POST", "/api/v1/password-reset/confirm", map[string]string{"token": tokenIn(t, e.oneMail("ann@example.com")), "password": "a brand new passphrase 1"})
			if st >= 300 {
				t.Fatalf("reset: %d %v", st, v)
			}
		}
		e.mails()
		st, _ = e.client().do("POST", "/api/v1/account/email/verify", map[string]string{"token": tok})
		u, _ := e.st.UserByLogin(context.Background(), "ann")
		if u.Email != "ann@example.com" {
			t.Errorf("password %s: old email-change link still worked (%d), account email is now %s", how, st, u.Email)
		}
	}
}

func TestExportAfterCustomReminders(t *testing.T) {
	f := newHH(t)
	f.stepUpAll()
	id := f.mk(t, f.a, intervalBody("Bins", "2026-11-21"))
	st, v := f.a.do("PUT", f.chore(id)+"/reminders", map[string]any{"reminders": []map[string]any{{"kind": "on", "minute": 480}}})
	expect(t, st, v, 200, "")
	body := intervalBody("Bins", "2026-11-21")
	body["reminderPreset"] = "nag" // what the editor sends
	st, v = f.a.do("PUT", f.chore(id), body)
	expect(t, st, v, 200, "")
	resp := f.a.raw("GET", f.base()+"/export", nil, "")
	defer resp.Body.Close()
	var raw bytes.Buffer
	_, _ = raw.ReadFrom(resp.Body)
	var doc any
	if err := json.Unmarshal(raw.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if rs := field(doc, "chores").([]any)[0].(map[string]any)["reminders"].([]any); len(rs) != 0 {
		t.Errorf("exported with reminders the chore does not use: %v", rs)
	}
	st, v = f.a.do("POST", "/api/v1/households/import", doc)
	if st >= 300 {
		t.Errorf("Gunkly's own export refused: %d %v", st, v)
	}
}

func TestSSOKeepsEmailWhenUsernameTaken(t *testing.T) {
	idp := newFakeIdP(t)
	m := newMailEnv(t, func(o *Options) {
		o.SSO = &sso.Config{Issuer: idp.srv.URL, ClientID: idpClient, ClientSecret: idpSecret, Scopes: []string{"openid"}}
		o.BaseURL = "http://localhost:4865"
	})
	e := &ssoEnv{env: m.env, idp: idp}
	e.createOn(true)
	e.user("john", false)
	e.signIn(claims("s1", map[string]any{"preferred_username": "john", "email": "john.new@example.org", "email_verified": true}))
	u, err := e.st.UserByLogin(context.Background(), "john-2")
	if err != nil || u.Email != "john.new@example.org" {
		t.Errorf("john-2: email %q (err %v), want john.new@example.org", u.Email, err)
	}
}

func TestEnvBooleans(t *testing.T) {
	for _, val := range []string{"true", "TRUE", "1"} {
		e := newEnv(t, func(o *Options) { o.Env = map[string]string{"GUNKLY_AI_ENABLED": val, "GUNKLY_EMAIL_ENABLED": val} })
		c, err := e.srv.config(context.Background(), false)
		if err != nil {
			t.Fatal(err)
		}
		if !c.on("ai.enabled") {
			t.Errorf("GUNKLY_AI_ENABLED=%s: on=false, locked=%v", val, c.fromEnv["ai.enabled"])
		}
		if !c.on("email.enabled") {
			t.Errorf("GUNKLY_EMAIL_ENABLED=%s: on=false", val)
		}
		if !c.fromEnv["email.enabled"] {
			t.Errorf("GUNKLY_EMAIL_ENABLED=%s: admin page shows it as not set by the environment", val)
		}
	}
}

func TestCompleteNamesTheOccurrence(t *testing.T) {
	f := newHH(t)
	id := f.mk(t, f.a, intervalBody("Bins", "2026-11-21"))
	st, v := f.a.do("POST", f.chore(id)+"/complete", map[string]any{"occurrence": 0})
	expect(t, st, v, 201, "")
	st, v = f.m.do("POST", f.chore(id)+"/complete", map[string]any{"occurrence": 0})
	expect(t, st, v, 409, "chore_changed")
	if n := len(f.completions(t, id)); n != 1 {
		t.Fatalf("%d completions, want 1", n)
	}
	st, v = f.m.do("POST", f.chore(id)+"/complete", nil) // clients that do not name one keep working
	expect(t, st, v, 201, "")
}

// Files made before 0.18.1 can carry reminders of a chore that uses a preset;
// a snoozed chore keeps the date its schedule gave.
func TestImportOldRemindersAndSnooze(t *testing.T) {
	f := newHH(t)
	f.stepUpAll()
	body := rruleBody("Bins", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO", "2026-11-23")
	id := f.mk(t, f.a, body)
	st, v := f.a.do("POST", f.chore(id)+"/snooze", map[string]string{"until": "2026-11-30"})
	expect(t, st, v, 200, "")
	_, doc := f.a.do("GET", f.base()+"/export", nil)
	ch := field(doc, "chores").([]any)[0].(map[string]any)
	if ch["seriesDue"] != "2026-11-23" {
		t.Fatalf("exported seriesDue %v", ch["seriesDue"])
	}
	ch["reminderPreset"], ch["reminders"] = "nag", []any{map[string]any{"kind": "on", "days": 0, "minute": 480}}
	st, v = f.a.do("POST", f.base()+"/import", doc)
	if st >= 300 {
		t.Fatalf("import: %d %v", st, v)
	}
	_, v = f.a.do("GET", f.base()+"/chores", nil)
	n := 0
	for _, c := range v.([]any) {
		if str(c, "seriesDue") == "2026-11-23" && str(c, "dueDate") == "2026-11-30" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d chores kept the snooze, want the original and the imported one", n)
	}
}

// Links and codes sent before a password change or to a former address are void.
func TestResetLinkEndsWithTheOldAccess(t *testing.T) {
	for _, how := range []string{"password change", "email change"} {
		e := newMailEnv(t)
		e.user("ann", false)
		e.verified("ann")
		c := e.signedInStepUp("ann")
		e.client().do("POST", "/api/v1/password-reset/request", map[string]string{"login": "ann"})
		link := tokenIn(t, e.oneMail("ann@example.com"))
		if how == "password change" {
			st, v := c.do("POST", "/api/v1/account/password", map[string]string{"newPassword": "a brand new passphrase 1"})
			expect(t, st, v, 204, "")
		} else {
			st, v := c.do("PATCH", "/api/v1/account/email", map[string]string{"email": "new@example.com"})
			expect(t, st, v, 202, "")
			for _, m := range e.mails() {
				if m.To == "new@example.com" {
					st, v = e.client().do("POST", "/api/v1/account/email/verify", map[string]string{"token": tokenIn(t, m)})
					expect(t, st, v, 200, "")
				}
			}
		}
		st, v := e.client().do("POST", "/api/v1/password-reset/confirm", map[string]string{"token": link, "password": "yet another passphrase 2"})
		if st != 400 {
			t.Errorf("%s: the old reset link still works: %d %v", how, st, v)
		}
	}
}

// Self-hosted: no reset link to an address nobody confirmed (ADR 0008).
func TestNoResetToUnconfirmedAddress(t *testing.T) {
	e := newMailEnv(t)
	e.user("ann", false) // has an address, not confirmed
	st, v := e.client().do("POST", "/api/v1/password-reset/request", map[string]string{"login": "ann"})
	expect(t, st, v, 202, "") // the answer never tells
	if ms := e.mails(); len(ms) != 0 {
		t.Errorf("%d emails to an unconfirmed address", len(ms))
	}
}

// With the hourly allowance used up, a taken and a free address answer the same.
func TestEmailChangeTellsNothing(t *testing.T) {
	answers := map[string][]int{}
	for _, to := range []string{"bob@example.com", "free@example.com"} {
		e := newMailEnv(t)
		e.user("ann", false)
		e.verified("ann")
		e.user("bob", false)
		e.verified("bob")
		c := e.signedInStepUp("ann")
		for range 7 {
			st, _ := c.do("PATCH", "/api/v1/account/email", map[string]string{"email": to})
			answers[to] = append(answers[to], st)
		}
		st, _ := c.do("POST", "/api/v1/account/email/resend", nil) // the hour is used up
		e.clock.Add(time.Hour + time.Second)
		again, _ := c.do("POST", "/api/v1/account/email/resend", nil)
		answers[to] = append(answers[to], st, again, e.auditCount("ann", store.AuditEmailChange))
		notices := 0
		for _, m := range e.mails() {
			if m.To == "bob@example.com" {
				t.Error("email to the owner of the taken address")
			}
			if m.To == "ann@example.com" {
				notices++
			}
		}
		answers[to] = append(answers[to], notices)
	}
	taken, free := answers["bob@example.com"], answers["free@example.com"]
	if len(taken) != 11 || taken[6] != http.StatusTooManyRequests {
		t.Errorf("taken address: %v, want the allowance to run out", taken)
	}
	for i := range taken {
		if taken[i] != free[i] {
			t.Fatalf("a taken address answers %v, a free one %v", taken, free)
		}
	}
}

func TestSignupDifficultySetting(t *testing.T) {
	for env, want := range map[int]int{0: 400_000, 250_000: 400_000, 100_000: 100_000} { // the default is what an old .env repeats
		e := newEnv(t, func(o *Options) { o.PoWMaxNumber = env })
		if err := e.st.SetConfig(context.Background(), map[string]*string{"signup.pow_max": new("400000")}); err != nil {
			t.Fatal(err)
		}
		if err := e.srv.applyConfig(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := e.srv.cur().pow.New(time.Now()).MaxNumber; got != want {
			t.Errorf("environment %d, setting 400000: difficulty %d, want %d", env, got, want)
		}
	}
}

// Reminders and other email share one hourly cap; reminders leave a fifth of it.
func TestReminderEmailsShareTheCap(t *testing.T) {
	e := newMailEnv(t)
	ctx := context.Background()
	if err := e.st.UpdateInstanceSettings(ctx, store.SettingsUpdate{Limits: map[string]int{string(limits.EmailsGlobalHour): 5}}); err != nil {
		t.Fatal(err)
	}
	var giveBack func()
	for i := range 5 {
		back, ok := e.srv.TakeReminderEmail(ctx)
		if ok != (i < 4) {
			t.Fatalf("reminder %d: room %v", i+1, ok)
		}
		if ok {
			giveBack = back
		}
	}
	if e.srv.mailQuota(ctx, "", "", "") > 0 {
		t.Error("reminders left no room for a sign-in code")
	}
	if e.srv.mailQuota(ctx, "", "", "") == 0 {
		t.Error("a sixth email in an hour, the cap is 5")
	}
	giveBack()
	if e.srv.mailQuota(ctx, "", "", "") > 0 {
		t.Error("a place given back is not free")
	}
}

// Enter in the password field approves: Allow is the form's first submit button.
func TestConsentAllowComesFirst(t *testing.T) {
	if first := strings.Index(oauthHTML, `type="submit"`); first < 0 || !strings.HasPrefix(oauthHTML[first:], `type="submit" name="decision" value="allow"`) {
		t.Error("another submit button comes before Allow")
	}
}

// A pause ends at midnight of the same date in the zone imported into, and an
// imported completion can be undone without losing the schedule's own date.
func TestImportPauseAndUndo(t *testing.T) {
	f := newHH(t)
	f.stepUpAll()
	id := f.mk(t, f.a, rruleBody("Bins", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO", "2026-11-23"))
	st, v := f.a.do("POST", f.chore(id)+"/complete", nil)
	expect(t, st, v, 201, "")
	due := str(field(v, "chore"), "dueDate")
	d, _ := time.Parse(time.DateOnly, due)
	st, v = f.a.do("POST", f.chore(id)+"/snooze", map[string]string{"until": d.AddDate(0, 0, 2).Format(time.DateOnly)})
	expect(t, st, v, 200, "")
	_, doc := f.a.do("GET", f.base()+"/export", nil)
	from, _ := time.LoadLocation(str(field(doc, "household"), "timezone"))
	field(doc, "chores").([]any)[0].(map[string]any)["pausedUntil"] = time.Date(2027, 1, 10, 0, 0, 0, 0, from)
	st, v = f.a.do("POST", "/api/v1/households", map[string]string{"name": "NY", "timezone": "America/New_York"})
	expect(t, st, v, 201, "")
	hh := "/api/v1/households/" + str(v, "id")
	if st, v = f.a.do("POST", hh+"/import", doc); st >= 300 {
		t.Fatalf("import: %d %v", st, v)
	}
	_, v = f.a.do("GET", hh+"/chores", nil)
	ch := v.([]any)[0]
	ny, _ := time.LoadLocation("America/New_York")
	if at, _ := time.Parse(time.RFC3339, str(ch, "pausedUntil")); !at.Equal(time.Date(2027, 1, 10, 0, 0, 0, 0, ny)) {
		t.Errorf("paused until %s, want midnight of 10 January in New York", str(ch, "pausedUntil"))
	}
	one := hh + "/chores/" + str(ch, "id")
	_, v = f.a.do("GET", one+"/completions", nil)
	st, v = f.a.do("POST", one+"/completions/"+str(field(v, "items").([]any)[0], "id")+"/revert", nil)
	expect(t, st, v, 200, "")
	if got := str(v, "seriesDue"); got != due {
		t.Errorf("after undoing an imported completion: seriesDue %q, want %s", got, due)
	}
}

func TestReminderShareOfTheCap(t *testing.T) {
	for limit, want := range map[int]int{1: 1, 4: 3, 6: 4, 10: 8} { // four fifths, rounded down, but at least one
		e := newMailEnv(t)
		if err := e.st.UpdateInstanceSettings(context.Background(), store.SettingsUpdate{Limits: map[string]int{string(limits.EmailsGlobalHour): limit}}); err != nil {
			t.Fatal(err)
		}
		n := 0
		for range limit + 1 {
			if _, ok := e.srv.TakeReminderEmail(context.Background()); ok {
				n++
			}
		}
		if n != want {
			t.Errorf("cap %d: %d reminders, want %d", limit, n, want)
		}
	}
}

// A failed reminder gives back its own place, not that of an email sent after it.
func TestGiveBackTheRightPlace(t *testing.T) {
	e := newMailEnv(t)
	ctx := context.Background()
	if err := e.st.UpdateInstanceSettings(ctx, store.SettingsUpdate{Limits: map[string]int{string(limits.EmailsGlobalHour): 2}}); err != nil {
		t.Fatal(err)
	}
	giveBack, ok := e.srv.TakeReminderEmail(ctx)
	e.clock.Add(20 * time.Second)
	if wait := e.srv.mailQuota(ctx, "", "", ""); !ok || wait > 0 {
		t.Fatal("no room for two emails under a cap of 2")
	}
	giveBack()
	e.clock.Add(time.Hour - 10*time.Second) // the email still counts, for 10 more seconds
	if e.srv.mailQuota(ctx, "", "", "") > 0 {
		t.Error("no room for a second email")
	}
	if e.srv.mailQuota(ctx, "", "", "") == 0 {
		t.Error("three emails within an hour, the cap is 2")
	}
}

// A database that does not answer for a moment signs nobody out.
func TestDatabaseErrorKeepsTheSession(t *testing.T) {
	d := dbtest.Open(t)
	e := newEnv(t, func(o *Options) { o.Store = store.New(d) })
	e.st = store.New(d)
	e.user("ann", false)
	c := e.signedIn("ann")
	rename := func(from, to string) {
		t.Helper()
		if _, err := d.ExecContext(context.Background(), "ALTER TABLE "+from+" RENAME TO "+to); err != nil {
			t.Fatal(err)
		}
	}
	rename("sessions", "gone")
	for _, p := range []string{"/api/v1/me", "/api/v1/session"} {
		if st, _ := c.do("GET", p, nil); st != 500 {
			t.Errorf("%s during the failure: %d, want 500", p, st)
		}
	}
	rename("gone", "sessions")
	if st, v := c.do("GET", "/api/v1/me", nil); st != 200 {
		t.Errorf("after it: %d %v", st, v)
	}
}

// After a reset the owner hears what still gives access: a linked single sign-on user and calendar feeds.
func TestResetNamesWhatIsLeft(t *testing.T) {
	idp := newFakeIdP(t)
	e := newMailEnv(t, func(o *Options) {
		o.BaseURL = "http://localhost:4865"
		o.SSO = &sso.Config{Issuer: idp.srv.URL, ClientID: idpClient, ClientSecret: idpSecret, Scopes: []string{"openid"}}
	})
	ctx := context.Background()
	u := e.user("ann", false)
	e.verified("ann")
	a := store.Actor{UserID: u.ID}
	hh, err := e.st.CreateHousehold(ctx, a, store.NewHousehold{Name: "Home", Timezone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.st.CreateFeed(ctx, a, hh.ID, 10); err != nil {
		t.Fatal(err)
	}
	if err := e.st.LinkSSO(ctx, u.ID, "", idp.srv.URL, "intruder"); err != nil {
		t.Fatal(err)
	}
	e.mails()
	e.client().do("POST", "/api/v1/password-reset/request", map[string]string{"login": "ann"})
	st, v := e.client().do("POST", "/api/v1/password-reset/confirm", map[string]string{"token": regexp.MustCompile(`token=(\S+)`).FindStringSubmatch(e.oneMail("ann@example.com").Body)[1], "password": "yet another passphrase 2"})
	expect(t, st, v, 204, "") // 200 is for passkeys, as before
	if b := e.oneMail("ann@example.com").Body; !strings.Contains(b, "single sign-on user") || !strings.Contains(b, "Calendar feeds") {
		t.Errorf("email: %s", b)
	}
}

// Settings changed through one instance reach the others on the same database.
func TestSettingsReachOtherInstances(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if err := e.st.SetConfig(ctx, map[string]*string{"signup.pow_max": new("400000")}); err != nil { // as another instance does
		t.Fatal(err)
	}
	if err := e.srv.RefreshConfig(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.srv.cur().pow.New(time.Now()).MaxNumber; got != 400_000 {
		t.Errorf("difficulty %d, want 400000", got)
	}
}

// Only a sender address that sending accepts can be saved.
func TestSenderAddressSetting(t *testing.T) {
	for v, want := range map[string]bool{"gunkly@example.com": true, "Gunkly <gunkly@example.com>": true, "gunkly@mailhost": false, "x": false} {
		if validFrom(v) != want {
			t.Errorf("validFrom(%q) = %v", v, !want)
		}
	}
}

// /skip took no body before: anything but an occurrence in one is still ignored.
func TestSkipIgnoresUnknownFields(t *testing.T) {
	f := newHH(t)
	id := f.mk(t, f.a, intervalBody("Bins", "2026-11-21"))
	st, v := f.a.do("POST", f.chore(id)+"/skip", map[string]any{"note": "x"})
	expect(t, st, v, 200, "")
	st, v = f.a.do("POST", f.chore(id)+"/skip", map[string]any{"occurrence": 0, "note": "x"})
	expect(t, st, v, 409, "chore_changed")
	st, v = f.a.do("POST", f.chore(id)+"/skip", map[string]any{"occurrence": "0"})
	expect(t, st, v, 400, "invalid")
	for _, body := range []any{[]int{}, "", 5} {
		st, v = f.a.do("POST", f.chore(id)+"/skip", body)
		expect(t, st, v, 200, "")
	}
}

// A repeating chore changed to "Once" keeps the occurrence it is at.
func TestOnceKeepsTheDueDate(t *testing.T) {
	f := newHH(t)
	body := intervalBody("Bins", "2026-11-21")
	id := f.mk(t, f.a, body)
	st, v := f.a.do("POST", f.chore(id)+"/complete", nil)
	expect(t, st, v, 201, "")
	due := str(field(v, "chore"), "dueDate")
	_, v = f.a.do("GET", f.chore(id), nil)
	first := str(field(v, "schedule"), "firstDue")
	st, v = f.a.do("PUT", f.chore(id), map[string]any{"name": "Bins", "kind": "oneoff", "schedule": map[string]any{"firstDue": first}})
	expect(t, st, v, 200, "")
	if str(v, "dueDate") != due || due == first {
		t.Errorf("due %s, want %s (first %s)", str(v, "dueDate"), due, first)
	}
}

func TestNULIsRefused(t *testing.T) {
	f := newHH(t)
	st, v := f.a.do("POST", f.base()+"/areas", map[string]string{"name": "a\x00b"})
	expect(t, st, v, 400, "invalid")
	st, v = f.a.do("POST", "/api/v1/households", map[string]string{"name": "a\x00b", "timezone": "UTC"})
	expect(t, st, v, 400, "invalid")
	if !hasNUL([]byte(`"\\\u0000"`)) || hasNUL([]byte(`"\\u0000"`)) { // escaped backslash before it
		t.Error("hasNUL misreads backslashes")
	}
}

func TestUnsendableAddressIsRefused(t *testing.T) {
	e := newMailEnv(t)
	e.user("ann", false)
	c := e.signedInStepUp("ann")
	for _, a := range []string{"j\u00f6rg@example.com", "me@nas"} {
		if st, v := c.do("PATCH", "/api/v1/account/email", map[string]string{"email": a}); st != 400 {
			t.Errorf("%s: %d %v", a, st, v)
		}
	}
}

// The week starts as the browser's language says, like the calendar in the app.
func TestWeekStartFollowsTheBrowser(t *testing.T) {
	f := newHH(t)
	id := f.mk(t, f.a, intervalBody("Bins", "2026-11-22")) // tomorrow, a Sunday
	for lang, want := range map[string]string{"en-US,en;q=0.9": statusLater, "nl": statusThisWeek, "": statusThisWeek} {
		f.a.h["Accept-Language"] = lang
		if st, v := f.a.do("GET", f.chore(id), nil); st != 200 || str(v, "status") != want {
			t.Errorf("%q: %d %s, want %s", lang, st, str(v, "status"), want)
		}
	}
}

func TestUnreadableSecretIsLoggedOnce(t *testing.T) {
	var logs bytes.Buffer
	e := newEnv(t, func(o *Options) { o.Logger = slog.New(slog.NewTextHandler(&logs, nil)) })
	ctx := context.Background()
	if err := e.st.SetConfig(ctx, map[string]*string{"ai.key": new("v9:gone")}); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := e.srv.RefreshConfig(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(logs.String(), "config secret unreadable"); n != 1 {
		t.Errorf("logged %d times, want 1", n)
	}
}
