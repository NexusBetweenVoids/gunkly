-- Household channels and webhooks remember who added them. When that person
-- leaves the household, is removed, or loses the role needed to manage them,
-- they are paused for the owners to review (review_at set): a paused channel
-- sends nothing and its mark-done links stop working; a paused webhook is
-- switched off. Their open invites are revoked at the same moment.
ALTER TABLE notification_channels ADD COLUMN created_by TEXT REFERENCES users (id) ON DELETE SET NULL;
ALTER TABLE notification_channels ADD COLUMN review_at BIGINT;
ALTER TABLE webhooks ADD COLUMN review_at BIGINT;

-- Earlier channels: take the creator from the activity log where it is still there.
UPDATE notification_channels SET created_by = (
    SELECT a.actor_user_id FROM audit_log a
    WHERE a.event = 'channel_create' AND a.household_id = notification_channels.household_id
      AND a.meta LIKE '%"' || notification_channels.id || '"%'
    ORDER BY a.created_at LIMIT 1)
WHERE scope = 'household';

-- People who already left before this version.
UPDATE notification_channels SET review_at = updated_at
WHERE scope = 'household' AND created_by IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM memberships m WHERE m.household_id = notification_channels.household_id
      AND m.user_id = notification_channels.created_by AND m.role IN ('owner', 'member'));
UPDATE webhooks SET review_at = updated_at, active = FALSE
WHERE created_by IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM memberships m WHERE m.household_id = webhooks.household_id
      AND m.user_id = webhooks.created_by AND m.role = 'owner');
UPDATE invites SET revoked_at = created_at
WHERE revoked_at IS NULL AND created_by IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM memberships m WHERE m.household_id = invites.household_id
      AND m.user_id = invites.created_by AND m.role = 'owner');
