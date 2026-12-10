package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// ── Servers (groups with channels) ──────────────────────────────────────

type Server struct {
	ID             string `json:"id"`
	OrganisationID string `json:"organisationId"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	// Listed for everyone in the organisation.
	Open bool `json:"open"`
	// Joining needs an owner or admin's approval (open servers only).
	Approval bool `json:"approval"`
	Members  int  `json:"members"`
	// The viewer has asked to join and is waiting.
	Requested bool `json:"requested"`
	// For its owner and admins: how many are waiting.
	Requests int `json:"requests,omitempty"`
	// The viewer's role: "owner", "admin", "member", or "" (not in it).
	Role string `json:"role"`
	// What the viewer's told about (members): all, mentions or none.
	Notify    string    `json:"notify,omitempty"`
	Channels  []Channel `json:"channels,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type Channel struct {
	ID       string `json:"id"`
	ServerID string `json:"serverId"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

const serverColumns = `s.id, s.organisation_id, s.name, s.description, s.open, s.approval, s.created_at,
	(SELECT count(*) FROM server_members x WHERE x.server_id = s.id), coalesce(me.role, ''),
	EXISTS (SELECT 1 FROM server_join_requests q WHERE q.server_id = s.id AND q.user_id = $1),
	CASE WHEN me.role IN ('owner', 'admin') THEN (SELECT count(*) FROM server_join_requests q WHERE q.server_id = s.id) ELSE 0 END,
	coalesce(me.notify, '')`

func scanServers(rows pgx.Rows, err error) ([]Server, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Server, error) {
		var s Server
		err := r.Scan(&s.ID, &s.OrganisationID, &s.Name, &s.Description, &s.Open, &s.Approval, &s.CreatedAt, &s.Members, &s.Role,
			&s.Requested, &s.Requests, &s.Notify)
		return s, err
	})
}

// CreateServer makes a server in orgID, owned by its creator, with a
// "general" channel.
func (s *Store) CreateServer(ctx context.Context, orgID, creator, name, description string, open, approval bool) (string, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO servers (organisation_id, name, description, open, approval, created_by)
		VALUES ($1, $2, $3, $4, $5 AND $4, $6) RETURNING id`, orgID, name, description, open, approval, creator).Scan(&id); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO server_members (server_id, user_id, role) VALUES ($1, $2, 'owner')`,
		id, creator); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO channels (server_id, name) VALUES ($1, 'general')`, id); err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

// MyServers: the servers userID is in.
func (s *Store) MyServers(ctx context.Context, userID string) ([]Server, error) {
	return scanServers(s.DB.Query(ctx, `SELECT `+serverColumns+` FROM servers s
		JOIN server_members me ON me.server_id = s.id AND me.user_id = $1 ORDER BY s.name`, userID))
}

// OpenServers: servers in orgID anyone there may join, that userID isn't in.
func (s *Store) OpenServers(ctx context.Context, userID, orgID, q string) ([]Server, error) {
	return scanServers(s.DB.Query(ctx, `SELECT `+serverColumns+` FROM servers s
		LEFT JOIN server_members me ON me.server_id = s.id AND me.user_id = $1
		WHERE s.organisation_id = $2 AND s.open AND me.user_id IS NULL
			AND ($3 = '' OR lower(s.name) LIKE '%' || lower($3) || '%')
		ORDER BY (SELECT count(*) FROM server_members x WHERE x.server_id = s.id) DESC LIMIT 50`, userID, orgID, q))
}

// Server, as userID sees it, with its channels.
func (s *Store) Server(ctx context.Context, id, userID string) (*Server, error) {
	list, err := scanServers(s.DB.Query(ctx, `SELECT `+serverColumns+` FROM servers s
		LEFT JOIN server_members me ON me.server_id = s.id AND me.user_id = $1 WHERE s.id = $2`, userID, id))
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	sv := list[0]
	rows, err := s.DB.Query(ctx, `SELECT id, server_id, name, position FROM channels WHERE server_id = $1
		ORDER BY position, created_at`, id)
	if err != nil {
		return nil, err
	}
	sv.Channels, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Channel])
	return &sv, err
}

// UpdateServer. Turning approval off (or closing it) lets in nobody waiting:
// their requests go.
func (s *Store) UpdateServer(ctx context.Context, id, name, description string, open, approval bool) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE servers SET name = $2, description = $3, open = $4, approval = $5 AND $4 WHERE id = $1`,
		id, name, description, open, approval); err != nil {
		return err
	}
	if !(open && approval) {
		if _, err := tx.Exec(ctx, `DELETE FROM server_join_requests WHERE server_id = $1`, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// RequestToJoin: userID asks to join serverID (again is fine).
func (s *Store) RequestToJoin(ctx context.Context, serverID, userID string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO server_join_requests (server_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		serverID, userID)
	return err
}

// DropJoinRequest: withdrawn, or declined. Reports whether there was one.
func (s *Store) DropJoinRequest(ctx context.Context, serverID, userID string) (bool, error) {
	tag, err := s.DB.Exec(ctx, `DELETE FROM server_join_requests WHERE server_id = $1 AND user_id = $2`, serverID, userID)
	return tag.RowsAffected() > 0, err
}

// ApproveJoinRequest: in, if they'd asked. Reports whether they had.
func (s *Store) ApproveJoinRequest(ctx context.Context, serverID, userID string) (bool, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `DELETE FROM server_join_requests WHERE server_id = $1 AND user_id = $2`, serverID, userID)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO server_members (server_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		serverID, userID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// JoinRequests: who's waiting, oldest first.
func (s *Store) JoinRequests(ctx context.Context, serverID string) ([]User, error) {
	return scanUsers(s.DB.Query(ctx, `SELECT `+userColumns+` FROM server_join_requests q
		JOIN users u ON u.id = q.user_id JOIN organisations o ON o.id = u.organisation_id
		WHERE q.server_id = $1 ORDER BY q.created_at`, serverID))
}

// ServerAdminIDs: its owner and admins.
func (s *Store) ServerAdminIDs(ctx context.Context, serverID string) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT user_id::text FROM server_members WHERE server_id = $1 AND role IN ('owner', 'admin')`, serverID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *Store) DeleteServer(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM servers WHERE id = $1`, id)
	return err
}

func (s *Store) JoinServer(ctx context.Context, serverID string, userIDs []string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO server_members (server_id, user_id) SELECT $1, unnest($2::uuid[])
		ON CONFLICT DO NOTHING`, serverID, userIDs)
	return err
}

func (s *Store) LeaveServer(ctx context.Context, serverID, userID string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM server_members WHERE server_id = $1 AND user_id = $2 AND role <> 'owner'`,
		serverID, userID)
	return err
}

func (s *Store) SetServerRole(ctx context.Context, serverID, userID, role string) error {
	_, err := s.DB.Exec(ctx, `UPDATE server_members SET role = $3 WHERE server_id = $1 AND user_id = $2 AND role <> 'owner'`,
		serverID, userID, role)
	return err
}

func (s *Store) ServerMembers(ctx context.Context, serverID string) ([]User, []string, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+userColumns+`, m.role FROM server_members m
		JOIN users u ON u.id = m.user_id JOIN organisations o ON o.id = u.organisation_id
		WHERE m.server_id = $1 ORDER BY m.role = 'member', u.name`, serverID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var users []User
	var roles []string
	for rows.Next() {
		var u User
		var role string
		if err := rows.Scan(&u.ID, &u.OrganisationID, &u.Name, &u.Handle, &u.Email, &u.Picture, &u.Organisation, &u.Personal,
			&u.Abilities.Edit, &u.Abilities.EditWindow, &u.Abilities.Outside, &u.Abilities.Public, &u.Abilities.Emails,
			&u.Abilities.Presence, &u.Abilities.Receipts, &u.LastSeen, &u.ReadReceipts,
			&u.Abilities.LimitReactions, &u.Abilities.ReactionSet, &role); err != nil {
			return nil, nil, err
		}
		users, roles = append(users, u), append(roles, role)
	}
	return users, roles, rows.Err()
}

func (s *Store) ServerMemberIDs(ctx context.Context, serverID string) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT user_id::text FROM server_members WHERE server_id = $1`, serverID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// SetServerNotify: what userID's told about serverID (all, mentions, none).
func (s *Store) SetServerNotify(ctx context.Context, serverID, userID, level string) error {
	t, err := s.DB.Exec(ctx, `UPDATE server_members SET notify = $3 WHERE server_id = $1 AND user_id = $2`, serverID, userID, level)
	if err == nil && t.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// ServerNotifyLevels: each member of serverID, and what they're told about.
func (s *Store) ServerNotifyLevels(ctx context.Context, serverID string) (map[string]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT user_id::text, notify FROM server_members WHERE server_id = $1`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, level string
		if err := rows.Scan(&id, &level); err != nil {
			return nil, err
		}
		out[id] = level
	}
	return out, rows.Err()
}

// ServerRole: userID's role in the server ("" if not in it).
func (s *Store) ServerRole(ctx context.Context, serverID, userID string) (string, error) {
	var role string
	err := s.DB.QueryRow(ctx, `SELECT role FROM server_members WHERE server_id = $1 AND user_id = $2`,
		serverID, userID).Scan(&role)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	return role, err
}

func (s *Store) Channel(ctx context.Context, id string) (*Channel, error) {
	var c Channel
	err := s.DB.QueryRow(ctx, `SELECT id, server_id, name, position FROM channels WHERE id = $1`, id).
		Scan(&c.ID, &c.ServerID, &c.Name, &c.Position)
	return &c, notFound(err)
}

func (s *Store) CreateChannel(ctx context.Context, serverID, name string) (*Channel, error) {
	c := Channel{ServerID: serverID, Name: name}
	err := s.DB.QueryRow(ctx, `INSERT INTO channels (server_id, name, position)
		VALUES ($1, $2, (SELECT coalesce(max(position), 0) + 1 FROM channels WHERE server_id = $1))
		RETURNING id, position`, serverID, name).Scan(&c.ID, &c.Position)
	return &c, err
}

func (s *Store) RenameChannel(ctx context.Context, id, name string) error {
	_, err := s.DB.Exec(ctx, `UPDATE channels SET name = $2 WHERE id = $1`, id, name)
	return err
}

// DeleteChannel deletes a channel, but never a server's last one.
func (s *Store) DeleteChannel(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM channels c WHERE c.id = $1
		AND (SELECT count(*) FROM channels x WHERE x.server_id = c.server_id) > 1`, id)
	return err
}
