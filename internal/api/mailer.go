package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/i18n"
	"github.com/NexusBetweenVoids/gunkly/internal/ids"
	"github.com/NexusBetweenVoids/gunkly/internal/limits"
	"github.com/NexusBetweenVoids/gunkly/internal/mail"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// Mailer sends one email. *mail.Sender implements it; tests inject a fake so
// nothing ever contacts a real host.
type Mailer interface {
	Send(ctx context.Context, m mail.Message) error
}

// Lifetimes of the emailed credentials (PRD: verification 24 h, reset 1 h,
// codes 10 min; ADR 0008).
const (
	verifyTTL = 24 * time.Hour
	resetTTL  = time.Hour
	otpTTL    = 10 * time.Minute
)

// windowCounter counts events per key over a sliding hour, in memory and per
// instance like the other limiters (ADR 0013). Memory is bounded: when the
// table is full of live keys new keys are refused (fail closed).
type windowCounter struct {
	mu      sync.Mutex
	now     func() time.Time
	maxKeys int
	window  time.Duration // sliding window; one hour unless set
	events  map[string][]time.Time
}

func newWindowCounter(now func() time.Time, maxKeys int) *windowCounter {
	return &windowCounter{now: now, maxKeys: maxKeys, window: time.Hour, events: map[string][]time.Time{}}
}

type quota struct {
	key   string
	limit int
}

// take records one event under every quota, or none if any is full. It
// returns 0 on success, otherwise how long until the earliest full quota has
// room again.
func (w *windowCounter) take(qs ...quota) time.Duration {
	_, wait := w.takeAt(qs...)
	return wait
}

// takeAt is take that also says when the event was recorded, for giveBack.
func (w *windowCounter) takeAt(qs ...quota) (time.Time, time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	cut := now.Add(-w.window)
	var wait time.Duration
	for _, q := range qs {
		ev := w.prune(q.key, cut)
		if len(ev) >= q.limit && q.limit > 0 {
			wait = max(wait, ev[len(ev)-q.limit].Add(w.window).Sub(now))
		} else if _, known := w.events[q.key]; !known && len(w.events) >= w.maxKeys {
			w.sweep(cut)
			if len(w.events) >= w.maxKeys {
				wait = max(wait, time.Minute)
			}
		}
	}
	if wait > 0 {
		return now, wait
	}
	for _, q := range qs {
		w.events[q.key] = append(w.events[q.key], now)
	}
	return now, 0
}

func (w *windowCounter) prune(key string, cut time.Time) []time.Time {
	ev := w.events[key]
	i := 0
	for i < len(ev) && !ev[i].After(cut) {
		i++
	}
	if i > 0 {
		ev = append([]time.Time(nil), ev[i:]...)
		if len(ev) == 0 {
			delete(w.events, key)
		} else {
			w.events[key] = ev
		}
	}
	return ev
}

// giveBack takes back the event of key recorded at: what it was taken for did not happen.
func (w *windowCounter) giveBack(key string, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ev := w.events[key]
	if i := slices.IndexFunc(ev, at.Equal); i >= 0 {
		w.events[key] = slices.Delete(slices.Clone(ev), i, i+1)
	}
	if len(w.events[key]) == 0 {
		delete(w.events, key)
	}
}

func (w *windowCounter) sweep(cut time.Time) {
	for k := range w.events {
		w.prune(k, cut)
	}
}

// Mailer returns the instance's mailer, nil when email is not configured
// (the scheduler uses it for inactivity warnings).
func (s *Server) Mailer() Mailer { return dynMailer{s} }

// emailEnabled reports whether this instance sends email.
func (s *Server) emailEnabled() bool { return s.cur().mailer != nil }

// mailQuota takes the outbound email caps (PRD Limits): global, per IP for
// requests without a session (ip empty for authenticated ones) and, when
// acct is a kind, the per-account bucket of that kind. Unauthenticated
// requests (reset, sign-up, verification) pass no account kind: anyone can
// send them for any victim, so they must not be able to fill the victim's own
// bucket and lock them out of their sign-in codes. Sign-in and step-up codes
// have their own account bucket (EmailCodesAccountHour). Each cap is
// admin-overridable through internal/limits. It returns how long to wait when
// one is full.
func (s *Server) mailQuota(ctx context.Context, accountID, ip string, acct limits.Kind) time.Duration {
	qs := make([]quota, 0, 3)
	add := func(kind limits.Kind, key string) {
		n, err := s.limits.Limit(ctx, kind, "")
		if err != nil {
			n = limits.Defaults[kind]
		}
		qs = append(qs, quota{key, n})
	}
	add(limits.EmailsGlobalHour, mailAllKey)
	if ip != "" {
		add(limits.EmailsIPHour, "mail:ip:"+ip)
	}
	if accountID != "" && acct != "" {
		add(acct, "mail:"+string(acct)+":"+accountID)
	}
	return s.counts.take(qs...)
}

// mailAllKey counts every email of this instance (limits.EmailsGlobalHour).
const mailAllKey = "mail:all"

// TakeReminderEmail takes a place for one email reminder under the global hourly
// cap (scheduler.Config.TakeEmail); inactivity warnings take theirs here too. They
// stop at four fifths of it (but one always fits): a busy morning must not leave no
// room for sign-in codes and password resets.
func (s *Server) TakeReminderEmail(ctx context.Context) (giveBack func(), ok bool) {
	n, err := s.limits.Limit(ctx, limits.EmailsGlobalHour, "")
	if err != nil {
		n = limits.Defaults[limits.EmailsGlobalHour]
	}
	if n > 0 { // 0 = no cap
		n = max(1, n*4/5)
	}
	at, wait := s.counts.takeAt(quota{mailAllKey, n})
	if wait > 0 {
		return nil, false
	}
	return func() { s.counts.giveBack(mailAllKey, at) }, true
}

// mailRequest describes one email to queue.
type mailRequest struct {
	user   store.User // recipient account (locale, display name, quota key)
	to     string     // address; empty means user.Email
	kind   string     // i18n key stem: "verify", "reset", "passwordreset", "otp", ...
	params map[string]string
	// ttl is how long the email is still worth sending: retries stop when it
	// has passed (the lifetime of the code or link it carries). 0 = a day.
	ttl time.Duration
	// unauth marks a request without a session: the per-IP cap applies too.
	unauth bool
}

// queueMail takes the quotas and queues the email, so the response does not
// wait on (or reveal anything about) the SMTP server. Nothing is queued when a
// quota is full.
func (s *Server) queueMail(ctx context.Context, c *call, r mailRequest) {
	ip, acct := "", limits.EmailsAccountHour
	if r.unauth {
		ip, acct = c.rip, ""
	}
	if s.mailQuota(ctx, r.user.ID, ip, acct) > 0 {
		return
	}
	s.dispatchMail(ctx, r)
}

// dispatchMail queues r in the persisted outbox without taking a quota (the
// caller already did, so it could act only when the email is certain to go
// out; retries never count again). The scheduler sends it, with retries and
// backoff, until it succeeds, runs out of attempts or r.ttl passes (ADR 0008).
func (s *Server) dispatchMail(ctx context.Context, r mailRequest) {
	to := r.to
	if to == "" {
		to = r.user.Email
	}
	if r.params == nil {
		r.params = map[string]string{}
	}
	r.params["name"] = r.user.DisplayName
	msg := mail.Message{
		To:      to,
		Subject: i18n.T(r.user.Locale, "mail."+r.kind+".subject", r.params),
		Body:    i18n.T(r.user.Locale, "mail."+r.kind+".body", r.params),
	}
	now, id := s.now(), ids.New()
	err := s.st.EnqueueMail(context.WithoutCancel(ctx), store.OutboxMail{
		ID: id, Kind: r.kind, UserID: r.user.ID, Payload: mail.Seal(s.keyring, id, msg),
		ExpiresAt: now.Add(cmp.Or(r.ttl, 24*time.Hour)),
	}, now)
	if err != nil {
		s.log.Error("queue email", "kind", r.kind, "err", err)
	}
}

// tooMany answers a refused email or sign-up with 429 and Retry-After.
func tooMany(w http.ResponseWriter, wait time.Duration) error {
	w.Header().Set("Retry-After", strconv.Itoa(max(int((wait+time.Second-1)/time.Second), 1)))
	writeError(w, http.StatusTooManyRequests, "rate_limited")
	return nil
}

func (s *Server) link(path, token string) string { return s.baseURL + path + "?token=" + token }
