package store

import "context"

// Helpers only the tests use; the app goes through the paths they wrap.

// RevertCompletion marks a completion reverted (kept for the audit trail).
// Member or owner. If it is the chore's latest active completion, the chore's
// previous due date is restored (and a one-off chore is un-archived).
// ErrConflict if already reverted.
func (s *Store) RevertCompletion(ctx context.Context, a Actor, householdID, completionID string) error {
	return s.write(ctx, a, householdID, RoleMember, func(t *tx, _ Role) error {
		return t.revertCompletion(ctx, householdID, completionID, a.UserID, s.nowMS())
	})
}

// ListHouseholdDeliveries is the household's delivery log: deliveries to its
// household channels plus the actor's own. Member or owner.
func (s *Store) ListHouseholdDeliveries(ctx context.Context, a Actor, householdID string, limit int) ([]Delivery, error) {
	return s.ListHouseholdDeliveriesPage(ctx, a, householdID, DeliveryPage{Limit: limit})
}
