package store_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/schedule"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

func day(s string) schedule.Date { return must(schedule.ParseDate(s)) }

func fixedChore(rule, unit string, n int, anchor, first string) store.ChoreInput {
	in := choreIn("X")
	in.Anchor, in.FirstDue, in.DueDate = anchor, first, first
	d := day(first)
	in.NextDue = store.OccurrenceInstant(d, must(time.LoadLocation("Europe/Amsterdam")))
	if rule != "" {
		in.ScheduleType, in.RRule, in.IntervalN, in.IntervalUnit = store.ScheduleRRule, rule, 0, ""
	} else {
		in.IntervalN, in.IntervalUnit = n, unit
	}
	return in
}

// A snooze moves one occurrence; the later dates of a fixed schedule stay put.
// The clock starts on Saturday 2026-11-21.
func TestSnoozeKeepsTheSchedule(t *testing.T) {
	S := store.AnchorFromScheduled
	for _, c := range []struct {
		name, rule, unit    string
		n                   int
		first, snooze, want string
	}{
		{"weekly rule BYDAY=MO, Mon to Wed", "FREQ=WEEKLY;BYDAY=MO", "", 0, "2026-11-23", "2026-11-25", "2026-11-30"},
		{"plain every 1 week fixed, Mon to Wed", "", "week", 1, "2026-11-23", "2026-11-25", "2026-11-30"},
		{"every 2 weeks on Monday, snoozed a week", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO", "", 0, "2026-11-23", "2026-11-30", "2026-12-07"},
		{"every 3 months on the 28th, snoozed into December", "FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=28", "", 0, "2026-11-28", "2026-12-01", "2027-02-28"},
		{"every 2 weeks on Monday, moved two days earlier", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO", "", 0, "2026-11-23", "2026-11-21", "2026-12-07"},
		{"monthly on the 28th, snoozed 3 days", "FREQ=MONTHLY;BYMONTHDAY=28", "", 0, "2026-11-28", "2026-12-01", "2026-12-28"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newMD(t)
			ch := must(f.s.CreateChore(f.ctx, f.owner, f.hid, fixedChore(c.rule, c.unit, c.n, S, c.first)))
			must(f.s.SnoozeChore(f.ctx, f.owner, f.hid, ch.ID, day(c.snooze)))
			f.now = time.Date(int(day(c.snooze).Year), day(c.snooze).Month, day(c.snooze).Day, 12, 0, 0, 0, time.UTC)
			_, got, err := f.s.CompleteChoreAuto(f.ctx, f.owner, f.hid, ch.ID, "", store.SourceApp, "")
			noErr(t, err)
			if got.DueDate != c.want {
				t.Errorf("next due %s, want %s", got.DueDate, c.want)
			}
		})
	}
}

// Only a skip can be undone, and only while nothing happened since.
func TestUndoSkipAfterCompletion(t *testing.T) {
	was := day("2026-11-21")
	for _, a := range []string{store.AnchorFromCompletion, store.AnchorFromScheduled} {
		for _, skipped := range []bool{true, false} {
			f := newMD(t)
			c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, fixedChore("", "week", 1, a, "2026-11-21")))
			if skipped {
				must(f.s.SkipChore(f.ctx, f.m, f.hid, c.ID))
			}
			_, done, err := f.s.CompleteChoreAuto(f.ctx, f.owner, f.hid, c.ID, "", store.SourceApp, "")
			noErr(t, err)
			_, uerr := f.s.UndoSkip(f.ctx, f.m, f.hid, c.ID, was)
			if got := must(f.s.Chore(f.ctx, f.owner, f.hid, c.ID)); got.DueDate != done.DueDate {
				t.Errorf("anchor %s, skipped before=%v: due %s after completion, undo skip moved it to %s (err %v)", a, skipped, done.DueDate, got.DueDate, uerr)
			}
		}
	}
}

// An undo and a completion at the same moment: neither overwrites the other (Postgres).
func TestCompleteWhileReverting(t *testing.T) {
	f := newMD(t)
	bad := 0
	for range 40 {
		c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, fixedChore("", "week", 1, store.AnchorFromScheduled, "2026-11-21")))
		x, _, err := f.s.CompleteChoreAuto(f.ctx, f.owner, f.hid, c.ID, "", store.SourceApp, "")
		noErr(t, err)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _, e := f.s.CompleteChoreAuto(f.ctx, f.m, f.hid, c.ID, "", store.SourceApp, "")
			if e != nil {
				t.Error(e)
			}
		}()
		go func() {
			defer wg.Done()
			_, e := f.s.RevertChoreCompletion(f.ctx, f.owner, f.hid, c.ID, x.ID)
			if e != nil {
				t.Error(e)
			}
		}()
		wg.Wait()
		if must(f.s.Chore(f.ctx, f.owner, f.hid, c.ID)).DueDate == "2026-11-21" {
			bad++
		}
	}
	if bad > 0 {
		t.Errorf("%d of 40: a completion stands, yet the chore is due on its old date", bad)
	}
}

// Two people (or a double tap) mark one occurrence done: the second is refused, also
// when doing it early leaves the due date where it was.
func TestCompleteOccurrence(t *testing.T) {
	for _, c := range []struct{ anchor, first, due string }{
		{store.AnchorFromScheduled, "2026-11-21", "2026-11-28"},
		{store.AnchorFromCompletion, "2026-11-28", "2026-11-28"}, // a week early: due the same day again
	} {
		f := newMD(t)
		ch := must(f.s.CreateChore(f.ctx, f.owner, f.hid, fixedChore("", "week", 1, c.anchor, c.first)))
		_, done, err := f.s.CompleteOccurrence(f.ctx, f.owner, f.hid, ch.ID, &ch.Occurrence, "", store.SourceApp, "")
		noErr(t, err)
		if _, _, err := f.s.CompleteOccurrence(f.ctx, f.m, f.hid, ch.ID, &ch.Occurrence, "", store.SourceApp, ""); !errors.Is(err, store.ErrStale) {
			t.Fatalf("%s: second completion of one occurrence: %v", c.anchor, err)
		}
		if done.DueDate != c.due {
			t.Errorf("%s: due %s, want %s", c.anchor, done.DueDate, c.due)
		}
		if n := len(must(f.s.ListCompletions(f.ctx, f.owner, f.hid, ch.ID, 0))); n != 1 {
			t.Errorf("%s: %d completions, want 1", c.anchor, n)
		}
	}
}

// A skip can only be undone while nothing moved the chore since, also when the skip
// would lead to the date it has now.
func TestUndoSkipAfterMove(t *testing.T) {
	f := newMD(t)
	was := day("2026-11-21")
	c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, fixedChore("", "week", 1, store.AnchorFromScheduled, "2026-11-21")))
	refused := func(what string) {
		t.Helper()
		if _, err := f.s.UndoSkip(f.ctx, f.owner, f.hid, c.ID, was); !errors.Is(err, store.ErrConflict) {
			t.Errorf("%s: undo of the skip: %v, want ErrConflict", what, err)
		}
	}
	must(f.s.SkipChore(f.ctx, f.owner, f.hid, c.ID))
	must(f.s.SnoozeChore(f.ctx, f.owner, f.hid, c.ID, day("2026-11-30")))
	must(f.s.SnoozeChore(f.ctx, f.owner, f.hid, c.ID, day("2026-11-28"))) // the date the skip gave
	refused("snoozed")
	in := fixedChore("", "week", 1, store.AnchorFromScheduled, "2026-11-21")
	must(f.s.UpdateChore(f.ctx, f.owner, f.hid, c.ID, in))
	must(f.s.SkipChore(f.ctx, f.owner, f.hid, c.ID))
	in.DueDate, in.NextDue, in.IntervalN = "2026-11-28", store.OccurrenceInstant(day("2026-11-28"), must(time.LoadLocation("Europe/Amsterdam"))), 7
	in.IntervalUnit = "day"
	must(f.s.UpdateChore(f.ctx, f.owner, f.hid, c.ID, in))
	refused("rescheduled")
}

// Undoing a completion from before a schedule change does not bring the old schedule back.
func TestRevertAfterNewSchedule(t *testing.T) {
	f := newMD(t)
	c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, fixedChore("FREQ=WEEKLY;BYDAY=MO", "", 0, store.AnchorFromScheduled, "2026-11-23")))
	must(f.s.SnoozeChore(f.ctx, f.owner, f.hid, c.ID, day("2026-11-25")))
	comp, _, err := f.s.CompleteChoreAuto(f.ctx, f.owner, f.hid, c.ID, "", store.SourceApp, "")
	noErr(t, err)
	must(f.s.UpdateChore(f.ctx, f.owner, f.hid, c.ID, fixedChore("FREQ=WEEKLY;BYDAY=WE", "", 0, store.AnchorFromCompletion, "2026-12-02")))
	if got := must(f.s.RevertChoreCompletion(f.ctx, f.owner, f.hid, c.ID, comp.ID)); got.DueDate != "2026-11-25" || got.SeriesDue != "" {
		t.Errorf("undone: due %s, series %q", got.DueDate, got.SeriesDue)
	}
	_, done, err := f.s.CompleteChoreAuto(f.ctx, f.owner, f.hid, c.ID, "", store.SourceApp, "")
	noErr(t, err)
	if done.DueDate != "2026-12-02" {
		t.Errorf("done again: due %s, want 2026-12-02", done.DueDate)
	}
}

// Someone removed while a chore is given to them does not stay on it (Postgres).
func TestAssignWhileRemoving(t *testing.T) {
	f := newMD(t)
	for i := range 40 {
		u := mkUser(t, f.s, fmt.Sprint("u", i))
		noErr(t, f.s.AddMember(f.ctx, f.owner, f.hid, u.UserID, store.RoleMember))
		in := fixedChore("", "week", 1, store.AnchorFromScheduled, "2026-11-21")
		c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, in))
		in.Assignees = []string{u.UserID}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, err := f.s.UpdateChore(f.ctx, f.owner, f.hid, c.ID, in); err != nil && !errors.Is(err, store.ErrInvalid) {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			if err := f.s.RemoveMember(f.ctx, f.owner, f.hid, u.UserID); err != nil {
				t.Error(err)
			}
		}()
		wg.Wait()
		if got := must(f.s.Chore(f.ctx, f.owner, f.hid, c.ID)); len(got.Assignees) != 0 {
			t.Fatal("the chore is assigned to someone who is no longer a member")
		}
	}
}

// The schedule's own date survives everything that puts a snoozed chore back.
func TestSnoozedChoreKeepsItsOrigin(t *testing.T) {
	f := newMD(t)
	c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, fixedChore("FREQ=WEEKLY;INTERVAL=2;BYDAY=MO", "", 0, store.AnchorFromScheduled, "2026-11-23")))
	want := func(what string, got store.Chore, due, series string) {
		t.Helper()
		if got.DueDate != due || got.SeriesDue != series {
			t.Errorf("%s: due %s (series %q), want %s (%q)", what, got.DueDate, got.SeriesDue, due, series)
		}
	}
	snooze := func(d string) store.Chore { return must(f.s.SnoozeChore(f.ctx, f.owner, f.hid, c.ID, day(d))) }
	want("snoozed", snooze("2026-11-30"), "2026-11-30", "2026-11-23")
	got := snooze("2026-12-01")
	want("snoozed twice", got, "2026-12-01", "2026-11-23")
	var dates []string
	for _, d := range store.UpcomingDates(got, day("2026-11-21"), day("2026-12-31")) {
		dates = append(dates, d.String())
	}
	if s := strings.Join(dates, " "); s != "2026-12-01 2026-12-07 2026-12-21" {
		t.Errorf("calendar: %s", s)
	}
	want("skipped", must(f.s.SkipChore(f.ctx, f.owner, f.hid, c.ID)), "2026-12-07", "")
	want("skip undone", must(f.s.UndoSkip(f.ctx, f.owner, f.hid, c.ID, day("2026-12-01"))), "2026-12-01", "2026-11-23")
	comp, done, err := f.s.CompleteChoreAuto(f.ctx, f.owner, f.hid, c.ID, "", store.SourceApp, "")
	noErr(t, err)
	want("completed", done, "2026-12-07", "")
	want("completion undone", must(f.s.RevertChoreCompletion(f.ctx, f.owner, f.hid, c.ID, comp.ID)), "2026-12-01", "2026-11-23")
	want("back on its own date", snooze("2026-11-23"), "2026-11-23", "")

	// A new schedule starts from its own due date; renaming changes nothing.
	snooze("2026-11-30")
	in := fixedChore("FREQ=WEEKLY;INTERVAL=2;BYDAY=MO", "", 0, store.AnchorFromScheduled, "2026-11-23")
	in.DueDate, in.NextDue = "2026-11-30", store.OccurrenceInstant(day("2026-11-30"), must(time.LoadLocation("Europe/Amsterdam")))
	in.Name = "Renamed"
	want("renamed", must(f.s.UpdateChore(f.ctx, f.owner, f.hid, c.ID, in)), "2026-11-30", "2026-11-23")
	in.RRule = "FREQ=WEEKLY;INTERVAL=3;BYDAY=MO"
	want("new schedule", must(f.s.UpdateChore(f.ctx, f.owner, f.hid, c.ID, in)), "2026-11-30", "")
}

// Editing and completing a chore at the same moment, with a webhook to tell, does not
// deadlock on Postgres.
func TestEditWhileCompleting(t *testing.T) {
	f := newWH(t)
	f.enable(true)
	f.add(store.EventChoreCompleted)
	for range 15 {
		in := fixedChore("", "week", 1, store.AnchorFromScheduled, "2026-11-21")
		c := must(f.s.CreateChore(f.ctx, f.owner, f.hh, in))
		in.Notes = "changed"
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, err := f.s.UpdateChore(f.ctx, f.owner, f.hh, c.ID, in); err != nil {
				t.Error("edit:", err)
			}
		})
		wg.Go(func() {
			if _, _, err := f.s.CompleteChoreAuto(f.ctx, f.owner, f.hh, c.ID, "", store.SourceApp, ""); err != nil {
				t.Error("complete:", err)
			}
		})
		wg.Wait()
	}
}

// One-off chores count occurrences too: a request from before an undo is refused.
func TestOneOffOccurrence(t *testing.T) {
	f := newMD(t)
	in := fixedChore("", "week", 1, store.AnchorFromCompletion, "2026-11-21")
	in.Kind = store.KindOneOff
	c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, in))
	comp, _, err := f.s.CompleteOccurrence(f.ctx, f.owner, f.hid, c.ID, &c.Occurrence, "", store.SourceApp, "")
	noErr(t, err)
	stale := func(when string) {
		t.Helper()
		if _, _, err := f.s.CompleteOccurrence(f.ctx, f.owner, f.hid, c.ID, &c.Occurrence, "", store.SourceApp, ""); !errors.Is(err, store.ErrStale) {
			t.Errorf("%s: %v, want ErrStale", when, err)
		}
	}
	stale("again")
	must(f.s.RevertChoreCompletion(f.ctx, f.owner, f.hid, c.ID, comp.ID))
	stale("after an undo")
}

func TestSkipOccurrence(t *testing.T) {
	f := newMD(t)
	c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, fixedChore("", "week", 1, store.AnchorFromScheduled, "2026-11-21")))
	must(f.s.SkipOccurrence(f.ctx, f.owner, f.hid, c.ID, &c.Occurrence))
	if _, err := f.s.SkipOccurrence(f.ctx, f.m, f.hid, c.ID, &c.Occurrence); !errors.Is(err, store.ErrStale) {
		t.Errorf("second skip of one occurrence: %v", err)
	}
	if got := must(f.s.Chore(f.ctx, f.owner, f.hid, c.ID)); got.DueDate != "2026-11-28" {
		t.Errorf("due %s, want 2026-11-28", got.DueDate)
	}
}

// A turn is not given to someone who is being removed (Postgres).
func TestTurnWhileRemoving(t *testing.T) {
	f := newMD(t)
	for i := range 30 {
		u := mkUser(t, f.s, fmt.Sprint("t", i))
		noErr(t, f.s.AddMember(f.ctx, f.owner, f.hid, u.UserID, store.RoleMember))
		in := fixedChore("", "week", 1, store.AnchorFromScheduled, "2026-11-21")
		in.Assignees, in.Rotation, in.RotationAdvance = []string{f.owner.UserID, f.m.UserID, u.UserID}, true, store.AdvanceAny
		c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, in))
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, err := f.s.SetChoreTurn(f.ctx, f.owner, f.hid, c.ID, u.UserID); err != nil && !errors.Is(err, store.ErrInvalid) {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if err := f.s.RemoveMember(f.ctx, f.owner, f.hid, u.UserID); err != nil {
				t.Error(err)
			}
		})
		wg.Wait()
		if got := must(f.s.Chore(f.ctx, f.owner, f.hid, c.ID)); got.TurnUserID == u.UserID {
			t.Fatal("it is the turn of someone who is no longer a member")
		}
	}
}
