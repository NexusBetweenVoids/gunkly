// Package scheduler is the in-process reminder worker: each tick it turns due
// reminders into deliveries (idempotent delivery keys), sends due deliveries
// with retries and backoff, and runs the daily retention and inactive-account jobs.
//
// Only one instance sends. On Postgres the leader holds a session-level
// advisory lock on a dedicated connection; other instances stand by and take
// over when that connection goes away. SQLite is single-instance, no lock.
package scheduler

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/auth"
	"github.com/NexusBetweenVoids/gunkly/internal/db"
	"github.com/NexusBetweenVoids/gunkly/internal/i18n"
	"github.com/NexusBetweenVoids/gunkly/internal/limits"
	"github.com/NexusBetweenVoids/gunkly/internal/mail"
	"github.com/NexusBetweenVoids/gunkly/internal/notify"
	"github.com/NexusBetweenVoids/gunkly/internal/schedule"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// Reminder presets. A chore's reminder_preset (or the household default when
// empty) names one; PresetCustom uses the chore's own chore_reminders rows.
// Unknown names and "" mean no reminders.
const PresetCustom = "custom"

// Presets are the built-in reminder presets (local times, household zone).
var Presets = map[string][]schedule.Reminder{
	"none":   nil,
	"gentle": {{Kind: schedule.OnDue, Minute: 9 * 60}},
	"nag": {
		{Kind: schedule.Before, Days: 1, Minute: 18 * 60},
		{Kind: schedule.OnDue, Minute: 9 * 60},
		{Kind: schedule.Overdue, Days: 1, Minute: 9 * 60},
	},
}

// Defaults.
const (
	DefaultTick      = 30 * time.Second
	DefaultLockKey   = 0x67756e6b // "gunk"; the migration lock uses another key
	maxAttempts      = 6          // then failed for good
	claimLease       = 2 * time.Minute
	claimBatch       = 50
	maxClaimRounds   = 20 // per tick
	sendTimeout      = 30 * time.Second
	emailCapWait     = 5 * time.Minute // before an email over the hourly cap is tried again
	waitedAfter      = 2 * time.Minute // a reminder this late waited (quiet hours, downtime)
	catchUpAfter     = 5 * time.Minute // a gap this long is downtime: one catch-up per chore
	reminderHorizon  = 366 * 24 * time.Hour
	retentionEvery   = 24 * time.Hour
	vacuumPages      = 1000
	vacuumMaxBatches = 20
)

// Config wires a Worker.
type Config struct {
	Store   *store.Store
	DB      *db.DB // the leadership lock (Postgres)
	Sender  notify.Sender
	Keyring *auth.Keyring
	Limits  *limits.Service // nil = limits.Defaults
	BaseURL string          // for mark-done links; "" = messages carry no link
	// EnabledKinds returns the admin's service allowlist; nil = notify.DefaultKinds.
	// A delivery to a kind disabled after the channel was saved fails.
	EnabledKinds func(context.Context) (map[string]bool, error)
	// Pusher delivers Web Push reminders; nil fails them ("push not configured").
	Pusher notify.Pusher
	// Mailer sends inactivity warnings by email; nil = no email.
	Mailer Mailer
	// TakeEmail, if set, takes a place under the hourly email cap that reminders share
	// with all other email; false = no room now. giveBack returns it when nothing was sent.
	TakeEmail func(ctx context.Context) (giveBack func(), ok bool)
	// Webhooks sends outgoing webhook deliveries (ADR 0017); nil sends none.
	Webhooks WebhookSender
	// Hosted enables the purge of unverified, household-less accounts (only
	// meaningful where sign-up requires an email address).
	Hosted bool
	// OnDelivery, if set, is told each finished send attempt: the channel kind
	// ("webpush" for push) and whether it succeeded (metrics).
	OnDelivery func(kind string, ok bool)
	// OnQuotaHit, if set, is told when a household's notification limit turned
	// reminders away (the security alert). It must not block or fail the worker.
	OnQuotaHit  func(ctx context.Context, hit store.QuotaHit)
	Logger      *slog.Logger     // nil = slog.Default()
	Now         func() time.Time // nil = time.Now
	Tick        time.Duration    // 0 = DefaultTick
	LockKey     int64            // 0 = DefaultLockKey
	Concurrency int              // parallel sends; 0 = 4
}

// Worker is the scheduler. Create with New, start with Run.
type Worker struct {
	cfg           Config
	log           *slog.Logger
	leading       atomic.Bool
	lastRetention time.Time
	lastInactive  time.Time
	outbox        *Outbox // nil = no email
	webhooksOn    *bool   // the setting as of the last tick; nil before the first
	// missed holds the chores whose reminders could not be queued, with the start
	// of the window they missed: the next tick tries them again from there.
	missed map[string]time.Time
	// queuedTo is the end of the last window (Unix ms): only reminders before it are
	// sent, or one could go out before another of the same moment is there to replace it.
	queuedTo atomic.Int64
	// emailing counts the email reminders being sent right now, for the hourly cap.
	emailMu  sync.Mutex
	emailing int
}

// New returns a Worker for cfg.
func New(cfg Config) *Worker {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Tick <= 0 {
		cfg.Tick = DefaultTick
	}
	if cfg.LockKey == 0 {
		cfg.LockKey = DefaultLockKey
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 4
	}
	l := cfg.Logger
	if l == nil {
		l = slog.Default()
	}
	return &Worker{cfg: cfg, log: l.With("component", "scheduler")}
}

// Run leads (or stands by) until ctx is cancelled. It returns once the
// current tick, including in-flight sends, has finished and the lock is
// released. Sends are not interrupted by ctx; each is bounded by its own
// timeout, so the caller's shutdown deadline should exceed sendTimeout.
func (w *Worker) Run(ctx context.Context) error {
	if w.cfg.Store == nil || w.cfg.DB == nil || w.cfg.Sender == nil || w.cfg.Keyring == nil {
		return errors.New("scheduler: incomplete config")
	}
	for ctx.Err() == nil {
		var conn *sql.Conn
		if w.cfg.DB.Dialect == db.Postgres {
			var err error
			if conn, err = w.acquire(ctx); err != nil {
				return nil //nolint:nilerr // only ctx cancellation ends acquire
			}
			w.log.Info("scheduler leading")
		}
		w.leading.Store(true)
		w.lead(ctx, conn)
		w.leading.Store(false)
		if conn != nil {
			w.release(conn)
			w.log.Info("scheduler stepped down")
			// Give a standby the first chance to take over.
			select {
			case <-ctx.Done():
			case <-time.After(2 * w.cfg.Tick):
			}
		}
	}
	return nil
}

// acquire blocks until this instance holds the advisory lock or ctx ends.
func (w *Worker) acquire(ctx context.Context) (*sql.Conn, error) {
	for {
		conn, err := w.cfg.DB.Conn(ctx)
		if err == nil {
			var ok bool
			err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", w.cfg.LockKey).Scan(&ok)
			if err == nil && ok {
				return conn, nil
			}
			_ = conn.Close()
		}
		if err != nil && ctx.Err() == nil {
			w.log.Warn("scheduler lock attempt failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(w.cfg.Tick):
		}
	}
}

// release unlocks and discards the lock connection: returning it to the
// pool could keep the session (and a lock whose unlock failed) alive.
func (w *Worker) release(conn *sql.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", w.cfg.LockKey)
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	_ = conn.Close()
}

// lead ticks until ctx ends or the lock connection is lost. Each kind of sending
// has a loop of its own: a server that does not answer holds up nothing else.
func (w *Worker) lead(ctx context.Context, conn *sql.Conn) {
	w.missed = nil // another instance may have led since
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	wg.Go(func() {
		t := time.NewTicker(min(MailEvery, w.cfg.Tick))
		defer t.Stop()
		for {
			w.sendMail(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	})
	var ticked []chan struct{}
	for _, send := range w.senders() {
		wake := make(chan struct{}, 1)
		ticked = append(ticked, wake)
		wg.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-wake:
					send(ctx)
				}
			}
		})
	}
	t := time.NewTicker(w.cfg.Tick)
	defer t.Stop()
	for {
		if conn != nil {
			if err := conn.PingContext(ctx); err != nil {
				if ctx.Err() == nil {
					w.log.Warn("scheduler lost its lock connection", "err", err)
				}
				return
			}
		}
		if err := w.tick(ctx); err != nil && ctx.Err() == nil {
			w.log.Error("scheduler tick failed", "err", err)
		}
		for _, wake := range ticked {
			select {
			case wake <- struct{}{}:
			default: // still sending: it goes on when done
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// senders are the passes that send what the last tick queued, and the daily inactivity warnings.
func (w *Worker) senders() []func(context.Context) {
	return []func(context.Context){
		func(ctx context.Context) { w.send(ctx, false) },
		func(ctx context.Context) { w.send(ctx, true) },
		w.sendWebhooks,
		func(ctx context.Context) {
			if now := w.cfg.Now(); now.Sub(w.lastInactive) >= inactiveEvery {
				w.lastInactive = now
				w.inactive(ctx, now)
			}
		},
	}
}

// sendMail sends the queued emails that are due (the outbox, see outbox.go).
func (w *Worker) sendMail(ctx context.Context) {
	if w.cfg.Mailer == nil {
		return
	}
	if w.outbox == nil {
		w.outbox = &Outbox{Store: w.cfg.Store, Mailer: w.cfg.Mailer, Sealer: w.cfg.Keyring, Now: w.cfg.Now, Logger: w.log}
	}
	w.outbox.Process(ctx)
}

// tick queues the reminders of the window since the last tick (see senders for
// the sending) and runs retention once a day.
func (w *Worker) tick(ctx context.Context) error {
	now := w.cfg.Now().UTC().Truncate(time.Millisecond)
	last, err := w.cfg.Store.LastSchedulerTick(ctx)
	if err != nil {
		return err
	}
	switch {
	case last.IsZero() || last.After(now):
		// First run (or the clock went back): start here, no backlog.
		if err := w.cfg.Store.SetLastSchedulerTick(ctx, now); err != nil {
			return err
		}
	case now.After(last):
		if err := w.enqueue(ctx, last, now, now.Sub(last) >= catchUpAfter); err != nil {
			return err
		}
		if err := w.cfg.Store.EmitOverdueWebhooks(ctx, last, now); err != nil {
			w.log.Error("scheduler: overdue webhooks", "err", err) // the next tick makes up for it
		}
		if err := w.cfg.Store.SetLastSchedulerTick(ctx, now); err != nil {
			return err
		}
	}
	w.queuedTo.Store(now.UnixMilli())
	if now.Sub(w.lastRetention) >= retentionEvery {
		w.lastRetention = now
		w.retention(ctx, now)
	}
	return nil
}

// specs resolves a chore's reminder specs.
func specs(c store.ReminderChore) []schedule.Reminder {
	if c.Preset == PresetCustom {
		return c.Custom
	}
	return Presets[c.Preset]
}

// DeliveryKey is the idempotency key of one reminder to one target. Quiet-hours
// deferred reminders are keyed by their release instant without the kind, so
// all of a chore's reminders deferred to the same instant coalesce into one.
func DeliveryKey(choreID, dueDate string, kind schedule.ReminderKind, at time.Time, deferred bool, channelID, userID string) string {
	k := strconv.Itoa(int(kind))
	if deferred {
		k = "quiet"
	}
	h := sha256.Sum256([]byte(choreID + "|" + dueDate + "|" + k + "|" + strconv.FormatInt(at.UnixMilli(), 10) + "|" + channelID + "|" + userID))
	return hex.EncodeToString(h[:])
}

// deferQuiet moves t past the household's quiet hours (in the household's
// time zone loc) and the recipient's personal ones (in ploc: their own zone,
// or loc when they have none). One window's end can fall inside the other, so
// it repeats until neither applies.
func deferQuiet(t time.Time, loc, ploc *time.Location, household, personal schedule.QuietHours) time.Time {
	at := t
	for range 4 {
		next := personal.Defer(household.Defer(at, loc), ploc)
		if next.Equal(at) {
			return at
		}
		at = next
	}
	return personal.Defer(t, ploc) // together they leave no moment free: the person's own count
}

// enqueue turns the reminders firing in [from, to) into deliveries. After
// downtime (catchUp) only the latest missed reminder per chore is kept. A chore
// that fails does not hold up the others; the next pass retries it (see missed).
func (w *Worker) enqueue(ctx context.Context, from, to time.Time, catchUp bool) error {
	locs := map[string]*time.Location{}
	quotas := map[string]store.Quota{}
	missed := map[string]time.Time{}
	after := ""
	for {
		page, err := w.cfg.Store.ReminderChores(ctx, to, to.Add(reminderHorizon), after, 500)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			w.missed = missed
			return nil
		}
		for _, c := range page {
			after = c.ID
			since, late := from, catchUp
			if m, ok := w.missed[c.ID]; ok && m.Before(from) {
				since, late = m, catchUp || to.Sub(m) >= catchUpAfter
			}
			if err := w.enqueueChore(ctx, c, since, to, late, locs, quotas); err != nil {
				w.log.Error("scheduler: enqueue chore", "chore", c.ID, "err", err)
				missed[c.ID] = since
			}
		}
	}
}

// zone loads an IANA zone through the per-pass cache.
func zone(cache map[string]*time.Location, name string) (*time.Location, error) {
	if loc, ok := cache[name]; ok {
		return loc, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, err
	}
	cache[name] = loc
	return loc, nil
}

func (w *Worker) enqueueChore(ctx context.Context, c store.ReminderChore, from, to time.Time, catchUp bool,
	locs map[string]*time.Location, quotas map[string]store.Quota) error {
	sp := specs(c)
	if len(sp) == 0 {
		return nil
	}
	due, err := schedule.ParseDate(c.DueDate)
	if err != nil {
		return err
	}
	loc, err := zone(locs, c.Timezone)
	if err != nil {
		return err
	}
	var fires []schedule.Fire
	if catchUp {
		if f, ok := schedule.CatchUp(due, sp, loc, from, to); ok {
			fires = []schedule.Fire{f}
		}
	} else {
		fires = schedule.Reminders(due, sp, loc, from, to)
	}
	if len(fires) == 0 {
		return nil
	}
	targets, err := w.cfg.Store.ReminderTargets(ctx, c.HouseholdID, c.ID)
	if err != nil || len(targets) == 0 {
		return err
	}
	q, ok := quotas[c.HouseholdID]
	if !ok {
		if q, err = w.quota(ctx, c.HouseholdID); err != nil {
			return err
		}
		quotas[c.HouseholdID] = q
	}
	var ds []store.NewDelivery
	for _, f := range fires {
		send := f.At
		if catchUp {
			send = to
		}
		for _, tg := range targets {
			if tg.Email && !mailerOn(w.cfg.Mailer) {
				continue // this instance sends no email
			}
			ploc := loc
			if tg.Zone != "" {
				if ploc, err = zone(locs, tg.Zone); err != nil {
					w.log.Warn("scheduler: user time zone, using the household's", "err", err)
					ploc = loc
				}
			}
			release := deferQuiet(send, loc, ploc, c.Quiet, tg.Quiet)
			deferred := !release.Equal(send)
			keyAt, next := f.At, f.At
			if deferred {
				keyAt, next = release, release
			}
			ds = append(ds, store.NewDelivery{
				Key:         DeliveryKey(c.ID, c.DueDate, f.Kind, keyAt, deferred, targetOf(tg), tg.UserID),
				HouseholdID: c.HouseholdID, ChoreID: c.ID, UserID: tg.UserID, ChannelID: tg.ChannelID, PushID: tg.PushID, ViaEmail: tg.Email,
				Kind: f.Kind, DueDate: c.DueDate, FireAt: f.At, NextAttemptAt: next, Coalesce: deferred,
			})
		}
	}
	_, hits, err := w.cfg.Store.EnqueueDeliveriesReport(ctx, ds, q, to)
	w.reportHits(ctx, hits)
	return err
}

// quota resolves the household's notification limits through internal/limits.
func (w *Worker) quota(ctx context.Context, householdID string) (store.Quota, error) {
	get := func(k limits.Kind) (int, error) {
		if w.cfg.Limits == nil {
			return limits.Defaults[k], nil
		}
		return w.cfg.Limits.Limit(ctx, k, householdID)
	}
	var q store.Quota
	var err error
	if q.HouseholdHour, err = get(limits.NotificationsHouseholdHour); err != nil {
		return q, err
	}
	if q.HouseholdDay, err = get(limits.NotificationsHouseholdDay); err != nil {
		return q, err
	}
	// Per-user limits are instance-wide: resolve without a household plan.
	if w.cfg.Limits == nil {
		q.UserDay = limits.Defaults[limits.NotificationsUserDay]
	} else if q.UserDay, err = w.cfg.Limits.Limit(ctx, limits.NotificationsUserDay, ""); err != nil {
		return q, err
	}
	return q, nil
}

// send claims and sends the queued deliveries that are due, by email or by all
// other ways, until none are left (bounded per tick). It stops starting new sends once ctx is cancelled but lets started
// ones finish.
func (w *Worker) send(ctx context.Context, viaEmail bool) {
	enabled := notify.DefaultKinds()
	if w.cfg.EnabledKinds != nil {
		e, err := w.cfg.EnabledKinds(ctx)
		if err != nil {
			w.log.Error("scheduler: enabled services", "err", err)
			return
		}
		enabled = e
	}
	sendCtx := context.WithoutCancel(ctx)
	sem := make(chan struct{}, w.cfg.Concurrency)
	var wg sync.WaitGroup
	defer wg.Wait()
	for range maxClaimRounds {
		if ctx.Err() != nil {
			return
		}
		until := time.UnixMilli(min(w.queuedTo.Load(), w.cfg.Now().UnixMilli()+1) - 1)
		ds, err := w.cfg.Store.ClaimDeliveries(ctx, viaEmail, until, claimLease, claimBatch)
		if err != nil {
			if ctx.Err() == nil {
				w.log.Error("scheduler: claim deliveries", "err", err)
			}
			return
		}
		for _, d := range ds {
			sem <- struct{}{}
			if ctx.Err() != nil {
				return // the rest is due again when the lease ends
			}
			wg.Add(1)
			go func() {
				defer func() { <-sem; wg.Done() }()
				w.deliver(sendCtx, d, enabled)
			}()
		}
		if len(ds) < claimBatch {
			return
		}
		wg.Wait() // finish this batch before claiming more
	}
}

// Backoff is the wait before retry number attempt (1-based): 1, 2, 4, ... minutes, at most an hour.
func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := time.Minute << min(attempt-1, 6)
	return min(d, time.Hour)
}

func (w *Worker) deliver(ctx context.Context, d store.ClaimedDelivery, enabled map[string]bool) {
	st := w.cfg.Store
	log := w.log.With("delivery", d.ID)
	// It may have waited for other sends since it was claimed: what counts is how things are now.
	d, err := st.RefreshDelivery(ctx, d.ID, w.cfg.Now(), claimLease)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			log.Error("scheduler: read delivery", "err", err)
		}
		return
	}
	if d.ChoreID == "" || !d.ChoreActive || d.ChoreDueDate != d.DueDate || d.Completed || d.Superseded || !d.Reassigned && (!d.RecipientOK ||
		(d.Service == "" && d.PushEndpoint == "" && !d.ViaEmail) || (d.ViaEmail && d.EmailTo == "")) {
		if err := st.DropDelivery(ctx, d.ID); err != nil {
			log.Error("scheduler: drop delivery", "err", err)
		}
		return
	}
	if waited := d.Attempts == 0 && w.cfg.Now().Sub(d.FireAt) > waitedAfter; d.Reassigned || waited {
		if err := w.reconcile(ctx, d); err != nil {
			log.Error("scheduler: pass reminder on", "err", err)
		}
		if d.Reassigned {
			return // after an error it is tried again when the lease ends
		}
	}
	// A retry, a wait for the email cap or a late start can end up in quiet hours that the first attempt was not in.
	if until := w.quietUntil(d); until.After(w.cfg.Now()) {
		if err := st.PostponeDelivery(ctx, d.ID, "quiet hours", until); err != nil {
			log.Error("scheduler: postpone for quiet hours", "err", err)
		}
		return
	}
	fail := func(msg string, retry bool) {
		var at time.Time
		if retry && d.Attempts+1 < maxAttempts {
			at = w.cfg.Now().Add(Backoff(d.Attempts + 1))
		}
		if err := st.MarkDeliveryFailed(ctx, d.ID, msg, at); err != nil {
			log.Error("scheduler: mark failed", "err", err)
		}
	}
	if d.PushEndpoint != "" {
		w.deliverPush(ctx, d, fail)
		return
	}
	if d.ViaEmail {
		w.deliverEmail(ctx, d, fail)
		return
	}
	if !enabled[d.Service] {
		fail("service disabled", false)
		return
	}
	rawURL, err := notify.Open(w.cfg.Keyring, d.ChannelID, d.Ciphertext)
	if err != nil {
		log.Error("scheduler: cannot decrypt channel", "channel", d.ChannelID, "err", err)
		fail("cannot decrypt channel", false)
		return
	}
	due, err := schedule.ParseDate(d.DueDate)
	if err != nil {
		fail("invalid due date", false)
		return
	}
	now := w.cfg.Now()
	var token string
	if w.cfg.BaseURL != "" {
		l := store.MarkDoneLink{ChoreID: d.ChoreID, OccurrenceDue: d.ChoreNextDue, IssuedAt: now, ExpiresAt: now.Add(store.MarkDoneMaxTTL)}
		if d.UserID != "" {
			l.UserID = d.UserID
		} else {
			l.ChannelID = d.ChannelID
		}
		if token, err = st.CreateMarkDone(ctx, l); err != nil {
			log.Warn("scheduler: no mark-done link", "err", err) // send without a link
			token = ""
		}
	}
	msg := notify.Render(notify.Reminder{Locale: d.Locale, ChoreName: d.ChoreName, Kind: w.kindNow(d, due), Due: due,
		MarkDoneURL: notify.MarkDoneURL(w.cfg.BaseURL, token)})
	sctx, cancel := context.WithTimeout(ctx, sendTimeout)
	err = w.cfg.Sender.Send(sctx, rawURL, msg)
	cancel()
	if err != nil {
		if token != "" {
			_ = st.RevokeMarkDone(ctx, token)
		}
		safe := notify.SafeError(err, rawURL)
		log.Warn("scheduler: send failed", "service", d.Service, "attempt", d.Attempts+1, "err", safe)
		w.observe(d.Service, false)
		fail(safe, !errors.Is(err, notify.ErrNoSender))
		return
	}
	w.observe(d.Service, true)
	if err := st.MarkDeliverySent(ctx, d.ID, w.cfg.Now()); err != nil {
		log.Error("scheduler: mark sent", "err", err)
	}
}

// quietUntil is when the delivery may be sent: now, or the end of the quiet hours in effect.
func (w *Worker) quietUntil(d store.ClaimedDelivery) time.Time {
	now := w.cfg.Now()
	loc, err := time.LoadLocation(d.HouseholdTZ)
	if err != nil {
		return now
	}
	ploc := loc
	if d.UserZone != "" {
		if l, err := time.LoadLocation(d.UserZone); err == nil {
			ploc = l
		}
	}
	return deferQuiet(now, loc, ploc, d.Quiet, d.UserQuiet)
}

// reconcile makes a reminder that waited go to the people it is for now (ADR 0005):
// one that is no longer for its recipient is replaced, else the people who joined
// meanwhile get theirs too, on the next tick or after their quiet hours.
func (w *Worker) reconcile(ctx context.Context, d store.ClaimedDelivery) error {
	targets, err := w.cfg.Store.ReminderTargets(ctx, d.HouseholdID, d.ChoreID)
	if err != nil {
		return err
	}
	q, err := w.quota(ctx, d.HouseholdID)
	if err != nil {
		return err
	}
	now := w.cfg.Now()
	var ds []store.NewDelivery
	for _, tg := range targets {
		if tg.UserID == "" || tg.Email && !mailerOn(w.cfg.Mailer) {
			continue // household channels got their own
		}
		to := d
		to.UserQuiet, to.UserZone = tg.Quiet, tg.Zone
		release := w.quietUntil(to)
		at, deferred := d.FireAt, release.After(now)
		if deferred {
			at = release
		}
		ds = append(ds, store.NewDelivery{
			Key:         DeliveryKey(d.ChoreID, d.DueDate, d.Kind, at, deferred, targetOf(tg), tg.UserID),
			HouseholdID: d.HouseholdID, ChoreID: d.ChoreID, UserID: tg.UserID, ChannelID: tg.ChannelID, PushID: tg.PushID, ViaEmail: tg.Email,
			Kind: d.Kind, DueDate: d.DueDate, FireAt: d.FireAt, NextAttemptAt: release, Coalesce: deferred,
		})
	}
	put := w.cfg.Store.AddMissingDeliveries
	if d.Reassigned {
		put = w.cfg.Store.ReplaceDelivery
	}
	hits, err := put(ctx, d, ds, q, now)
	w.reportHits(ctx, hits)
	return err
}

// kindNow is what the text of d says: a reminder that comes after the due date (it
// waited for quiet hours, or Gunkly was down) must not say "due today".
func (w *Worker) kindNow(d store.ClaimedDelivery, due schedule.Date) schedule.ReminderKind {
	if loc, err := time.LoadLocation(d.HouseholdTZ); err == nil && due.Before(schedule.DateOf(w.cfg.Now(), loc)) {
		return schedule.Overdue
	}
	return d.Kind
}

func (w *Worker) reportHits(ctx context.Context, hits []store.QuotaHit) {
	if w.cfg.OnQuotaHit != nil {
		for _, h := range hits {
			w.cfg.OnQuotaHit(ctx, h)
		}
	}
}

// targetOf names a target in the delivery key.
func targetOf(tg store.ReminderTarget) string {
	switch {
	case tg.PushID != "":
		return "push:" + tg.PushID // a subscription is a target like a channel
	case tg.Email:
		return "email" // with the user ID in the key: the user's own address
	}
	return tg.ChannelID
}

func (w *Worker) observe(kind string, ok bool) {
	if w.cfg.OnDelivery != nil {
		w.cfg.OnDelivery(kind, ok)
	}
}

// emailKind is the delivery-log and metrics kind of an email reminder.
const emailKind = "email"

// deliverEmail sends a reminder to the user's own verified address with the
// same text and mark-done link as a messaging channel. It respects the
// instance-wide hourly email cap (limits.EmailsGlobalHour): over it the
// delivery waits until there is room, which does not count as a failed attempt.
func (w *Worker) deliverEmail(ctx context.Context, d store.ClaimedDelivery, fail func(string, bool)) {
	st := w.cfg.Store
	log := w.log.With("delivery", d.ID)
	if !mailerOn(w.cfg.Mailer) {
		fail("email not configured", false)
		return
	}
	due, err := schedule.ParseDate(d.DueDate)
	if err != nil {
		fail("invalid due date", false)
		return
	}
	now := w.cfg.Now()
	capPerHour := limits.Defaults[limits.EmailsGlobalHour]
	if w.cfg.Limits != nil {
		if m, err := w.cfg.Limits.Limit(ctx, limits.EmailsGlobalHour, ""); err == nil {
			capPerHour = m
		}
	}
	if capPerHour > 0 {
		// Sends run side by side: the ones under way take up room too.
		w.emailMu.Lock()
		n, err := st.EmailDeliveriesSince(ctx, now.Add(-time.Hour))
		n += w.emailing
		room := err == nil && n < capPerHour
		if room {
			w.emailing++
		}
		w.emailMu.Unlock()
		if room {
			defer func() { w.emailMu.Lock(); w.emailing--; w.emailMu.Unlock() }()
		}
		if err != nil {
			log.Error("scheduler: count emails", "err", err)
			fail("internal error", true)
			return
		}
		if !room {
			if err := st.PostponeDelivery(ctx, d.ID, "email rate limit", now.Add(emailCapWait)); err != nil {
				log.Error("scheduler: postpone email", "err", err)
			}
			return
		}
	}
	unsent := func() {}
	if w.cfg.TakeEmail != nil {
		giveBack, ok := w.cfg.TakeEmail(ctx)
		if !ok {
			if err := st.PostponeDelivery(ctx, d.ID, "email rate limit", now.Add(emailCapWait)); err != nil {
				log.Error("scheduler: postpone email", "err", err)
			}
			return
		}
		unsent = giveBack
	}
	var token string
	if w.cfg.BaseURL != "" {
		l := store.MarkDoneLink{ChoreID: d.ChoreID, OccurrenceDue: d.ChoreNextDue, IssuedAt: now, ExpiresAt: now.Add(store.MarkDoneMaxTTL), UserID: d.UserID}
		if token, err = st.CreateMarkDone(ctx, l); err != nil {
			log.Warn("scheduler: no mark-done link", "err", err)
			token = ""
		}
	}
	msg := notify.Render(notify.Reminder{Locale: d.Locale, ChoreName: d.ChoreName, Kind: w.kindNow(d, due), Due: due,
		MarkDoneURL: notify.MarkDoneURL(w.cfg.BaseURL, token)})
	sctx, cancel := context.WithTimeout(ctx, sendTimeout)
	err = w.cfg.Mailer.Send(sctx, mail.Message{To: d.EmailTo, Subject: msg.Title,
		Body: msg.Body + "\n\n" + i18n.T(d.Locale, "notify.email_footer", nil)})
	cancel()
	if err != nil {
		unsent()
		if token != "" {
			_ = st.RevokeMarkDone(ctx, token)
		}
		log.Warn("scheduler: email failed", "attempt", d.Attempts+1, "reason", MailErrReason(err))
		w.observe(emailKind, false)
		fail("email send failed", true) // the SMTP error may carry the address
		return
	}
	w.observe(emailKind, true)
	if err := st.MarkDeliverySent(ctx, d.ID, w.cfg.Now()); err != nil {
		log.Error("scheduler: mark sent", "err", err)
	}
}

// deliverPush sends a reminder to a browser push subscription. The payload is
// the reminder text and a same-origin path; no mark-done link (opening the app
// is the action). A subscription the push service reports gone is deleted.
func (w *Worker) deliverPush(ctx context.Context, d store.ClaimedDelivery, fail func(string, bool)) {
	st := w.cfg.Store
	log := w.log.With("delivery", d.ID)
	if w.cfg.Pusher == nil {
		fail("push not configured", false)
		return
	}
	due, err := schedule.ParseDate(d.DueDate)
	if err != nil {
		fail("invalid due date", false)
		return
	}
	msg := notify.Render(notify.Reminder{Locale: d.Locale, ChoreName: d.ChoreName, Kind: w.kindNow(d, due), Due: due})
	sctx, cancel := context.WithTimeout(ctx, sendTimeout)
	err = w.cfg.Pusher.Push(sctx, d.PushID, d.PushEndpoint, d.PushCiphertext,
		notify.PushMessage{Title: msg.Title, Body: msg.Body, URL: "/chores/" + d.ChoreID + "?hh=" + d.HouseholdID})
	cancel()
	switch {
	case err == nil:
		w.observe(notify.KindWebPush, true)
		if err := st.MarkDeliverySent(ctx, d.ID, w.cfg.Now()); err != nil {
			log.Error("scheduler: mark sent", "err", err)
		}
		if err := st.MarkPushUsed(ctx, d.PushID, w.cfg.Now()); err != nil {
			log.Warn("scheduler: mark push used", "err", err)
		}
	case errors.Is(err, notify.ErrPushGone):
		w.observe(notify.KindWebPush, false)
		log.Info("scheduler: push subscription gone, removing it")
		fail("subscription expired", false)
		if err := st.DeleteGonePushSubscription(ctx, d.PushID); err != nil {
			log.Error("scheduler: delete push subscription", "err", err)
		}
	default:
		// The error never carries the endpoint (webpush.Post strips it).
		w.observe(notify.KindWebPush, false)
		log.Warn("scheduler: push failed", "attempt", d.Attempts+1, "err", err)
		fail(notify.SafeError(err, d.PushEndpoint), true)
	}
}

func (w *Worker) retention(ctx context.Context, now time.Time) {
	st, err := w.cfg.Store.InstanceSettings(ctx) // read each run so admin changes apply
	if err != nil {
		w.log.Error("scheduler: retention settings", "err", err)
		return
	}
	p := st.Policy()
	if w.cfg.Hosted && w.cfg.Mailer != nil {
		p.UnverifiedAccounts = store.UnverifiedAccountMaxAge
	}
	n, err := w.cfg.Store.PurgeExpired(ctx, p, now)
	if err != nil {
		w.log.Error("scheduler: retention", "err", err)
		return
	}
	if err := w.cfg.Store.ReclaimSpace(ctx, vacuumPages, vacuumMaxBatches); err != nil {
		w.log.Error("scheduler: reclaim space", "err", err)
		return
	}
	w.log.Info("scheduler: retention done", "deleted", n)
}
