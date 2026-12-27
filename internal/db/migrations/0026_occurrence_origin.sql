-- What a chore's current due date came from.
-- series_due: the date the fixed schedule gave, while a snooze has the chore on
-- another one; later dates are counted from it. NULL = due_date itself.
-- skipped_from, skipped_series_due: due_date and series_due before a skip, while
-- the skip can still be undone.
-- occurrence: counted up whenever the due date is moved or the chore is done, so
-- that a request can name the occurrence it means (the date can stay the same).
ALTER TABLE chores ADD COLUMN occurrence INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chores ADD COLUMN series_due TEXT;
ALTER TABLE chores ADD COLUMN skipped_from TEXT;
ALTER TABLE chores ADD COLUMN skipped_series_due TEXT;
ALTER TABLE completions ADD COLUMN prev_series_due TEXT;
