package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/jackc/pgx/v5"
)

type ServerInvite struct {
	Code      string     `json:"code"`
	ServerID  string     `json:"serverId"`
	CreatedBy *string    `json:"createdBy,omitempty"`
	MaxUses   int        `json:"maxUses"`
	Uses      int        `json:"uses"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	RevokedAt *time.Time `json:"revokedAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

type InvitePreview struct {
	Code      string     `json:"code"`
	Server    Server     `json:"server"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	MaxUses   int        `json:"maxUses"`
	Uses      int        `json:"uses"`
}

func randomInviteCode() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// CreateServerInvite creates a shareable invite link code for serverID.
func (s *Store) CreateServerInvite(ctx context.Context, serverID, createdBy string, maxUses int, expiresAt *time.Time) (*ServerInvite, error) {
	code, err := randomInviteCode()
	if err != nil {
		return nil, err
	}
	if maxUses < 0 {
		maxUses = 0
	}
	var inv ServerInvite
	err = s.DB.QueryRow(ctx, `INSERT INTO server_invites (code, server_id, created_by, max_uses, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING code, server_id, created_by, max_uses, uses, expires_at, revoked_at, created_at`,
		code, serverID, createdBy, maxUses, expiresAt).
		Scan(&inv.Code, &inv.ServerID, &inv.CreatedBy, &inv.MaxUses, &inv.Uses, &inv.ExpiresAt, &inv.RevokedAt, &inv.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

// ServerInvites returns active (non-revoked, non-expired, non-exhausted) invites
// for serverID, newest first.
func (s *Store) ServerInvites(ctx context.Context, serverID string) ([]ServerInvite, error) {
	rows, err := s.DB.Query(ctx, `SELECT code, server_id, created_by, max_uses, uses, expires_at, revoked_at, created_at
		FROM server_invites
		WHERE server_id = $1 AND revoked_at IS NULL
			AND (expires_at IS NULL OR expires_at > now())
			AND (max_uses = 0 OR uses < max_uses)
		ORDER BY created_at DESC LIMIT 100`, serverID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ServerInvite, error) {
		var inv ServerInvite
		err := r.Scan(&inv.Code, &inv.ServerID, &inv.CreatedBy, &inv.MaxUses, &inv.Uses, &inv.ExpiresAt, &inv.RevokedAt, &inv.CreatedAt)
		return inv, err
	})
}

// RevokeServerInvite marks an invite revoked so it can no longer be redeemed.
func (s *Store) RevokeServerInvite(ctx context.Context, serverID, code string) error {
	t, err := s.DB.Exec(ctx, `UPDATE server_invites SET revoked_at = now()
		WHERE server_id = $1 AND code = $2 AND revoked_at IS NULL`, serverID, code)
	if err == nil && t.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// ServerInvitePreview returns metadata for an active invite code.
func (s *Store) ServerInvitePreview(ctx context.Context, code, userID string) (*InvitePreview, error) {
	var p InvitePreview
	err := s.DB.QueryRow(ctx, `SELECT i.code, i.expires_at, i.max_uses, i.uses, `+serverColumns+`
		FROM server_invites i
		JOIN servers s ON s.id = i.server_id
		LEFT JOIN server_members me ON me.server_id = s.id AND me.user_id = $1
		WHERE i.code = $2 AND i.revoked_at IS NULL
			AND (i.expires_at IS NULL OR i.expires_at > now())
			AND (i.max_uses = 0 OR i.uses < i.max_uses)`, userID, code).
		Scan(&p.Code, &p.ExpiresAt, &p.MaxUses, &p.Uses,
			&p.Server.ID, &p.Server.OrganisationID, &p.Server.Name, &p.Server.Description, &p.Server.Open,
			&p.Server.Approval, &p.Server.CreatedAt, &p.Server.Members, &p.Server.Role,
			&p.Server.Requested, &p.Server.Requests, &p.Server.Notify)
	if err != nil {
		return nil, notFound(err)
	}
	return &p, nil
}

// RedeemServerInvite joins userID to the invite's server if the invite is valid
// and belongs to orgID, returning the server ID.
func (s *Store) RedeemServerInvite(ctx context.Context, code, userID, orgID string) (string, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var serverID, serverOrgID string
	var maxUses, uses int
	var expiresAt, revokedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT i.server_id, s.organisation_id, i.max_uses, i.uses, i.expires_at, i.revoked_at
		FROM server_invites i
		JOIN servers s ON s.id = i.server_id
		WHERE i.code = $1 FOR UPDATE`, code).
		Scan(&serverID, &serverOrgID, &maxUses, &uses, &expiresAt, &revokedAt)
	if err != nil {
		return "", notFound(err)
	}
	if revokedAt != nil || (expiresAt != nil && !expiresAt.After(time.Now())) || (maxUses > 0 && uses >= maxUses) {
		return "", ErrNotFound
	}
	if serverOrgID != orgID {
		return "", ErrForbidden
	}

	var already bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM server_members WHERE server_id = $1 AND user_id = $2)`,
		serverID, userID).Scan(&already); err != nil {
		return "", err
	}
	if already {
		return serverID, tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO server_members (server_id, user_id, role)
		VALUES ($1, $2, 'member') ON CONFLICT DO NOTHING`, serverID, userID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM server_join_requests WHERE server_id = $1 AND user_id = $2`,
		serverID, userID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE server_invites SET uses = uses + 1 WHERE code = $1`, code); err != nil {
		return "", err
	}
	return serverID, tx.Commit(ctx)
}
