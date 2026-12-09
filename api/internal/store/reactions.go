package store

import "context"

// ── Reactions: emoji on messages and posts ──────────────────────────────

// Reaction: one emoji on something, how many used it, and whether the
// viewer did.
type Reaction struct {
	Emoji string `json:"emoji"`
	Count int    `json:"count"`
	Mine  bool   `json:"mine"`
}

// ReactionsOn: what's reacted to (its table is <on>_reactions, keyed by
// <on>_id).
type ReactionsOn string

const (
	OnMessages ReactionsOn = "message"
	OnPosts    ReactionsOn = "post"
)

// MaxReactionKinds: different emoji on one thing.
const MaxReactionKinds = 20

// Reactions on these, for viewer, each in the order its emoji was first used.
func (s *Store) Reactions(ctx context.Context, on ReactionsOn, ids []string, viewer string) (map[string][]Reaction, error) {
	out := map[string][]Reaction{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT `+string(on)+`_id::text, emoji, count(*), bool_or(user_id = $2)
		FROM `+string(on)+`_reactions WHERE `+string(on)+`_id = ANY($1::uuid[])
		GROUP BY 1, emoji ORDER BY min(created_at)`, ids, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var r Reaction
		if err := rows.Scan(&id, &r.Emoji, &r.Count, &r.Mine); err != nil {
			return nil, err
		}
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// FavouriteReactions: the emoji userID reacts with most, most first.
func (s *Store) FavouriteReactions(ctx context.Context, userID string, n int) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT emoji FROM (
			SELECT emoji, created_at FROM message_reactions WHERE user_id = $1
			UNION ALL SELECT emoji, created_at FROM post_reactions WHERE user_id = $1
		) r GROUP BY emoji ORDER BY count(*) DESC, max(created_at) DESC LIMIT $2`, userID, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// React adds (on) or takes away userID's emoji on id. Adding a new kind
// past MaxReactionKinds does nothing (ErrTooMany).
func (s *Store) React(ctx context.Context, on ReactionsOn, id, userID, emoji string, add bool) error {
	t, col := string(on)+"_reactions", string(on)+"_id"
	if !add {
		_, err := s.DB.Exec(ctx, `DELETE FROM `+t+` WHERE `+col+` = $1 AND user_id = $2 AND emoji = $3`, id, userID, emoji)
		return err
	}
	tag, err := s.DB.Exec(ctx, `INSERT INTO `+t+` (`+col+`, user_id, emoji)
		SELECT $1, $2, $3 WHERE EXISTS (SELECT 1 FROM `+t+` WHERE `+col+` = $1 AND emoji = $3)
			OR (SELECT count(DISTINCT emoji) FROM `+t+` WHERE `+col+` = $1) < $4
		ON CONFLICT DO NOTHING`, id, userID, emoji, MaxReactionKinds)
	if err == nil && tag.RowsAffected() == 0 {
		var had bool
		_ = s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+t+` WHERE `+col+` = $1 AND user_id = $2 AND emoji = $3)`,
			id, userID, emoji).Scan(&had)
		if !had {
			return ErrTooMany
		}
	}
	return err
}
