package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ── Online, away and last seen; read receipts ───────────────────────────

// Who sees a personal account's online status and last seen (Settings →
// Privacy). Friends: people who follow each other.
const (
	LastSeenNoOne    = "no_one"
	LastSeenFriends  = "friends"
	LastSeenEveryone = "everyone" // the default
)

func ValidLastSeen(v string) bool {
	return v == LastSeenNoOne || v == LastSeenFriends || v == LastSeenEveryone
}

// SharesPresence: who u shows their online status to. In an organisation,
// its settings decide (everyone they can message, or no one).
func (u *User) SharesPresence() string {
	if !u.Personal {
		if u.Abilities.Presence {
			return LastSeenEveryone
		}
		return LastSeenNoOne
	}
	return u.LastSeen
}

// SendsReceipts: u's read receipts are on (and so they see others').
func (u *User) SendsReceipts() bool {
	if !u.Personal {
		return u.Abilities.Receipts
	}
	return u.ReadReceipts
}

// OnlineFor: how long a heartbeat keeps someone online.
const OnlineFor = time.Minute

// Active: userID has Keston Social open (a heartbeat, every 25 seconds while
// it is). wasOnline: they already were (so nobody needs telling).
func (s *Store) Active(ctx context.Context, userID string) (wasOnline bool, err error) {
	err = s.DB.QueryRow(ctx, `UPDATE users u SET active_at = now(), online_until = now() + $2::interval
		FROM (SELECT online_until FROM users WHERE id = $1) old
		WHERE u.id = $1 RETURNING coalesce(old.online_until > now(), false)`, userID, OnlineFor.String()).Scan(&wasOnline)
	return wasOnline, notFound(err)
}

// Offline: userID closed Keston Social (on every device this replica knows of).
func (s *Store) Offline(ctx context.Context, userID string) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET active_at = now(), online_until = now() WHERE id = $1`, userID)
	return err
}

// InUseFor: how long one "in use" from any device keeps someone online
// rather than away (the app says so every 25 seconds while it is).
const InUseFor = 70 * time.Second

// InUse: one of userID's devices is in use. wasInUse: one already was (so
// nobody needs telling).
func (s *Store) InUse(ctx context.Context, userID string) (wasInUse bool, err error) {
	err = s.DB.QueryRow(ctx, `UPDATE users u SET active_at = now(), used_until = now() + $2::interval
		FROM (SELECT used_until FROM users WHERE id = $1) old
		WHERE u.id = $1 RETURNING coalesce(old.used_until > now(), false)`, userID, InUseFor.String()).Scan(&wasInUse)
	return wasInUse, notFound(err)
}

// Presence: someone's online status, as a viewer may see it.
type Presence struct {
	UserID string `json:"userId"`
	// online, away or offline.
	Status string `json:"status"`
	// When offline: when they were last on Keston Social, if known.
	LastSeen *time.Time `json:"lastSeen,omitempty"`
}

// PresenceOf: the online status of those of ids that viewer may see. Viewer
// sees someone's if both share theirs (like WhatsApp: hide yours and you
// can't see anyone's), they may message each other or share a chat, and
// the person shares with everyone, or with friends and they're friends.
func (s *Store) PresenceOf(ctx context.Context, viewer *User, ids []string) ([]Presence, error) {
	if len(ids) == 0 || viewer.SharesPresence() == LastSeenNoOne {
		return []Presence{}, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT `+userColumns+`, u.active_at, coalesce(u.online_until > now(), false), coalesce(u.used_until <= now(), true),
			`+fmt.Sprintf(mutual, "$1", "u.id")+`,
			EXISTS (SELECT 1 FROM chat_members a JOIN chat_members b ON b.chat_id = a.chat_id
				WHERE a.user_id = $1 AND b.user_id = u.id)
		FROM users u JOIN organisations o ON o.id = u.organisation_id
		WHERE u.id = ANY($2::uuid[]) AND u.id <> $1`, viewer.ID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Presence{}
	for rows.Next() {
		var u User
		var active *time.Time
		var online, away, friends, shareChat bool
		if err := rows.Scan(&u.ID, &u.OrganisationID, &u.Name, &u.Handle, &u.Email, &u.Picture, &u.Organisation, &u.Personal,
			&u.Abilities.Edit, &u.Abilities.EditWindow, &u.Abilities.Outside, &u.Abilities.Public, &u.Abilities.Emails,
			&u.Abilities.Presence, &u.Abilities.Receipts, &u.LastSeen, &u.ReadReceipts,
			&u.Abilities.LimitReactions, &u.Abilities.ReactionSet,
			&active, &online, &away, &friends, &shareChat); err != nil {
			return nil, err
		}
		switch u.SharesPresence() {
		case LastSeenNoOne:
			continue
		case LastSeenFriends:
			if !friends {
				continue
			}
		}
		if !shareChat && !CanContact(viewer, &u) {
			continue
		}
		p := Presence{UserID: u.ID, Status: "offline"}
		switch {
		case online && away:
			p.Status = "away"
		case online:
			p.Status = "online"
		default:
			p.LastSeen = active
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Contacts: everyone userID shares a chat with (who might be showing their
// online status).
func (s *Store) Contacts(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT b.user_id::text FROM chat_members a
		JOIN chat_members b ON b.chat_id = a.chat_id AND b.user_id <> a.user_id WHERE a.user_id = $1 LIMIT 5000`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Privacy: a personal account's choices.
func (s *Store) SetLastSeen(ctx context.Context, userID, v string) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET last_seen = $2 WHERE id = $1`, userID, v)
	return err
}

func (s *Store) SetReadReceipts(ctx context.Context, userID string, on bool) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET read_receipts = $2 WHERE id = $1`, userID, on)
	return err
}

// Read: up to when someone's read a chat.
type Read struct {
	UserID string    `json:"userId"`
	ReadAt time.Time `json:"readAt"`
}

// ChatReads: up to when each of the chat's members (other than viewer) has
// read it, for those whose read receipts viewer may see: both have them on.
func (s *Store) ChatReads(ctx context.Context, chatID string, viewer *User) ([]Read, error) {
	if !viewer.SendsReceipts() {
		return []Read{}, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT m.user_id::text, m.read_at FROM chat_members m
		JOIN users u ON u.id = m.user_id JOIN organisations o ON o.id = u.organisation_id
		WHERE m.chat_id = $1 AND m.user_id <> $2
			AND CASE WHEN o.personal THEN u.read_receipts ELSE u.org_receipts END`, chatID, viewer.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Read, error) {
		var rd Read
		err := r.Scan(&rd.UserID, &rd.ReadAt)
		return rd, err
	})
}

// NoNotificationPrompt: they've said not to ask them to turn notifications
// on again (on any device).
func (s *Store) NoNotificationPrompt(ctx context.Context, userID string) (bool, error) {
	var no bool
	err := s.DB.QueryRow(ctx, `SELECT no_notification_prompt FROM users WHERE id = $1`, userID).Scan(&no)
	return no, notFound(err)
}

// Preferences: someone's own choices for how the app works (Settings, and
// the double-tap reaction).
type Preferences struct {
	AutoContinueVoice bool   `json:"autoContinueVoice"`
	DoubleTapReaction string `json:"doubleTapReaction"`
}

func (s *Store) Preferences(ctx context.Context, userID string) (Preferences, error) {
	var p Preferences
	err := s.DB.QueryRow(ctx, `SELECT auto_continue_voice, double_tap_reaction FROM users WHERE id = $1`, userID).
		Scan(&p.AutoContinueVoice, &p.DoubleTapReaction)
	return p, notFound(err)
}

func (s *Store) SetDoubleTapReaction(ctx context.Context, userID, emoji string) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET double_tap_reaction = $2 WHERE id = $1`, userID, emoji)
	return err
}

func (s *Store) SetAutoContinueVoice(ctx context.Context, userID string, on bool) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET auto_continue_voice = $2 WHERE id = $1`, userID, on)
	return err
}

func (s *Store) SetNoNotificationPrompt(ctx context.Context, userID string, no bool) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET no_notification_prompt = $2 WHERE id = $1`, userID, no)
	return err
}

// SeenBy: who sees userID somewhere (they share a chat or a server with
// them), and userID: those to tell when their name or picture changes.
func (s *Store) SeenBy(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT $1::uuid::text UNION
		SELECT b.user_id::text FROM chat_members a JOIN chat_members b ON b.chat_id = a.chat_id WHERE a.user_id = $1 UNION
		SELECT b.user_id::text FROM server_members a JOIN server_members b ON b.server_id = a.server_id WHERE a.user_id = $1
		LIMIT 10000`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
