// Package store is Keston Social's database: people and organisations (a copy
// of Keston ID's), chats, servers, posts and media.
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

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
	Picture string `json:"picture,omitempty"`
	// Filled in for lists of people: their organisation's name, and
	// whether it's a personal account.
	Organisation string `json:"organisation,omitempty"`
	Personal     bool   `json:"personal"`
	// What they can do (their organisation's settings; personal accounts
	// can always message people outside and post publicly).
	Abilities appsettings.Abilities `json:"-"`
}

const userColumns = `u.id, u.organisation_id, u.name, coalesce(u.handle, ''), u.email, u.picture, o.name, o.personal,
	u.can_edit, u.edit_window, o.personal OR u.outside, o.personal OR u.public`

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.OrganisationID, &u.Name, &u.Handle, &u.Email, &u.Picture, &u.Organisation, &u.Personal,
		&u.Abilities.Edit, &u.Abilities.EditWindow, &u.Abilities.Outside, &u.Abilities.Public)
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
func (s *Store) SaveProfile(ctx context.Context, p Profile) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO organisations (id, name, personal) VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET name = $2, personal = $3`, p.OrganisationID, p.OrganisationName, p.Personal); err != nil {
		return err
	}
	if err := freeHandle(ctx, tx, p.Handle, p.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO users (id, organisation_id, name, handle, email, picture) VALUES ($1, $2, $3, nullif($4, ''), $5, $6)
		ON CONFLICT (id) DO UPDATE SET organisation_id = $2, name = $3, handle = coalesce(nullif($4, ''), users.handle), email = $5, picture = $6, seen_at = now()`,
		p.ID, p.OrganisationID, p.Name, p.Handle, p.Email, p.Picture); err != nil {
		return err
	}
	return tx.Commit(ctx)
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

// Reachable: the people me can find and chat with, matching q (name,
// username, or an exact email address: someone who already knows it): in
// their organisation (everyone with no q, but not for personal accounts,
// which all share one), and, where both sides allow it, people elsewhere
// (by exact email address, or by name or username among personal accounts).
// Never by part of an address, so addresses can't be guessed letter by letter.
func (s *Store) SearchPeople(ctx context.Context, me *User, q string, limit int) ([]User, error) {
	return scanUsers(s.DB.Query(ctx, `SELECT `+userColumns+` FROM users u JOIN organisations o ON o.id = u.organisation_id
		WHERE u.id <> $1 AND (
			-- Their own organisation: by name, username or exact email, or
			-- everyone (not between personal accounts).
			(u.organisation_id = $2 AND (($4 = '' AND NOT $5) OR ($4 <> '' AND (lower(u.name) LIKE '%' || lower($4) || '%'
				OR lower(u.email) = lower($4) OR u.handle LIKE lower(ltrim($4, '@')) || '%'))))
			-- Elsewhere, if both of them may: by exact email address, or
			-- (between personal accounts) by name.
			OR ($3 AND $4 <> '' AND u.organisation_id <> $2 AND (o.personal OR u.outside) AND (lower(u.email) = lower($4)
				OR ($5 AND o.personal AND (lower(u.name) LIKE '%' || lower($4) || '%' OR u.handle LIKE lower(ltrim($4, '@')) || '%'))))
		)
		ORDER BY u.organisation_id = $2 DESC, u.name LIMIT $6`,
		me.ID, me.OrganisationID, me.Abilities.Outside, q, me.Personal, limit))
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
	_, err := s.DB.Exec(ctx, `UPDATE users SET can_edit = $2, edit_window = $3, outside = $4, public = $5 WHERE id = $1`,
		userID, a.Edit, a.EditWindow, a.Outside, a.Public)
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
}

func (s *Store) FollowCounts(ctx context.Context, viewer, id string) (FollowCounts, error) {
	var c FollowCounts
	err := s.DB.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM follows WHERE followee_id = $2),
		(SELECT count(*) FROM follows WHERE follower_id = $2),
		EXISTS (SELECT 1 FROM follows WHERE follower_id = $1 AND followee_id = $2)`, viewer, id).
		Scan(&c.Followers, &c.Following, &c.Followed)
	return c, err
}

// ── Media ───────────────────────────────────────────────────────────────

type Media struct {
	ID          string    `json:"id"`
	OwnerID     string    `json:"-"`
	Kind        string    `json:"kind"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
	Duration    *float32  `json:"duration,omitempty"`
	Width       int       `json:"width,omitempty"`
	Height      int       `json:"height,omitempty"`
	CreatedAt   time.Time `json:"-"`
}

func (s *Store) CreateMedia(ctx context.Context, m *Media) error {
	return s.DB.QueryRow(ctx, `INSERT INTO media (owner_id, kind, content_type, size, duration) VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`, m.OwnerID, m.Kind, m.ContentType, m.Size, m.Duration).Scan(&m.ID, &m.CreatedAt)
}

func (s *Store) Media(ctx context.Context, id string) (*Media, error) {
	var m Media
	err := s.DB.QueryRow(ctx, `SELECT id, owner_id, kind, content_type, size, duration, coalesce(width, 0), coalesce(height, 0), created_at
		FROM media WHERE id = $1`,
		id).Scan(&m.ID, &m.OwnerID, &m.Kind, &m.ContentType, &m.Size, &m.Duration, &m.Width, &m.Height, &m.CreatedAt)
	return &m, notFound(err)
}

func (s *Store) DeleteMedia(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM media WHERE id = $1`, id)
	return err
}
