package store

import "context"

// Block or unblock target on behalf of blocker. Blocking also removes any
// mutual or one-way follows between the two accounts.
func (s *Store) Block(ctx context.Context, blocker, blocked string, on bool) error {
	if !on {
		_, err := s.DB.Exec(ctx, `DELETE FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2`, blocker, blocked)
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO user_blocks (blocker_id, blocked_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		blocker, blocked); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM follows WHERE (follower_id = $1 AND followee_id = $2) OR (follower_id = $2 AND followee_id = $1)`,
		blocker, blocked); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// BlockedBetween reports whether either account has blocked the other.
func (s *Store) BlockedBetween(ctx context.Context, a, b string) (bool, error) {
	if a == "" || b == "" || a == b {
		return false, nil
	}
	var blocked bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM user_blocks WHERE (blocker_id = $1 AND blocked_id = $2) OR (blocker_id = $2 AND blocked_id = $1)
	)`, a, b).Scan(&blocked)
	return blocked, err
}

// BlockedBy reports whether blocker has blocked blocked.
func (s *Store) BlockedBy(ctx context.Context, blocker, blocked string) (bool, error) {
	if blocker == "" || blocked == "" || blocker == blocked {
		return false, nil
	}
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2
	)`, blocker, blocked).Scan(&ok)
	return ok, err
}

// BlockedUsers lists everyone me has blocked, most recent first.
func (s *Store) BlockedUsers(ctx context.Context, me string) ([]User, error) {
	return scanUsers(s.DB.Query(ctx, `SELECT `+userColumns+`
		FROM user_blocks b
		JOIN users u ON u.id = b.blocked_id
		JOIN organisations o ON o.id = u.organisation_id
		WHERE b.blocker_id = $1
		ORDER BY b.created_at DESC`, me))
}
