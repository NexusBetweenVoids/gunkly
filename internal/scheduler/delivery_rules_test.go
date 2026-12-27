package scheduler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/limits"
	"github.com/NexusBetweenVoids/gunkly/internal/mail"
	"github.com/NexusBetweenVoids/gunkly/internal/notify"
	"github.com/NexusBetweenVoids/gunkly/internal/schedule"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
	"github.com/NexusBetweenVoids/gunkly/internal/webhook"
)

type mailFunc func() error

func (m mailFunc) Send(context.Context, mail.Message) error { return m() }

func (f *fixture) quiet(start, end int) {
	f.t.Helper()
	q := &store.QuietHours{StartMin: start, EndMin: end}
	if _, err := f.st.UpdateHousehold(f.ctx, f.owner, f.hid, store.HouseholdUpdate{QuietHours: &q}); err != nil {
		f.t.Fatal(err)
	}
}

// turns is a chore of Alice's (the owner) and Bob's in turn, Alice first, with
// quiet hours from 22:00 to 07:00.
func (f *fixture) turns(bo store.Actor) store.Chore {
	f.t.Helper()
	f.channel(f.owner, "alice")
	f.channel(bo, "bob")
	f.quiet(22*60, 7*60)
	d, _ := schedule.ParseDate("2026-11-21")
	c, err := f.st.CreateChore(f.ctx, f.owner, f.hid, store.ChoreInput{Name: "Bins", Kind: store.KindRecurring, ScheduleType: store.ScheduleInterval,
		IntervalN: 1, IntervalUnit: "week", Anchor: store.AnchorFromCompletion, FirstDue: "2026-11-21", DueDate: "2026-11-21",
		NextDue: store.OccurrenceInstant(d, ams), ReminderPreset: PresetCustom, Assignees: []string{f.owner.UserID, bo.UserID},
		Rotation: true, RotationAdvance: store.AdvanceAny})
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

// A reminder that waits for quiet hours goes to whoever it is for when they end:
// once, whatever the first person did meanwhile and however full the limits are.
func TestWaitingReminderFollowsTheChore(t *testing.T) {
	pass := func(f *fixture, c store.Chore, bo store.Actor) error {
		_, err := f.st.SetChoreTurn(f.ctx, f.owner, f.hid, c.ID, bo.UserID)
		return err
	}
	for name, tc := range map[string]struct {
		change func(f *fixture, c store.Chore, bo store.Actor) error
		onDue  int // a second reminder, minutes after midnight
		limit  bool
	}{
		"turn passed on": {change: pass},
		"turn passed on, first person mutes": {change: func(f *fixture, c store.Chore, bo store.Actor) error {
			return errors.Join(pass(f, c, bo), f.st.SetChoreMuted(f.ctx, f.owner, f.hid, c.ID, true))
		}},
		"turn passed on, household limit full":              {change: pass, limit: true},
		"turn passed on, own reminder when quiet hours end": {change: pass, onDue: 7 * 60},
		"given to someone else": {change: func(f *fixture, c store.Chore, bo store.Actor) error {
			_, err := f.st.UpdateChore(f.ctx, f.owner, f.hid, c.ID, store.ChoreInput{Name: c.Name, Kind: c.Kind, ScheduleType: c.ScheduleType,
				IntervalN: c.IntervalN, IntervalUnit: c.IntervalUnit, Anchor: c.Anchor, FirstDue: c.FirstDue, DueDate: c.DueDate, NextDue: c.NextDue,
				ReminderPreset: c.ReminderPreset, Assignees: []string{bo.UserID}})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			bo := f.member("bo", store.RoleMember)
			c := f.turns(bo)
			f.custom(c.ID, "on", 0, 6*60)
			if tc.onDue > 0 {
				f.custom(c.ID, "on", 0, tc.onDue)
			}
			w := f.worker()
			if tc.limit {
				if err := f.st.UpdateInstanceSettings(f.ctx, store.SettingsUpdate{Limits: map[string]int{string(limits.NotificationsHouseholdDay): 1}}); err != nil {
					t.Fatal(err)
				}
				w.cfg.Limits = limits.New(f.st)
			}
			f.tickAt(w, "2026-11-21 05:59:00")
			f.tickAt(w, "2026-11-21 06:01:00") // waits for 07:00, for Alice
			if err := tc.change(f, c, bo); err != nil {
				t.Fatal(err)
			}
			for _, at := range []string{"06:02:00", "07:00:00", "07:00:30", "07:01:00", "07:01:30"} {
				f.tickAt(w, "2026-11-21 "+at)
			}
			if got := recipients(f.sender.take()); got != "bob" {
				t.Errorf("reminders went to %q, want one to bob", got)
			}
		})
	}
}

// A reminder that changes hands keeps its place in the household's limits, also
// when others filled the hour while it waited.
func TestReplacedReminderKeepsItsPlace(t *testing.T) {
	f := newFixture(t)
	bo := f.member("bo", store.RoleMember)
	c := f.turns(bo)
	f.custom(c.ID, "on", 0, 5*60+30)
	f.custom(f.chore("Dishes", "2026-11-21", PresetCustom, f.owner.UserID).ID, "on", 0, 6*60+45)
	if err := f.st.UpdateInstanceSettings(f.ctx, store.SettingsUpdate{Limits: map[string]int{string(limits.NotificationsHouseholdHour): 1}}); err != nil {
		t.Fatal(err)
	}
	w := f.worker()
	w.cfg.Limits = limits.New(f.st)
	for _, at := range []string{"05:29:00", "05:31:00", "06:46:00"} { // both wait for 07:00
		f.tickAt(w, "2026-11-21 "+at)
	}
	if _, err := f.st.SetChoreTurn(f.ctx, f.owner, f.hid, c.ID, bo.UserID); err != nil {
		t.Fatal(err)
	}
	f.tickAt(w, "2026-11-21 07:01:00")
	f.tickAt(w, "2026-11-21 07:01:30")
	if got := recipients(f.sender.take()); got != "alice,bob" {
		t.Errorf("reminders went to %q, want alice (dishes) and bob (bins)", got)
	}
}

// A household channel whose member left waits for review: nothing queued goes there.
func TestNoReminderToChannelInReview(t *testing.T) {
	f := newFixture(t)
	bo := f.member("bo", store.RoleMember)
	nc, err := notify.Prepare(f.ring, "discord://bos-chat@123456", "chat", nil)
	if err != nil {
		t.Fatal(err)
	}
	nc.Max = 10
	if _, err := f.st.CreateHouseholdChannel(f.ctx, bo, f.hid, nc); err != nil {
		t.Fatal(err)
	}
	f.quiet(22*60, 7*60)
	c := f.chore("Bins", "2026-11-21", PresetCustom)
	f.custom(c.ID, "on", 0, 6*60)
	w := f.worker()
	f.tickAt(w, "2026-11-21 05:59:00")
	f.tickAt(w, "2026-11-21 06:01:00")
	if err := f.st.RemoveMember(f.ctx, f.owner, f.hid, bo.UserID); err != nil {
		t.Fatal(err)
	}
	f.tickAt(w, "2026-11-21 07:01:00")
	if got := recipients(f.sender.take()); got != "" {
		t.Errorf("reminder went to %q", got)
	}
}

type offMailer struct{ mailFunc }

func (offMailer) Enabled() bool { return false }

func TestNoEmailRemindersWhileEmailIsOff(t *testing.T) {
	f := newFixture(t)
	f.emailOn(f.owner, "o@example.com")
	f.chore("Bins", "2026-11-21", "gentle")
	w := f.worker()
	w.cfg.Mailer = offMailer{func() error { t.Error("sent"); return nil }}
	f.tickAt(w, "2026-11-21 08:59:00")
	f.tickAt(w, "2026-11-21 09:01:00")
	var n int
	if err := f.db.QueryRowContext(f.ctx, "SELECT count(*) FROM deliveries").Scan(&n); err != nil || n != 0 {
		t.Errorf("%d deliveries queued (%v)", n, err)
	}
}

// Reminders share the hourly cap with other email: no room, no send, and a failed send gives its place back.
func TestEmailReminderTakesItsPlace(t *testing.T) {
	f := newFixture(t)
	f.emailOn(f.owner, "o@example.com")
	f.chore("Bins", "2026-11-21", "gentle")
	room, taken, sent := false, 0, 0
	fail := errors.New("temporary")
	w := f.worker()
	w.cfg.Mailer = mailFunc(func() error {
		if fail == nil {
			sent++
		}
		return fail
	})
	w.cfg.TakeEmail = func(context.Context) (func(), bool) {
		if room {
			taken++
		}
		return func() { taken-- }, room
	}
	f.tickAt(w, "2026-11-21 08:59:00")
	f.tickAt(w, "2026-11-21 09:01:00")
	room = true
	f.tickAt(w, "2026-11-21 10:30:00")
	if taken != 0 {
		t.Errorf("a failed send keeps %d places", taken)
	}
	fail = nil
	f.tickAt(w, "2026-11-21 11:30:00")
	if sent != 1 || taken != 1 {
		t.Errorf("sent %d, places taken %d, want 1 and 1", sent, taken)
	}
}

// A database error while queueing overdue events does not lose them.
func TestOverdueWebhooksAfterAnError(t *testing.T) {
	e := newWHEnv(t, store.EventChoreOverdue)
	e.chore("Bins", "2026-11-20", "none")
	rename := func(from, to string) {
		t.Helper()
		if _, err := e.db.ExecContext(e.ctx, "ALTER TABLE "+from+" RENAME TO "+to); err != nil {
			t.Fatal(err)
		}
	}
	e.tickAt(e.w, "2026-11-20 23:59:30")
	rename("webhook_deliveries", "gone")
	e.tickAt(e.w, "2026-11-21 00:00:30")
	rename("gone", "webhook_deliveries")
	e.w = New(e.w.cfg) // also when Gunkly restarts before the next tick
	e.tickAt(e.w, "2026-11-21 00:01:00")
	if n := len(e.take()); n != 1 {
		t.Errorf("%d overdue events, want 1", n)
	}
}

type stuckWebhooks struct {
	release chan struct{}
	started chan string
}

func (s stuckWebhooks) Send(context.Context, string, string, webhook.Delivery) (store.WebhookResult, bool) {
	s.started <- "webhook"
	<-s.release
	return store.WebhookResult{OK: true, HTTPStatus: 200}, false
}

// A webhook server and a mail server that do not answer hold up nobody else's reminders.
func TestStuckServersDoNotDelayReminders(t *testing.T) {
	e := newWHEnv(t)
	e.channel(e.owner, "alice")
	e.emailOn(e.owner, "o@example.com")
	day := time.Now().In(ams).AddDate(0, 0, 2).Format(time.DateOnly) // after the events are made, soon enough to keep them
	release := make(chan struct{})
	started := make(chan string, 100)
	e.w.cfg.Webhooks = stuckWebhooks{release, started}
	e.w.cfg.Mailer = mailFunc(func() error { started <- "mail"; <-release; return nil })
	for i := range 8 {
		e.chore(fmt.Sprint("c", i), day, "none") // each a webhook event
	}
	at := func(s string) {
		v, _ := time.ParseInLocation("2006-01-02 15:04:05", day+" "+s, ams)
		e.set(v)
	}
	c := e.chore("Dishes", day, "gentle")
	at("08:59:59")
	e.queue("otp", time.Hour)
	ctx, cancel := context.WithCancel(e.ctx)
	done := make(chan struct{})
	go func() { defer close(done); _ = e.w.Run(ctx) }()
	defer func() { cancel(); close(release); <-done }()
	for stuck := map[string]bool{}; !stuck["mail"] || !stuck["webhook"]; {
		select {
		case s := <-started:
			stuck[s] = true
		case <-time.After(10 * time.Second):
			t.Fatalf("only %v started sending", stuck)
		}
	}
	time.Sleep(50 * time.Millisecond) // a tick before nine
	at("09:00:30")
	var got []sent
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && len(got) == 0; time.Sleep(20 * time.Millisecond) {
		for _, s := range e.sender.take() {
			if strings.Contains(s.msg.Title+s.msg.Body, c.Name) {
				got = append(got, s)
			}
		}
	}
	if len(got) != 1 {
		t.Errorf("%d reminders while the other servers hang, want 1", len(got))
	}
}

func TestRetryWaitsForQuietHours(t *testing.T) {
	f := newFixture(t)
	f.channel(f.owner, "alice")
	f.quiet(22*60, 7*60)
	c := f.chore("Bins", "2026-11-21", PresetCustom)
	f.custom(c.ID, "on", 0, 21*60+59)
	w := f.worker()
	f.tickAt(w, "2026-11-21 21:58:00")
	f.sender.fail = errors.New("temporary")
	f.tickAt(w, "2026-11-21 21:59:30")
	f.sender.fail = nil
	f.tickAt(w, "2026-11-21 22:00:31")
	if n := len(f.sender.take()); n != 0 {
		t.Errorf("%d reminder(s) sent at 22:00:31, quiet since 22:00", n)
	}
	f.tickAt(w, "2026-11-22 07:00:30")
	if n := len(f.sender.take()); n != 1 {
		t.Errorf("%d reminders after quiet hours, want the retried one", n)
	}
}

func TestOneReminderWhenQuietHoursEnd(t *testing.T) {
	for _, last := range [][]string{{"2026-11-21 07:01:00"}, {"2026-11-21 07:00:00", "2026-11-21 07:00:30"}} { // also a tick at the very moment
		f := newFixture(t)
		f.channel(f.owner, "alice")
		f.quiet(22*60, 7*60)
		c := f.chore("Bins", "2026-11-21", PresetCustom)
		f.custom(c.ID, "before", 1, 23*60)
		f.custom(c.ID, "on", 0, 7*60)
		w := f.worker()
		for _, a := range append([]string{"2026-11-20 22:59:00", "2026-11-20 23:01:00", "2026-11-21 06:59:00"}, last...) {
			f.tickAt(w, a)
		}
		if n := len(f.sender.take()); n != 1 {
			t.Errorf("%d reminders for one chore at 07:00, want 1", n)
		}
	}
}

func TestEmailCapWithParallelSends(t *testing.T) {
	f := newFixture(t)
	f.emailOn(f.owner, "o@example.com")
	for i := range 12 {
		f.chore(fmt.Sprint("c", i), "2026-11-21", "gentle")
	}
	if err := f.st.UpdateInstanceSettings(f.ctx, store.SettingsUpdate{Limits: map[string]int{string(limits.EmailsGlobalHour): 1}}); err != nil {
		t.Fatal(err)
	}
	var n atomic.Int32
	w := f.worker()
	w.cfg.Limits = limits.New(f.st)
	w.cfg.Mailer = mailFunc(func() error { time.Sleep(50 * time.Millisecond); n.Add(1); return nil })
	f.tickAt(w, "2026-11-21 08:59:00")
	f.tickAt(w, "2026-11-21 09:01:00")
	if n.Load() != 1 {
		t.Errorf("cap 1 per hour, sent %d", n.Load())
	}
}

func TestOutboxShutdownSendsNothingTwice(t *testing.T) {
	f := newFixture(t)
	f.set(t0)
	for range 3 {
		f.queue("otp", time.Hour)
	}
	ctx, cancel := context.WithCancel(f.ctx)
	n := 0
	var logs bytes.Buffer
	ob := &Outbox{Store: f.st, Sealer: f.ring, Now: f.clock, Logger: slog.New(slog.NewTextHandler(&logs, nil)), Mailer: mailFunc(func() error { n++; cancel(); return nil })}
	ob.Process(ctx) // SIGTERM arrives during the first send
	first := n
	f.set(t0.Add(3 * time.Minute)) // restarted, lease over
	ob.Process(f.ctx)
	if n != 3 {
		t.Errorf("3 emails queued: %d sent around the shutdown, %d in total after the restart", first, n)
	}
}

// A reminder about an occurrence that was done meanwhile goes to nobody, also when
// the next one is due on the same date; after an undo it still goes out.
func TestWaitingReminderOfADoneChore(t *testing.T) {
	for _, undone := range []bool{false, true} {
		f := newFixture(t)
		f.st = f.st.WithClock(f.clock)
		bo := f.member("bo", store.RoleMember)
		c := f.turns(bo)
		f.custom(c.ID, "before", 7, 6*60)
		w := f.worker()
		f.tickAt(w, "2026-11-14 05:59:00")
		f.tickAt(w, "2026-11-14 06:01:00") // waits for 07:00
		comp, next, err := f.st.CompleteChoreAuto(f.ctx, f.owner, f.hid, c.ID, "", store.SourceApp, "")
		if err != nil || next.DueDate != c.DueDate {
			t.Fatalf("done a week early: due %s, %v", next.DueDate, err)
		}
		want := ""
		if undone {
			want = "alice"
			if _, err := f.st.RevertChoreCompletion(f.ctx, f.owner, f.hid, c.ID, comp.ID); err != nil {
				t.Fatal(err)
			}
		}
		f.tickAt(w, "2026-11-14 07:01:00")
		f.tickAt(w, "2026-11-14 07:01:30")
		if got := recipients(f.sender.take()); got != want {
			t.Errorf("undone %v: reminders went to %q, want %q", undone, got, want)
		}
	}
}

// What counts is who a reminder is for when it is sent, not when it was claimed.
func TestTurnPassedOnWhileClaimed(t *testing.T) {
	f := newFixture(t)
	bo := f.member("bo", store.RoleMember)
	c := f.turns(bo)
	f.custom(c.ID, "on", 0, 9*60)
	w := f.worker()
	f.tickAt(w, "2026-11-21 08:59:00")
	at, _ := time.ParseInLocation("2006-01-02 15:04:05", "2026-11-21 09:00:30", ams)
	f.set(at)
	if err := w.tick(f.ctx); err != nil {
		t.Fatal(err)
	}
	ds, err := f.st.ClaimDeliveries(f.ctx, false, at, claimLease, claimBatch)
	if err != nil || len(ds) != 1 {
		t.Fatalf("claimed %d, %v", len(ds), err)
	}
	if _, err := f.st.SetChoreTurn(f.ctx, f.owner, f.hid, c.ID, bo.UserID); err != nil {
		t.Fatal(err)
	}
	w.deliver(f.ctx, ds[0], notify.DefaultKinds())
	f.tickAt(w, "2026-11-21 09:01:00")
	if got := recipients(f.sender.take()); got != "bob" {
		t.Errorf("reminders went to %q, want bob", got)
	}
}

// All ways to reach someone keep their places when a reminder changes hands.
func TestReplacedReminderKeepsAllPlaces(t *testing.T) {
	f := newFixture(t)
	bo := f.member("bo", store.RoleMember)
	c := f.turns(bo)
	f.channel(f.owner, "alice2")
	f.channel(bo, "bob2")
	f.custom(c.ID, "on", 0, 6*60)
	if err := f.st.UpdateInstanceSettings(f.ctx, store.SettingsUpdate{Limits: map[string]int{string(limits.NotificationsHouseholdDay): 2}}); err != nil {
		t.Fatal(err)
	}
	w := f.worker()
	w.cfg.Limits = limits.New(f.st)
	f.tickAt(w, "2026-11-21 05:59:00")
	f.tickAt(w, "2026-11-21 06:01:00")
	if _, err := f.st.SetChoreTurn(f.ctx, f.owner, f.hid, c.ID, bo.UserID); err != nil {
		t.Fatal(err)
	}
	f.tickAt(w, "2026-11-21 07:01:00")
	f.tickAt(w, "2026-11-21 07:01:30")
	if got := f.sender.take(); len(got) != 2 || strings.Contains(recipients(got), "alice") {
		t.Errorf("reminders went to %q, want both of Bob's channels", recipients(got))
	}
}

// Someone added to the chore while its reminder waits gets it too, once.
func TestWaitingReminderReachesNewAssignees(t *testing.T) {
	for name, assignees := range map[string]func(owner, bo string) []string{
		"added":           func(owner, bo string) []string { return []string{owner, bo} },
		"now for anybody": func(string, string) []string { return nil },
	} {
		f := newFixture(t)
		bo := f.member("bo", store.RoleMember)
		f.channel(f.owner, "alice")
		f.channel(bo, "bob")
		f.quiet(22*60, 7*60)
		c := f.chore("Bins", "2026-11-21", PresetCustom, f.owner.UserID)
		f.custom(c.ID, "on", 0, 6*60)
		w := f.worker()
		f.tickAt(w, "2026-11-21 05:59:00")
		f.tickAt(w, "2026-11-21 06:01:00")
		if _, err := f.st.UpdateChore(f.ctx, f.owner, f.hid, c.ID, store.ChoreInput{Name: c.Name, Kind: c.Kind, ScheduleType: c.ScheduleType,
			IntervalN: c.IntervalN, IntervalUnit: c.IntervalUnit, Anchor: c.Anchor, FirstDue: c.FirstDue, DueDate: c.DueDate, NextDue: c.NextDue,
			ReminderPreset: c.ReminderPreset, Assignees: assignees(f.owner.UserID, bo.UserID)}); err != nil {
			t.Fatal(err)
		}
		for _, at := range []string{"07:00:30", "07:01:00", "07:01:30"} {
			f.tickAt(w, "2026-11-21 "+at)
		}
		if got := recipients(f.sender.take()); got != "alice,bob" {
			t.Errorf("%s: reminders went to %q, want alice and bob, once each", name, got)
		}
	}
}

// A reminder that comes a day late does not say "due today".
func TestLateReminderSaysOverdue(t *testing.T) {
	f := newFixture(t)
	f.channel(f.owner, "alice")
	f.quiet(22*60, 7*60)
	c := f.chore("Bins", "2026-11-21", PresetCustom)
	f.custom(c.ID, "on", 0, 22*60+30)
	w := f.worker()
	f.tickAt(w, "2026-11-21 22:29:00")
	f.tickAt(w, "2026-11-21 22:31:00")
	f.tickAt(w, "2026-11-22 07:01:00")
	got := f.sender.take()
	want := notify.Render(notify.Reminder{ChoreName: "Bins", Kind: schedule.Overdue, Due: schedule.Date{Year: 2026, Month: 11, Day: 21}}).Body
	if len(got) != 1 || !strings.HasPrefix(got[0].msg.Body, want) {
		t.Errorf("sent %+v, want %q", got, want)
	}
}

type oneSlowWebhook struct {
	release chan struct{}
	ok      *atomic.Int32
}

func (s oneSlowWebhook) Send(_ context.Context, url, _ string, _ webhook.Delivery) (store.WebhookResult, bool) {
	if strings.HasSuffix(url, "/slow") {
		<-s.release
	} else {
		s.ok.Add(1)
	}
	return store.WebhookResult{OK: true, HTTPStatus: 200}, false
}

func TestSlowWebhookDoesNotDelayOthers(t *testing.T) {
	e := newWHEnv(t)
	p, err := webhook.Prepare(e.ring, e.srv.URL+"/slow", "slow", []string{store.EventChoreCreated}, false)
	if err != nil {
		t.Fatal(err)
	}
	p.Max = 10
	if _, err := e.st.CreateWebhook(e.ctx, e.owner, e.hid, p.NewWebhook); err != nil {
		t.Fatal(err)
	}
	for i := range 40 { // more than there are places to send at the same time
		e.chore(fmt.Sprint("c", i), "2026-11-21", "none")
	}
	e.set(time.Now().Add(time.Minute))
	s := oneSlowWebhook{make(chan struct{}), new(atomic.Int32)}
	e.w.cfg.Webhooks = s
	done := make(chan struct{})
	go func() { defer close(done); e.w.sendWebhooks(e.ctx) }()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && s.ok.Load() < 40; time.Sleep(10 * time.Millisecond) {
	}
	if n := s.ok.Load(); n != 40 {
		t.Errorf("%d of 40 events sent while another webhook hangs", n)
	}
	close(s.release)
	<-done
}

// Inactivity warnings are not part of the tick, stop at the budget also when they
// fail, and wait for room under the hourly email cap.
func TestInactivityWarningsStayOutOfTheWay(t *testing.T) {
	f := newInactiveFixture(t)
	f.enable()
	for i := range 5 {
		f.user(fmt.Sprint("u", i), false)
	}
	tries, room := 0, false
	f.w.cfg.Mailer = mailFunc(func() error { tries++; return errors.New("no answer") })
	f.w.cfg.TakeEmail = func(context.Context) (func(), bool) { return func() {}, room }
	f.now = f.t0.Add(400 * day)
	if err := f.w.tick(f.ctx); err != nil || tries != 0 {
		t.Fatalf("the tick sent %d warnings (%v)", tries, err)
	}
	f.runAt(400)
	if tries != 0 {
		t.Errorf("%d warnings without room under the cap", tries)
	}
	room = true
	us, err := f.st.InactiveUsers(f.ctx, f.now, "", 100)
	if err != nil || len(us) != 5 {
		t.Fatalf("%d idle users, %v", len(us), err)
	}
	j := inactiveJob{w: f.w, now: f.now, delAfter: 548 * day, budget: 3}
	for _, u := range us {
		j.handle(f.ctx, u)
	}
	if tries != 3 {
		t.Errorf("%d failed warnings, the budget is 3", tries)
	}
}

// Reminders that merge in quiet hours: the waiting one stands for the newer too, so
// it is not dropped with the occurrence done before, and nobody is reminded twice.
func TestMergedReminders(t *testing.T) {
	f := newFixture(t)
	f.st = f.st.WithClock(f.clock)
	f.channel(f.owner, "alice")
	f.quiet(22*60, 10*60)
	// Daily from completion: done early, it is due on the same date again, and both
	// reminders wait for the same 10:00.
	d, _ := schedule.ParseDate("2026-11-21")
	c, err := f.st.CreateChore(f.ctx, f.owner, f.hid, store.ChoreInput{Name: "Bins", Kind: store.KindRecurring, ScheduleType: store.ScheduleInterval,
		IntervalN: 1, IntervalUnit: "day", Anchor: store.AnchorFromCompletion, FirstDue: "2026-11-21", DueDate: "2026-11-21",
		NextDue: store.OccurrenceInstant(d, ams), ReminderPreset: PresetCustom})
	if err != nil {
		t.Fatal(err)
	}
	f.custom(c.ID, "before", 1, 22*60+30)
	f.custom(c.ID, "on", 0, 9*60)
	w := f.worker()
	f.tickAt(w, "2026-11-20 22:29:00")
	f.tickAt(w, "2026-11-20 22:31:00")
	f.set(f.clock().Add(30 * time.Minute))
	if _, next, err := f.st.CompleteChoreAuto(f.ctx, f.owner, f.hid, c.ID, "", store.SourceApp, ""); err != nil || next.DueDate != c.DueDate {
		t.Fatalf("done a day early: due %s, %v", next.DueDate, err)
	}
	for _, at := range []string{"08:59:00", "09:01:00", "10:00:30", "10:01:00"} {
		f.tickAt(w, "2026-11-21 "+at)
	}
	if got := recipients(f.sender.take()); got != "alice" {
		t.Errorf("reminders went to %q, want one to alice", got)
	}
}

func (f *fixture) ownQuiet(a store.Actor, start, end int) {
	f.t.Helper()
	if _, err := f.db.ExecContext(f.ctx, f.db.Dialect.Rebind("UPDATE users SET quiet_start_min = ?, quiet_end_min = ? WHERE id = ?"), start, end, a.UserID); err != nil {
		f.t.Fatal(err)
	}
}

func TestOwnQuietHoursNoSecondReminder(t *testing.T) {
	f := newFixture(t)
	bo := f.member("bo", store.RoleMember)
	f.channel(f.owner, "alice")
	f.channel(bo, "bob")
	f.ownQuiet(f.owner, 23*60, 7*60)
	f.ownQuiet(bo, 21*60, 6*60+30)
	c := f.chore("Bins", "2026-11-21", PresetCustom)
	f.custom(c.ID, "before", 1, 22*60)
	f.custom(c.ID, "on", 0, 6*60)
	w := f.worker()
	f.tickAt(w, "2026-11-20 21:59:00")
	f.tickAt(w, "2026-11-20 22:01:00")
	f.sender.take() // alice, the day before
	for _, at := range []string{"05:59:00", "06:01:00", "06:31:00", "07:01:00", "07:01:30", "07:02:00"} {
		f.tickAt(w, "2026-11-21 "+at)
	}
	if got := recipients(f.sender.take()); got != "bob,alice" {
		t.Errorf("reminders went to %q, want bob and alice once", got)
	}
}

func TestWaitingReminderWhenTheOnlyAssigneeLeaves(t *testing.T) {
	for name, leave := range map[string]func(f *fixture, bo store.Actor) error{
		"removed": func(f *fixture, bo store.Actor) error { return f.st.RemoveMember(f.ctx, f.owner, f.hid, bo.UserID) },
		"guest": func(f *fixture, bo store.Actor) error {
			return f.st.ChangeRole(f.ctx, f.owner, f.hid, bo.UserID, store.RoleGuest)
		},
	} {
		f := newFixture(t)
		bo := f.member("bo", store.RoleMember)
		f.channel(f.owner, "alice")
		f.channel(bo, "bob")
		f.quiet(22*60, 7*60)
		f.custom(f.chore("Bins", "2026-11-21", PresetCustom, bo.UserID).ID, "on", 0, 6*60)
		w := f.worker()
		f.tickAt(w, "2026-11-21 05:59:00")
		f.tickAt(w, "2026-11-21 06:01:00")
		if err := leave(f, bo); err != nil {
			t.Fatal(err)
		}
		f.tickAt(w, "2026-11-21 07:01:00")
		f.tickAt(w, "2026-11-21 07:01:30")
		if got := recipients(f.sender.take()); got != "alice" {
			t.Errorf("%s: reminders went to %q, want alice", name, got)
		}
	}
}

// Quiet hours that leave no moment free: the person's own count.
func TestQuietAroundTheClock(t *testing.T) {
	f := newFixture(t)
	f.channel(f.owner, "alice")
	f.quiet(22*60, 8*60)
	f.ownQuiet(f.owner, 8*60, 22*60)
	f.custom(f.chore("Bins", "2026-11-21", PresetCustom).ID, "on", 0, 9*60)
	w := f.worker()
	for _, at := range []string{"08:59:00", "09:01:00", "21:59:00"} {
		f.tickAt(w, "2026-11-21 "+at)
	}
	if got := recipients(f.sender.take()); got != "" {
		t.Errorf("sent to %q in their own quiet hours", got)
	}
	f.tickAt(w, "2026-11-21 22:01:00")
	if got := recipients(f.sender.take()); got != "alice" {
		t.Errorf("reminders went to %q, want alice at 22:00", got)
	}
}

// A retry that falls in someone's own quiet hours waits for their end, and does not
// reach out to people added since: only a reminder that waited does.
func TestRetry(t *testing.T) {
	f := newFixture(t)
	bo := f.member("bo", store.RoleMember)
	f.channel(f.owner, "alice")
	f.channel(bo, "bob")
	f.ownQuiet(f.owner, 22*60, 7*60)
	c := f.chore("Bins", "2026-11-21", PresetCustom, f.owner.UserID)
	f.custom(c.ID, "on", 0, 21*60+59)
	w := f.worker()
	f.tickAt(w, "2026-11-21 21:58:00")
	f.sender.fail = errors.New("temporary")
	f.tickAt(w, "2026-11-21 21:59:30")
	f.sender.fail = nil
	if _, err := f.st.UpdateChore(f.ctx, f.owner, f.hid, c.ID, store.ChoreInput{Name: c.Name, Kind: c.Kind, ScheduleType: c.ScheduleType,
		IntervalN: c.IntervalN, IntervalUnit: c.IntervalUnit, Anchor: c.Anchor, FirstDue: c.FirstDue, DueDate: c.DueDate, NextDue: c.NextDue,
		ReminderPreset: c.ReminderPreset, Assignees: []string{f.owner.UserID, bo.UserID}}); err != nil {
		t.Fatal(err)
	}
	f.tickAt(w, "2026-11-21 22:05:00")
	if got := recipients(f.sender.take()); got != "" {
		t.Errorf("sent to %q at 22:05", got)
	}
	f.tickAt(w, "2026-11-22 07:01:00")
	f.tickAt(w, "2026-11-22 07:01:30")
	if got := recipients(f.sender.take()); got != "alice" {
		t.Errorf("reminders went to %q, want alice", got)
	}
}

type mailKeeper struct{ got []mail.Message }

func (m *mailKeeper) Send(_ context.Context, x mail.Message) error {
	m.got = append(m.got, x)
	return nil
}

func TestLateEmailSaysOverdue(t *testing.T) {
	f := newFixture(t)
	f.emailOn(f.owner, "o@example.com")
	f.quiet(22*60, 7*60)
	f.custom(f.chore("Bins", "2026-11-21", PresetCustom).ID, "on", 0, 22*60+30)
	m := &mailKeeper{}
	w := f.worker()
	w.cfg.Mailer = m
	for _, at := range []string{"2026-11-21 22:29:00", "2026-11-21 22:31:00", "2026-11-22 07:01:00"} {
		f.tickAt(w, at)
	}
	if len(m.got) != 1 || !strings.Contains(m.got[0].Body, "overdue") {
		t.Errorf("emails: %+v", m.got)
	}
}

// Shutting down stops the inactivity warnings after the one under way.
func TestInactivityWarningsStopAtShutdown(t *testing.T) {
	f := newInactiveFixture(t)
	f.enable()
	for i := range 5 {
		f.user(fmt.Sprint("u", i), false)
	}
	ctx, cancel := context.WithCancel(f.ctx)
	tries := 0
	f.w.cfg.Mailer = mailFunc(func() error { tries++; cancel(); return nil })
	f.now = f.t0.Add(400 * day)
	f.w.inactive(ctx, f.now)
	if tries != 1 {
		t.Errorf("%d warnings after shutdown began, want 1", tries)
	}
}
