package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

// ── Notifications (the bell) ────────────────────────────────────────────

// Notification: one of someone's notifications.
type Notification struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"` // message, mention, reply, reaction
	Tag       string          `json:"tag"`
	Data      json.RawMessage `json:"data"`
	Count     int             `json:"count"`
	CreatedAt time.Time       `json:"createdAt"`
	ReadAt    *time.Time      `json:"readAt,omitempty"`
}

// NewNotification: one to add for each of UserIDs.
type NewNotification struct {
	UserIDs   []string
	Kind, Tag string
	ActorID   string
	MessageID string
	Emoji     string
	Data      json.RawMessage
}

// AddNotifications adds n for each of its people. New messages in a chat
// are one notification each: the latest, unread again, with how many.
func (s *Store) AddNotifications(ctx context.Context, n NewNotification) error {
	if len(n.UserIDs) == 0 {
		return nil
	}
	if n.Kind == "message" {
		_, err := s.DB.Exec(ctx, `INSERT INTO notifications (user_id, kind, tag, actor_id, message_id, data)
			SELECT u, 'message', $2, nullif($3, '')::uuid, nullif($4, '')::uuid, $5 FROM unnest($1::uuid[]) u
			ON CONFLICT (user_id, tag) WHERE kind = 'message' DO UPDATE SET actor_id = excluded.actor_id,
				message_id = excluded.message_id, data = excluded.data, created_at = now(),
				count = CASE WHEN notifications.read_at IS NULL THEN notifications.count + 1 ELSE 1 END, read_at = NULL`,
			n.UserIDs, n.Tag, n.ActorID, n.MessageID, n.Data)
		return err
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO notifications (user_id, kind, tag, actor_id, message_id, emoji, data)
		SELECT u, $2, $3, nullif($4, '')::uuid, nullif($5, '')::uuid, $6, $7 FROM unnest($1::uuid[]) u`,
		n.UserIDs, n.Kind, n.Tag, n.ActorID, n.MessageID, n.Emoji, n.Data)
	return err
}

// RemoveReactionNotification: a reaction taken back isn't news any more.
func (s *Store) RemoveReactionNotification(ctx context.Context, messageID, actorID, emoji string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM notifications WHERE kind = 'reaction' AND message_id = $1 AND actor_id = $2 AND emoji = $3`,
		messageID, actorID, emoji)
	return err
}

// Notifications: userID's latest (up to limit), newest first.
func (s *Store) Notifications(ctx context.Context, userID string, limit int) ([]Notification, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, kind, tag, data, count, created_at, read_at FROM notifications
		WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Notification, error) {
		var n Notification
		err := r.Scan(&n.ID, &n.Kind, &n.Tag, &n.Data, &n.Count, &n.CreatedAt, &n.ReadAt)
		return n, err
	})
}

// ReadNotifications: all of userID's, or those about tag (a chat they've
// opened), have been seen.
func (s *Store) ReadNotifications(ctx context.Context, userID, tag string) error {
	_, err := s.DB.Exec(ctx, `UPDATE notifications SET read_at = now() WHERE user_id = $1 AND read_at IS NULL
		AND ($2 = '' OR tag = $2)`, userID, tag)
	return err
}

// ClearNotifications: all of userID's, gone.
func (s *Store) ClearNotifications(ctx context.Context, userID string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM notifications WHERE user_id = $1`, userID)
	return err
}
