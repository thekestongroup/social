// Package store is Keston Social's database: people and organisations (a copy
// of Keston ID's), chats, servers, posts and media.
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thekestongroup/social/api/internal/appsettings"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("not allowed")
	// Too many of something (e.g. kinds of reaction on one message).
	ErrTooMany = errors.New("too many")
)

type Store struct{ DB *pgxpool.Pool }

func New(db *pgxpool.Pool) *Store { return &Store{DB: db} }

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// Secret is one of the server's own secrets, made the first time it's asked
// for: every replica gets the same.
func (s *Store) Secret(ctx context.Context, name string) ([]byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO secrets (name, value) VALUES ($1, $2) ON CONFLICT (name) DO NOTHING`,
		name, b); err != nil {
		return nil, err
	}
	var v []byte
	err := s.DB.QueryRow(ctx, `SELECT value FROM secrets WHERE name = $1`, name).Scan(&v)
	return v, err
}

// ── Organisations ───────────────────────────────────────────────────────

type Organisation struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Personal bool   `json:"personal"`
}

func (s *Store) Organisation(ctx context.Context, id string) (*Organisation, error) {
	var o Organisation
	err := s.DB.QueryRow(ctx, `SELECT id, name, personal FROM organisations WHERE id = $1`,
		id).Scan(&o.ID, &o.Name, &o.Personal)
	return &o, notFound(err)
}

// ── People ──────────────────────────────────────────────────────────────

type User struct {
	ID             string `json:"id"`
	OrganisationID string `json:"organisationId"`
	Name           string `json:"name"`
	// Their username in every Keston app (@handle), if Keston ID has said.
	Handle string `json:"handle,omitempty"`
	// Not sent as it is: people are shown by username. ShownEmail is, for
	// colleagues allowed to see it (ShowEmailTo).
	Email      string `json:"-"`
	ShownEmail string `json:"email,omitempty"`
	Picture    string `json:"picture,omitempty"`
	// Filled in for lists of people: their organisation's name, and
	// whether it's a personal account.
	Organisation string `json:"organisation,omitempty"`
	Personal     bool   `json:"personal"`
	// What they can do (their organisation's settings; personal accounts
	// can always message people outside and post publicly).
	Abilities appsettings.Abilities `json:"-"`
	// A personal account's privacy choices (Settings → Privacy).
	LastSeen     string `json:"-"`
	ReadReceipts bool   `json:"-"`
}

const userColumns = `u.id, u.organisation_id, u.name, coalesce(u.handle, ''), u.email, u.picture, o.name, o.personal,
	o.personal OR u.can_edit, CASE WHEN o.personal THEN '15m' ELSE u.edit_window END, o.personal OR u.outside, o.personal OR u.public, u.emails, u.org_presence, u.org_receipts,
	u.last_seen, u.read_receipts, NOT o.personal AND u.limit_reactions, u.reaction_set`

func scanUserInto(row interface{ Scan(dest ...any) error }, u *User, extra ...any) error {
	dest := []any{
		&u.ID, &u.OrganisationID, &u.Name, &u.Handle, &u.Email, &u.Picture, &u.Organisation, &u.Personal,
		&u.Abilities.Edit, &u.Abilities.EditWindow, &u.Abilities.Outside, &u.Abilities.Public, &u.Abilities.Emails,
		&u.Abilities.Presence, &u.Abilities.Receipts, &u.LastSeen, &u.ReadReceipts,
		&u.Abilities.LimitReactions, &u.Abilities.ReactionSet,
	}
	dest = append(dest, extra...)
	return row.Scan(dest...)
}

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := scanUserInto(row, &u)
	return &u, notFound(err)
}

func scanUsers(rows pgx.Rows, err error) ([]User, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

// Profile is what Keston ID says about someone when they sign in.
type Profile struct {
	ID, OrganisationID, OrganisationName, Name, Handle, Email, Picture string
	Personal                                                           bool
}

// SaveProfile keeps the copy of someone (and their organisation) up to date.
// changed: their name, username or picture is different from before (so
// whoever sees them can be told).
func (s *Store) SaveProfile(ctx context.Context, p Profile) (changed bool, err error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var name, handle, picture string
	known := true
	if err := tx.QueryRow(ctx, `SELECT name, coalesce(handle, ''), coalesce(picture, '') FROM users WHERE id = $1`, p.ID).
		Scan(&name, &handle, &picture); errors.Is(err, pgx.ErrNoRows) {
		known = false
	} else if err != nil {
		return false, err
	}
	changed = known && (name != p.Name || picture != p.Picture || (p.Handle != "" && handle != p.Handle))
	if _, err := tx.Exec(ctx, `INSERT INTO organisations (id, name, personal) VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET name = $2, personal = $3`, p.OrganisationID, p.OrganisationName, p.Personal); err != nil {
		return false, err
	}
	if err := freeHandle(ctx, tx, p.Handle, p.ID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO users (id, organisation_id, name, handle, email, picture) VALUES ($1, $2, $3, nullif($4, ''), $5, $6)
		ON CONFLICT (id) DO UPDATE SET organisation_id = $2, name = $3, handle = coalesce(nullif($4, ''), users.handle), email = $5, picture = $6, seen_at = now()`,
		p.ID, p.OrganisationID, p.Name, p.Handle, p.Email, p.Picture); err != nil {
		return false, err
	}
	return changed, tx.Commit(ctx)
}

// freeHandle takes a username off whoever else had it here (they've changed
// theirs in Keston ID, and someone else has taken it).
func freeHandle(ctx context.Context, tx pgx.Tx, handle, userID string) error {
	if handle == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `UPDATE users SET handle = NULL WHERE handle = $1 AND id <> $2`, handle, userID)
	return err
}

// Colleague is someone in an organisation's Keston ID directory.
type Colleague struct {
	ID, Name, Handle, Email, Picture string
}

// SaveColleagues adds (or updates) people from an organisation's Keston ID
// directory, so colleagues can find them before they've opened Keston
// Social. When they do, SaveProfile takes over.
func (s *Store) SaveColleagues(ctx context.Context, orgID string, people []Colleague) error {
	if len(people) == 0 {
		return nil
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, p := range people {
		if err := freeHandle(ctx, tx, p.Handle, p.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, organisation_id, name, handle, email, picture) VALUES ($1, $2, $3, nullif($4, ''), $5, $6)
			ON CONFLICT (id) DO UPDATE SET organisation_id = $2, name = $3, handle = coalesce(nullif($4, ''), users.handle), email = $5, picture = $6`,
			p.ID, orgID, p.Name, p.Handle, p.Email, p.Picture); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) User(ctx context.Context, id string) (*User, error) {
	return scanUser(s.DB.QueryRow(ctx, `SELECT `+userColumns+` FROM users u JOIN organisations o ON o.id = u.organisation_id
		WHERE u.id = $1`, id))
}

// SearchPeople: the people me can find and chat with, matching q.
//   - Colleagues (a real organisation): by name, username or exact email
//     address, or everyone with no q.
//   - Personal accounts: by name or username only, never by email address
//     (from a personal account or, where both sides may talk outside, from
//     an organisation).
//   - People at other organisations, where both sides may: by exact email
//     address only.
//
// Never by part of an address, so addresses can't be guessed letter by letter.
func (s *Store) SearchPeople(ctx context.Context, me *User, q string, nicknameIDs []string, limit int) ([]User, error) {
	// Anyone can be found by @username, their exact email address, or a
	// nickname set for them (with or without an @ in front: "@ben").
	q = strings.TrimPrefix(strings.TrimSpace(q), "@")
	if nicknameIDs == nil {
		nicknameIDs = []string{}
	}
	return scanUsers(s.DB.Query(ctx, `SELECT `+userColumns+` FROM users u JOIN organisations o ON o.id = u.organisation_id
		WHERE u.id <> $1
		AND NOT EXISTS (SELECT 1 FROM user_blocks ub
			WHERE (ub.blocker_id = $1 AND ub.blocked_id = u.id) OR (ub.blocker_id = u.id AND ub.blocked_id = $1))
		AND (
			-- Colleagues: everyone, or by name, username, exact email or caller's nickname.
			(NOT o.personal AND u.organisation_id = $2 AND ($4 = '' OR lower(u.name) LIKE '%' || lower($4) || '%'
				OR u.handle LIKE lower($4) || '%' OR lower(u.email) = lower($4) OR u.id = ANY($7::uuid[])))
			-- Personal accounts: by name, username, exact email or caller's nickname.
			OR (o.personal AND $4 <> '' AND ($5 OR $3)
				AND (lower(u.name) LIKE '%' || lower($4) || '%' OR u.handle LIKE lower($4) || '%'
					OR lower(u.email) = lower($4) OR u.id = ANY($7::uuid[])))
			-- Other organisations, if both of them may: by username, exact email or caller's nickname.
			OR (NOT o.personal AND u.organisation_id <> $2 AND $3 AND u.outside AND $4 <> ''
				AND ((u.handle <> '' AND u.handle LIKE lower($4) || '%') OR lower(u.email) = lower($4)
					OR u.id = ANY($7::uuid[])))
		)
		-- An exact username, email or nickname match first, then colleagues, then by name.
		ORDER BY (u.handle = lower($4) OR lower(u.email) = lower($4) OR u.id = ANY($7::uuid[])) DESC,
			u.organisation_id = $2 DESC, u.name LIMIT $6`,
		me.ID, me.OrganisationID, me.Abilities.Outside, q, me.Personal, limit, nicknameIDs))
}

// ShowEmailTo: u's address is shown to viewer (whose organisation is org,
// personal or not) if they're colleagues in a real organisation and its
// settings let viewer see colleagues' addresses. Personal accounts share one
// organisation, so never between them.
func (u *User) ShowEmailTo(viewer *User, personal bool) {
	u.ShownEmail = ""
	if !personal && viewer.ID != u.ID && u.OrganisationID == viewer.OrganisationID && viewer.Abilities.Emails {
		u.ShownEmail = u.Email
	}
}

// CanContact: a and b may chat (same organisation, or both of them may
// message people outside).
func CanContact(a *User, b *User) bool {
	return a.OrganisationID == b.OrganisationID || (a.Abilities.Outside && b.Abilities.Outside)
}

// SaveAbilities keeps what someone can do (from Keston ID) up to date.
func (s *Store) SaveAbilities(ctx context.Context, userID string, a appsettings.Abilities) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET can_edit = $2, edit_window = $3, outside = $4, public = $5, emails = $6,
		org_presence = $7, org_receipts = $8, limit_reactions = $9, reaction_set = $10 WHERE id = $1`,
		userID, a.Edit, a.EditWindow, a.Outside, a.Public, a.Emails, a.Presence, a.Receipts, a.LimitReactions, a.ReactionSet)
	return err
}

// ── Follows ─────────────────────────────────────────────────────────────

func (s *Store) Follow(ctx context.Context, follower, followee string, on bool) error {
	var err error
	if on {
		_, err = s.DB.Exec(ctx, `INSERT INTO follows (follower_id, followee_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			follower, followee)
	} else {
		_, err = s.DB.Exec(ctx, `DELETE FROM follows WHERE follower_id = $1 AND followee_id = $2`, follower, followee)
	}
	return err
}

type FollowCounts struct {
	Followers int  `json:"followers"`
	Following int  `json:"following"`
	Followed  bool `json:"followed"` // the viewer follows them
	Likes     int  `json:"likes"`    // likes on all their posts, videos and shorts
}

func (s *Store) FollowCounts(ctx context.Context, viewer, id string) (FollowCounts, error) {
	var c FollowCounts
	err := s.DB.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM follows WHERE followee_id = $2),
		(SELECT count(*) FROM follows WHERE follower_id = $2),
		EXISTS (SELECT 1 FROM follows WHERE follower_id = $1 AND followee_id = $2),
		(SELECT count(*) FROM post_likes l JOIN posts p ON p.id = l.post_id
		  WHERE p.author_id = $2 AND p.deleted_at IS NULL)`, viewer, id).
		Scan(&c.Followers, &c.Following, &c.Followed, &c.Likes)
	return c, err
}
