package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/db"
	"github.com/NexusBetweenVoids/gunkly/internal/schedule"
)

// HouseholdUpdate changes household settings; nil fields are unchanged.
// QuietHours set to a pointer to nil clears quiet hours.
type HouseholdUpdate struct {
	Name       *string
	Timezone   *string
	QuietHours **QuietHours
	// DefaultReminderPreset is the household default ("" = none); the caller
	// validates the name against the scheduler's presets.
	DefaultReminderPreset *string
	// AreasEnabled switches the areas feature on or off. Areas and the
	// chores' area links are kept when it is off.
	AreasEnabled *bool
	// StarterAreas (already translated by the caller) are created when the
	// household has no areas yet; otherwise they are ignored.
	StarterAreas []string
}

// QuietHours are minutes after local midnight; End may be before Start
// (overnight).
type QuietHours struct {
	StartMin int
	EndMin   int
}

func (q *QuietHours) valid() bool {
	return q.StartMin >= 0 && q.StartMin <= 1439 && q.EndMin >= 0 && q.EndMin <= 1439 && q.StartMin != q.EndMin
}

// UpdateHousehold changes household settings. Owner only.
func (s *Store) UpdateHousehold(ctx context.Context, a Actor, householdID string, u HouseholdUpdate) (Household, error) {
	if u.Name != nil && strings.TrimSpace(*u.Name) == "" {
		return Household{}, ErrInvalid
	}
	if u.Timezone != nil {
		if _, err := time.LoadLocation(*u.Timezone); err != nil || *u.Timezone == "" || *u.Timezone == "Local" {
			return Household{}, ErrInvalid
		}
	}
	if u.QuietHours != nil && *u.QuietHours != nil && !(*u.QuietHours).valid() {
		return Household{}, ErrInvalid
	}
	if u.DefaultReminderPreset != nil && len(*u.DefaultReminderPreset) > 32 {
		return Household{}, ErrInvalid
	}
	var h Household
	err := s.manage(ctx, a, householdID, RoleOwner, func(t *tx, _ Role) error {
		if u.Name != nil {
			if err := t.execOne(ctx, "UPDATE households SET name = ? WHERE id = ?", strings.TrimSpace(*u.Name), householdID); err != nil {
				return err
			}
		}
		if u.Timezone != nil {
			if err := t.changeZone(ctx, householdID, *u.Timezone); err != nil {
				return err
			}
		}
		if u.DefaultReminderPreset != nil {
			if err := t.execOne(ctx, "UPDATE households SET default_reminder_preset = ? WHERE id = ?", *u.DefaultReminderPreset, householdID); err != nil {
				return err
			}
		}
		if u.AreasEnabled != nil {
			if err := t.execOne(ctx, "UPDATE households SET areas_enabled = ? WHERE id = ?", *u.AreasEnabled, householdID); err != nil {
				return err
			}
		}
		if len(u.StarterAreas) > 0 {
			var n int
			if err := t.queryRow(ctx, "SELECT count(*) FROM areas WHERE household_id = ?", householdID).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				if err := t.insertAreas(ctx, householdID, u.StarterAreas, s.nowMS()); err != nil {
					return err
				}
			}
		}
		if u.QuietHours != nil {
			var start, end any
			if q := *u.QuietHours; q != nil {
				start, end = q.StartMin, q.EndMin
			}
			if err := t.execOne(ctx, "UPDATE households SET quiet_start_min = ?, quiet_end_min = ? WHERE id = ?", start, end, householdID); err != nil {
				return err
			}
		}
		var err error
		h, err = scanHousehold(t.queryRow(ctx, `SELECT `+householdCols+`
			FROM households h JOIN memberships m ON m.household_id = h.id AND m.user_id = ? WHERE h.id = ?`, a.UserID, householdID))
		return err
	})
	return h, err
}

// changeZone sets the household's time zone. Chores are due, and pauses end, at
// local midnight, so the stored instants move with the zone; the dates stay.
// Mark-done links keep working: they follow their occurrence.
func (t *tx) changeZone(ctx context.Context, householdID, zone string) error {
	var old string
	if err := t.queryRow(ctx, "SELECT timezone FROM households WHERE id = ?", householdID).Scan(&old); err != nil {
		return notFound(err)
	}
	if old == zone {
		return nil
	}
	from, err := time.LoadLocation(old)
	if err != nil {
		return err
	}
	to, err := time.LoadLocation(zone)
	if err != nil {
		return err
	}
	if err := t.execOne(ctx, "UPDATE households SET timezone = ? WHERE id = ?", zone, householdID); err != nil {
		return err
	}
	type row struct {
		id, due     string
		next, pause sql.NullInt64
	}
	q := "SELECT id, due_date, next_due, paused_until FROM chores WHERE household_id = ? ORDER BY id"
	if t.d == db.Postgres {
		q += " FOR UPDATE" // see lockChore
	}
	var chores []row
	err = func() error {
		rows, err := t.query(ctx, q, householdID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.due, &r.next, &r.pause); err != nil {
				return err
			}
			chores = append(chores, r)
		}
		return rows.Err()
	}()
	if err != nil {
		return err
	}
	for _, r := range chores {
		next, pause := r.next, r.pause
		if d, err := schedule.ParseDate(r.due); err == nil && next.Valid {
			next.Int64 = OccurrenceInstant(d, to).UnixMilli()
		}
		if pause.Valid {
			pause.Int64 = OccurrenceInstant(schedule.DateOf(time.UnixMilli(pause.Int64), from), to).UnixMilli()
		}
		if next == r.next && pause == r.pause {
			continue
		}
		if _, err := t.exec(ctx, "UPDATE chores SET next_due = ?, paused_until = ? WHERE id = ?", next, pause, r.id); err != nil {
			return err
		}
		if _, err := t.exec(ctx, "UPDATE mark_done_tokens SET occurrence_due = ? WHERE chore_id = ? AND occurrence_due = ?", next, r.id, r.next); err != nil {
			return err
		}
	}
	return nil
}
