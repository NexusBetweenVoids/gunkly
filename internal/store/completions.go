package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/ids"
	"github.com/NexusBetweenVoids/gunkly/internal/limits"
	"github.com/NexusBetweenVoids/gunkly/internal/schedule"
)

// Completion sources.
const (
	SourceApp          = "app"
	SourceMarkDoneLink = "mark_done_link"
	SourceAPIToken     = "api_token"
	SourceOAuth        = "oauth"  // an MCP client signed in with OAuth; TokenID is the grant id
	SourceImport       = "import" // history brought in by a data import; never created by a request
)

// Completion is one entry in a chore's history.
type Completion struct {
	ID          string
	ChoreID     string
	UserID      string // "" = deleted user or household channel
	CompletedAt time.Time
	Source      string
	TokenID     string
	Via         string // history only: name of the connected app behind an "oauth" completion, "" if unknown or purged
	Note        string
	RevertedAt  time.Time
}

// CompletionInput records a completion. NextDue/DueDate are the chore's new
// occurrence, computed by the caller with internal/schedule (ignored for
// one-off chores, which are archived instead).
type CompletionInput struct {
	CompletedAt time.Time
	Source      string
	TokenID     string
	Note        string
	NextDue     time.Time
	DueDate     string
}

// CompleteChore records a completion by the actor and advances the chore.
// Member or owner (guests cannot complete). Archived chores are ErrConflict.
// Outstanding mark-done links for the chore are invalidated.
func (s *Store) CompleteChore(ctx context.Context, a Actor, householdID, choreID string, in CompletionInput) (Completion, error) {
	if in.Source != SourceApp && in.Source != SourceMarkDoneLink && in.Source != SourceAPIToken && in.Source != SourceOAuth || in.CompletedAt.IsZero() || len(in.Note) > 2000 {
		return Completion{}, ErrInvalid
	}
	var c Completion
	err := s.write(ctx, a, householdID, RoleMember, func(t *tx, _ Role) error {
		var err error
		c, err = t.complete(ctx, householdID, choreID, a.UserID, in, s.nowMS())
		return err
	})
	if err != nil {
		return Completion{}, err
	}
	return c, nil
}

// complete records a completion by userID ("" = household channel) and
// advances the chore, inside t. The caller has authorized the completion.
func (t *tx) complete(ctx context.Context, householdID, choreID, userID string, in CompletionInput, now int64) (Completion, error) {
	c := Completion{ID: ids.New(), ChoreID: choreID, UserID: userID, CompletedAt: in.CompletedAt.UTC().Truncate(time.Millisecond),
		Source: in.Source, TokenID: in.TokenID, Note: in.Note}
	var kind, dueDate, series, advance, turn string
	var next, archived sql.NullInt64
	var rotation bool
	err := t.queryRow(ctx, `SELECT kind, due_date, COALESCE(series_due, ''), next_due, archived_at, rotation, rotation_advance, COALESCE(turn_user_id, '')
		FROM chores WHERE id = ? AND household_id = ?`,
		choreID, householdID).Scan(&kind, &dueDate, &series, &next, &archived, &rotation, &advance, &turn)
	if err != nil {
		return Completion{}, notFound(err)
	}
	if archived.Valid {
		return Completion{}, ErrConflict
	}
	if _, err := t.exec(ctx, `INSERT INTO completions (id, chore_id, user_id, completed_at, source, token_id, note,
		prev_next_due, prev_due_date, prev_series_due, prev_turn_user_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, choreID, nullStr(userID), c.CompletedAt.UnixMilli(), in.Source, nullStr(in.TokenID), in.Note, next, dueDate, nullStr(series),
		nullStr(turn), now); err != nil {
		return Completion{}, err
	}
	if kind == KindOneOff {
		err = t.execOne(ctx, "UPDATE chores SET occurrence = occurrence + 1, archived_at = ?, updated_at = ? WHERE id = ? AND household_id = ?",
			now, now, choreID, householdID)
	} else {
		if _, perr := time.Parse(time.DateOnly, in.DueDate); perr != nil {
			return Completion{}, ErrInvalid
		}
		err = t.execOne(ctx, `UPDATE chores SET occurrence = occurrence + 1, next_due = ?, due_date = ?, series_due = NULL, skipped_from = NULL, skipped_series_due = NULL, updated_at = ?
			WHERE id = ? AND household_id = ?`,
			ms(in.NextDue), in.DueDate, now, choreID, householdID)
	}
	if err != nil {
		return Completion{}, err
	}
	if rotation && kind != KindOneOff {
		newTurn, err := t.advanceTurn(ctx, choreID, advance, turn, userID)
		if err != nil {
			return Completion{}, err
		}
		if _, err := t.exec(ctx, "UPDATE chores SET turn_user_id = ? WHERE id = ?", nullStr(newTurn), choreID); err != nil {
			return Completion{}, err
		}
	}
	if _, err = t.exec(ctx, "DELETE FROM mark_done_tokens WHERE chore_id = ?", choreID); err != nil {
		return Completion{}, err
	}
	if err := t.pruneCompletions(ctx, householdID, choreID); err != nil {
		return Completion{}, err
	}
	return c, t.emitWebhook(ctx, householdID, EventChoreCompleted, webhookEvent{choreID: choreID, completion: &c, actorID: userID}, now)
}

// effectiveLimit resolves a limit inside t the way limits.Service does (plan
// override, instance override, default), so store-internal enforcement
// follows the same configuration.
func (t *tx) effectiveLimit(ctx context.Context, k limits.Kind, householdID string) (int, error) {
	var raw string
	err := t.queryRow(ctx, "SELECT p.limits FROM households h JOIN plans p ON p.id = h.plan_id WHERE h.id = ?", householdID).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if err == nil {
		var plan map[string]int
		if json.Unmarshal([]byte(raw), &plan) == nil && plan[string(k)] > 0 {
			return plan[string(k)], nil
		}
	}
	var v string
	err = t.queryRow(ctx, "SELECT value FROM settings WHERE key = ?", settingLimitPrefix+string(k)).Scan(&v)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if n, perr := strconv.Atoi(v); err == nil && perr == nil && n > 0 {
		return n, nil
	}
	return limits.Defaults[k], nil
}

// pruneCompletions keeps the most recent CompletionsPerChore completions of a
// chore and deletes the rest (history retention): undone ones go first, then the
// oldest. Undone ones count, because an export carries them and an import accepts
// no more than the limit.
func (t *tx) pruneCompletions(ctx context.Context, householdID, choreID string) error {
	keep, err := t.effectiveLimit(ctx, limits.CompletionsPerChore, householdID)
	if err != nil {
		return err
	}
	_, err = t.exec(ctx, `DELETE FROM completions WHERE id IN (
		SELECT id FROM completions WHERE chore_id = ?
		ORDER BY CASE WHEN reverted_at IS NULL THEN 0 ELSE 1 END, completed_at DESC, id DESC LIMIT 1000000000 OFFSET ?)`, choreID, keep)
	return err
}

// ListCompletions returns a chore's history, newest first (limit <= 0 means 100).
func (s *Store) ListCompletions(ctx context.Context, a Actor, householdID, choreID string, limit int) ([]Completion, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	var out []Completion
	err := s.read(ctx, a, householdID, func(t *tx, _ Role) error {
		var n int
		if err := t.queryRow(ctx, "SELECT count(*) FROM chores WHERE id = ? AND household_id = ?", choreID, householdID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		rows, err := t.query(ctx, `SELECT id, COALESCE(user_id, ''), completed_at, source, COALESCE(token_id, ''), note, reverted_at
			FROM completions WHERE chore_id = ? ORDER BY completed_at DESC, id DESC LIMIT ?`, choreID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c := Completion{ChoreID: choreID}
			var at int64
			var rev sql.NullInt64
			if err := rows.Scan(&c.ID, &c.UserID, &at, &c.Source, &c.TokenID, &c.Note, &rev); err != nil {
				return err
			}
			c.CompletedAt, c.RevertedAt = time.UnixMilli(at).UTC(), fromMS(rev)
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// revertCompletion is RevertCompletion's body inside t, after authorization.
func (t *tx) revertCompletion(ctx context.Context, householdID, completionID, actorID string, now int64) error {
	var choreID, prevDueDate, kind string
	var prevNext, reverted sql.NullInt64
	var prevSeries, prevTurn sql.NullString
	// Lock first: a completion at the same moment must not be overwritten with the dates read before it.
	if err := t.queryRow(ctx, "SELECT chore_id FROM completions WHERE id = ?", completionID).Scan(&choreID); err != nil {
		return notFound(err)
	}
	if err := t.lockChore(ctx, householdID, choreID); err != nil {
		return err
	}
	err := t.queryRow(ctx, `SELECT c.prev_next_due, c.prev_due_date, c.prev_series_due, c.reverted_at, ch.kind, c.prev_turn_user_id
		FROM completions c JOIN chores ch ON ch.id = c.chore_id
		WHERE c.id = ? AND ch.household_id = ?`, completionID, householdID).Scan(&prevNext, &prevDueDate, &prevSeries, &reverted, &kind, &prevTurn)
	if err != nil {
		return notFound(err)
	}
	if reverted.Valid {
		return ErrConflict
	}
	var latest string
	if err := t.queryRow(ctx, `SELECT id FROM completions WHERE chore_id = ? AND reverted_at IS NULL
		ORDER BY created_at DESC, id DESC LIMIT 1`, choreID).Scan(&latest); err != nil {
		return err
	}
	var doneAt int64
	comp := Completion{ID: completionID, ChoreID: choreID, RevertedAt: time.UnixMilli(now).UTC()}
	if err := t.queryRow(ctx, "SELECT completed_at, source FROM completions WHERE id = ?", completionID).Scan(&doneAt, &comp.Source); err != nil {
		return err
	}
	comp.CompletedAt = time.UnixMilli(doneAt).UTC()
	if err := t.execOne(ctx, "UPDATE completions SET reverted_at = ? WHERE id = ?", now, completionID); err != nil {
		return err
	}
	if _, err := t.exec(ctx, "DELETE FROM mark_done_tokens WHERE chore_id = ?", choreID); err != nil {
		return err
	}
	if latest == completionID {
		var err error
		if kind == KindOneOff {
			err = t.execOne(ctx, "UPDATE chores SET occurrence = occurrence + 1, archived_at = NULL, updated_at = ? WHERE id = ? AND household_id = ?",
				now, choreID, householdID)
		} else {
			// The household's time zone may have changed since: midnight of the
			// restored date is worked out again.
			if d, perr := schedule.ParseDate(prevDueDate); perr == nil && prevNext.Valid {
				loc, lerr := t.zone(ctx, householdID)
				if lerr != nil {
					return lerr
				}
				prevNext.Int64 = OccurrenceInstant(d, loc).UnixMilli()
			}
			err = t.execOne(ctx, `UPDATE chores SET occurrence = occurrence + 1, next_due = ?, due_date = ?, series_due = ?, skipped_from = NULL, skipped_series_due = NULL, updated_at = ?
				WHERE id = ? AND household_id = ?`,
				prevNext, prevDueDate, prevSeries, now, choreID, householdID)
		}
		if err != nil {
			return err
		}
		if kind != KindOneOff && prevTurn.Valid {
			// Give the turn back, unless that person has left the rotation since.
			if _, err := t.exec(ctx, `UPDATE chores SET turn_user_id = ? WHERE id = ? AND rotation = TRUE
				AND EXISTS (SELECT 1 FROM chore_assignees WHERE chore_id = ? AND user_id = ?)`,
				prevTurn.String, choreID, choreID, prevTurn.String); err != nil {
				return err
			}
		}
	}
	return t.emitWebhook(ctx, householdID, EventChoreCompletionRevert, webhookEvent{choreID: choreID, completion: &comp, actorID: actorID}, now)
}
