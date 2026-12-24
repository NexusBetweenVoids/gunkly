package store_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/limits"
	"github.com/NexusBetweenVoids/gunkly/internal/schedule"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// A chore counted from completion keeps the day it was last done when it is
// skipped; a fixed one goes back to the day of its first due date.
func TestSkipKeepsTheCompletionDay(t *testing.T) {
	f := newMD(t) // now: 2026-11-21
	for anchor, want := range map[string]string{store.AnchorFromCompletion: "2026-12-20", store.AnchorFromScheduled: "2026-12-01"} {
		in := choreIn("Descale")
		in.IntervalN, in.IntervalUnit, in.Anchor, in.FirstDue = 1, "month", anchor, "2026-10-01"
		in.DueDate, in.NextDue = "2026-11-20", time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
		c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, in))
		if got := must(f.s.SkipChore(f.ctx, f.owner, f.hid, c.ID)); got.DueDate != want {
			t.Errorf("%s: skipped to %s, want %s", anchor, got.DueDate, want)
		}
	}
}

// Undoing a skip puts an overdue date back, and only a date the skip came from.
func TestUndoSkip(t *testing.T) {
	f := newMD(t) // now: 2026-11-21
	in := choreIn("Descale")
	in.IntervalN, in.IntervalUnit, in.Anchor, in.FirstDue = 1, "week", store.AnchorFromScheduled, "2026-11-04"
	in.DueDate, in.NextDue = "2026-11-18", time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)
	c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, in))
	was := schedule.Date{Year: 2026, Month: 11, Day: 18}
	undo := func(a store.Actor, d schedule.Date) error {
		_, err := f.s.UndoSkip(f.ctx, a, f.hid, c.ID, d)
		return err
	}
	if err := undo(f.owner, was); !errors.Is(err, store.ErrConflict) {
		t.Errorf("nothing was skipped: %v", err)
	}
	if got := must(f.s.SkipChore(f.ctx, f.m, f.hid, c.ID)); got.DueDate != "2026-11-25" {
		t.Fatalf("skipped to %s", got.DueDate)
	}
	if err := undo(f.g, was); !errors.Is(err, store.ErrForbidden) {
		t.Errorf("guest: %v", err)
	}
	if err := undo(f.m, schedule.Date{Year: 2026, Month: 11, Day: 26}); !errors.Is(err, store.ErrConflict) {
		t.Errorf("a date the skip did not come from: %v", err)
	}
	if got := must(f.s.UndoSkip(f.ctx, f.m, f.hid, c.ID, was)); got.DueDate != "2026-11-18" {
		t.Errorf("undone to %s", got.DueDate)
	}
	// Done after a skip: the skip can no longer be undone.
	must(f.s.SkipChore(f.ctx, f.m, f.hid, c.ID))
	if _, _, err := f.s.CompleteChoreAuto(f.ctx, f.m, f.hid, c.ID, "", store.SourceApp, ""); err != nil {
		t.Fatal(err)
	}
	if err := undo(f.m, was); !errors.Is(err, store.ErrConflict) {
		t.Errorf("after a completion: %v", err)
	}
	once := choreIn("Once")
	once.Kind = "oneoff"
	o := must(f.s.CreateChore(f.ctx, f.owner, f.hid, once))
	if _, err := f.s.UndoSkip(f.ctx, f.m, f.hid, o.ID, was); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("one-off: %v", err)
	}
}

func TestGuestLosesAssignments(t *testing.T) {
	f := newMD(t)
	in := choreIn("Bins")
	in.Assignees = []string{f.owner.UserID, f.m.UserID}
	c := must(f.s.CreateChore(f.ctx, f.owner, f.hid, in))
	in.Assignees = []string{f.m.UserID}
	other := must(f.s.CreateHousehold(f.ctx, f.owner, store.NewHousehold{Name: "Cabin", Timezone: "UTC"}))
	noErr(t, f.s.AddMember(f.ctx, f.owner, other.ID, f.m.UserID, store.RoleMember))
	elsewhere := must(f.s.CreateChore(f.ctx, f.owner, other.ID, in))

	noErr(t, f.s.ChangeRole(f.ctx, f.owner, f.hid, f.m.UserID, store.RoleGuest))
	got := must(f.s.Chore(f.ctx, f.owner, f.hid, c.ID))
	if len(got.Assignees) != 1 || got.Assignees[0] != f.owner.UserID {
		t.Fatalf("assignees = %v, want the owner only", got.Assignees)
	}
	if got := must(f.s.Chore(f.ctx, f.owner, other.ID, elsewhere.ID)); len(got.Assignees) != 1 {
		t.Fatalf("lost the assignment in another household: %v", got.Assignees)
	}
}

func TestTimeZoneChangeMovesInstants(t *testing.T) {
	f := newMD(t)
	set := func(zone string) {
		must(f.s.UpdateHousehold(f.ctx, f.owner, f.hid, store.HouseholdUpdate{Timezone: &zone}))
	}
	at := func(zone string, y int, m time.Month, d int) time.Time {
		loc := must(time.LoadLocation(zone))
		return time.Date(y, m, d, 0, 0, 0, 0, loc).UTC()
	}
	set("Europe/Berlin")
	c := must(f.s.SnoozeChore(f.ctx, f.owner, f.hid, f.chore.ID, schedule.Date{Year: 2026, Month: 11, Day: 25}))
	other := must(f.s.CreateChore(f.ctx, f.owner, f.hid, choreIn("Paused")))
	must(f.s.SetChorePause(f.ctx, f.owner, f.hid, other.ID, at("Europe/Berlin", 2026, 12, 1), false))
	link := must(f.s.CreateMarkDone(f.ctx, store.MarkDoneLink{ChoreID: c.ID, OccurrenceDue: c.NextDue, UserID: f.m.UserID, ExpiresAt: f.now.Add(time.Hour)}))
	done, _, err := f.s.CompleteChoreAuto(f.ctx, f.owner, f.hid, other.ID, "", store.SourceApp, "")
	noErr(t, err)

	const ny = "America/New_York"
	set(ny)
	got := must(f.s.Chore(f.ctx, f.owner, f.hid, c.ID))
	if got.DueDate != "2026-11-25" || !got.NextDue.Equal(at(ny, 2026, 11, 25)) {
		t.Errorf("due %s at %s", got.DueDate, got.NextDue)
	}
	if got := must(f.s.Chore(f.ctx, f.owner, f.hid, other.ID)); !got.PausedUntil.Equal(at(ny, 2026, 12, 1)) {
		t.Errorf("paused until %s", got.PausedUntil)
	}
	// An undo restores the date, at midnight in the new zone.
	back := must(f.s.RevertChoreCompletion(f.ctx, f.owner, f.hid, other.ID, done.ID))
	d := must(schedule.ParseDate(back.DueDate))
	if !back.NextDue.Equal(at(ny, d.Year, d.Month, d.Day)) {
		t.Errorf("undone: due %s at %s", back.DueDate, back.NextDue)
	}
	// A mark-done link sent before the change still completes its occurrence.
	if _, err := f.s.ConsumeMarkDone(f.ctx, link); err != nil {
		t.Errorf("mark-done link after the change: %v", err)
	}
}

func TestUpdateChoreRefusesStaleEdit(t *testing.T) {
	f := newMD(t)
	old := must(f.s.Chore(f.ctx, f.owner, f.hid, f.chore.ID))
	in := choreIn("Renamed")
	in.DueDate, in.NextDue, in.BasedOn = old.DueDate, old.NextDue, &old
	_, moved, err := f.s.CompleteChoreAuto(f.ctx, f.m, f.hid, f.chore.ID, "", store.SourceApp, "")
	noErr(t, err)
	_, err = f.s.UpdateChore(f.ctx, f.owner, f.hid, f.chore.ID, in)
	is(t, err, store.ErrStale)
	is(t, err, store.ErrConflict)
	if got := must(f.s.Chore(f.ctx, f.owner, f.hid, f.chore.ID)); got.DueDate != moved.DueDate || got.Name == "Renamed" {
		t.Fatalf("the stale edit was written: %+v", got)
	}
	in.DueDate, in.NextDue, in.BasedOn = moved.DueDate, moved.NextDue, &moved
	if got := must(f.s.UpdateChore(f.ctx, f.owner, f.hid, f.chore.ID, in)); got.Name != "Renamed" || got.DueDate != moved.DueDate {
		t.Fatalf("edit from the current chore: %+v", got)
	}
}

// Undone completions count towards the limit an import checks, and make room first.
func TestRetentionCountsUndoneCompletions(t *testing.T) {
	f := newMD(t)
	noErr(t, f.s.UpdateInstanceSettings(f.ctx, store.SettingsUpdate{Limits: map[string]int{string(limits.CompletionsPerChore): 3}}))
	complete := func(note string) string {
		f.advance(time.Minute)
		c, _, err := f.s.CompleteChoreAuto(f.ctx, f.m, f.hid, f.chore.ID, note, store.SourceApp, "")
		noErr(t, err)
		return c.ID
	}
	for i := range 3 {
		complete(fmt.Sprintf("n%d", i))
	}
	must(f.s.RevertChoreCompletion(f.ctx, f.m, f.hid, f.chore.ID, complete("undone")))
	complete("n3")
	var notes []string
	for _, c := range must(f.s.ListCompletions(f.ctx, f.m, f.hid, f.chore.ID, 100)) {
		notes = append(notes, c.Note)
	}
	if fmt.Sprint(notes) != "[n3 n2 n1]" {
		t.Fatalf("kept %v", notes)
	}
}
