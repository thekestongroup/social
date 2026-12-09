package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ── Notifications (Web Push) ────────────────────────────────────────────

// PushSubscription: a device someone's turned notifications on for.
type PushSubscription struct {
	Endpoint string
	UserID   string
	P256dh   string
	Auth     string
}

// SavePush: notifications on for this device (for userID: a device moves to
// whoever turned them on last).
func (s *Store) SavePush(ctx context.Context, p PushSubscription) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO push_subscriptions (endpoint, user_id, p256dh, auth) VALUES ($1, $2, $3, $4)
		ON CONFLICT (endpoint) DO UPDATE SET user_id = $2, p256dh = $3, auth = $4, created_at = now()`,
		p.Endpoint, p.UserID, p.P256dh, p.Auth)
	return err
}

// DeletePush: notifications off for this device (userID's, if given).
func (s *Store) DeletePush(ctx context.Context, endpoint, userID string) error {
	if userID == "" {
		_, err := s.DB.Exec(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint)
		return err
	}
	_, err := s.DB.Exec(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1 AND user_id = $2`, endpoint, userID)
	return err
}

// PushTargets: the devices of those of userIDs who aren't using Keston
// Social right now (it's open, and not away, on a device of theirs: they'll
// see it there).
func (s *Store) PushTargets(ctx context.Context, userIDs []string) ([]PushSubscription, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT p.endpoint, p.user_id::text, p.p256dh, p.auth FROM push_subscriptions p
		JOIN users u ON u.id = p.user_id
		WHERE p.user_id = ANY($1::uuid[]) AND NOT (coalesce(u.online_until > now(), false) AND coalesce(u.used_until > now(), false))`, userIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PushSubscription, error) {
		var p PushSubscription
		err := r.Scan(&p.Endpoint, &p.UserID, &p.P256dh, &p.Auth)
		return p, err
	})
}
