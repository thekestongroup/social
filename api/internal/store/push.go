package store

import (
	"context"
	"time"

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

// PushTargets: the devices of userIDs (all of them: whether something's been
// seen already is up to the caller, e.g. UnreadBy for a chat's messages).
func (s *Store) PushTargets(ctx context.Context, userIDs []string) ([]PushSubscription, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT endpoint, user_id::text, p256dh, auth FROM push_subscriptions
		WHERE user_id = ANY($1::uuid[])`, userIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PushSubscription, error) {
		var p PushSubscription
		err := r.Scan(&p.Endpoint, &p.UserID, &p.P256dh, &p.Auth)
		return p, err
	})
}

// UnreadBy: those of userIDs who haven't read chatID up to at (a message sent
// then): the ones still to be told about it.
func (s *Store) UnreadBy(ctx context.Context, chatID string, at time.Time, userIDs []string) ([]string, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT user_id::text FROM chat_members
		WHERE chat_id = $1 AND user_id = ANY($2::uuid[]) AND read_at < $3`, chatID, userIDs, at)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
