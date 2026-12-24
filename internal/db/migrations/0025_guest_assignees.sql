-- Guests cannot be assigned chores, but a member made a guest used to keep the
-- ones that take no turns, which then could not be edited.
DELETE FROM chore_assignees WHERE EXISTS (
    SELECT 1 FROM chores c JOIN memberships m ON m.household_id = c.household_id
    WHERE c.id = chore_assignees.chore_id AND m.user_id = chore_assignees.user_id AND m.role = 'guest');
