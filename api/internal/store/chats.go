package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ── Chats (one-to-one and groups) ───────────────────────────────────────

var ErrLastAdmin = errors.New("last admin")

type ChatMember struct {
	User
	Role string `json:"role,omitempty"`
}

type Chat struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	IconMediaID *string      `json:"-"`
	Icon        string       `json:"icon,omitempty"`
	IsGroup     bool         `json:"isGroup"`
	MyRole      string       `json:"myRole,omitempty"`
	ActiveAt    time.Time    `json:"activeAt"`
	Members     []ChatMember `json:"members"`
	Unread      int          `json:"unread"`
	// Up to when the other members have read it (those whose read receipts
	// the viewer may see). Filled in by the API.
	Reads []Read `json:"reads"`
	// The newest message, for the list.
	Last *Message `json:"last,omitempty"`
	// The viewer closed it, and nothing's been said since: under Closed chats.
	Closed bool `json:"closed,omitempty"`
	// The viewer muted it: until then, or (MutedForever) until they unmute it.
	MutedUntil   *time.Time `json:"mutedUntil,omitempty"`
	MutedForever bool       `json:"mutedForever,omitempty"`
}

// muted: chat_members me's mute, as (until, forever) columns.
const mutedColumns = `CASE WHEN me.muted_until > now() AND me.muted_until <> 'infinity' THEN me.muted_until END,
	coalesce(me.muted_until = 'infinity', false)`

// notMuted: a chat_members row (me) that isn't muted now.
const notMuted = `(me.muted_until IS NULL OR me.muted_until <= now())`

// DirectChat is me and them's one-to-one chat, made the first time.
func (s *Store) DirectChat(ctx context.Context, me, them string) (string, error) {
	var id string
	err := s.DB.QueryRow(ctx, `SELECT c.id FROM chats c
		JOIN chat_members a ON a.chat_id = c.id AND a.user_id = $1
		JOIN chat_members b ON b.chat_id = c.id AND b.user_id = $2
		WHERE NOT c.is_group LIMIT 1`, me, them).Scan(&id)
	if err == nil {
		// Starting a chat you'd closed: it's back.
		return id, s.CloseChat(ctx, id, me, false)
	}
	if err != pgx.ErrNoRows {
		return "", err
	}
	return s.CreateChat(ctx, me, "", false, []string{them})
}

// CloseChat closes (or reopens) chatID for userID.
func (s *Store) CloseChat(ctx context.Context, chatID, userID string, closed bool) error {
	t, err := s.DB.Exec(ctx, `UPDATE chat_members SET closed_at = CASE WHEN $3 THEN now() END
		WHERE chat_id = $1 AND user_id = $2`, chatID, userID, closed)
	if err == nil && t.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// MuteChat mutes chatID for userID for a while (forever: until unmuted), or
// unmutes it (for <= 0 and not forever).
func (s *Store) MuteChat(ctx context.Context, chatID, userID string, for_ time.Duration, forever bool) error {
	t, err := s.DB.Exec(ctx, `UPDATE chat_members SET muted_until = CASE
			WHEN $3 THEN 'infinity'::timestamptz
			WHEN $4 > 0 THEN now() + make_interval(secs => $4)
		END
		WHERE chat_id = $1 AND user_id = $2`, chatID, userID, forever, for_.Seconds())
	if err == nil && t.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// Unmuted: those of userIDs who haven't muted chatID: the ones to tell about it.
func (s *Store) Unmuted(ctx context.Context, chatID string, userIDs []string) ([]string, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT me.user_id::text FROM chat_members me
		WHERE me.chat_id = $1 AND me.user_id = ANY($2::uuid[]) AND `+notMuted, chatID, userIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// CreateChat makes a chat of creator and others. For group chats, creator is
// added as an admin and everyone else as a member.
func (s *Store) CreateChat(ctx context.Context, creator, name string, group bool, others []string) (string, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO chats (name, is_group, created_by) VALUES ($1, $2, $3) RETURNING id`,
		name, group, creator).Scan(&id); err != nil {
		return "", err
	}
	creatorRole := "member"
	if group {
		creatorRole = "admin"
	}
	if _, err := tx.Exec(ctx, `INSERT INTO chat_members (chat_id, user_id, role) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		id, creator, creatorRole); err != nil {
		return "", err
	}
	if len(others) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO chat_members (chat_id, user_id, role) SELECT $1, unnest($2::uuid[]), 'member' ON CONFLICT DO NOTHING`,
			id, others); err != nil {
			return "", err
		}
	}
	return id, tx.Commit(ctx)
}

func (s *Store) AddChatMembers(ctx context.Context, chatID string, ids []string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO chat_members (chat_id, user_id, role) SELECT $1, unnest($2::uuid[]), 'member' ON CONFLICT DO NOTHING`,
		chatID, ids)
	return err
}

// ChatRole returns userID's role ("admin" or "member") in chatID.
func (s *Store) ChatRole(ctx context.Context, chatID, userID string) (string, error) {
	var role string
	err := s.DB.QueryRow(ctx, `SELECT role FROM chat_members WHERE chat_id = $1 AND user_id = $2`, chatID, userID).Scan(&role)
	return role, notFound(err)
}

// LeaveChat removes userID from chatID; if the last admin leaves a group chat,
// the earliest remaining member is promoted to admin.
func (s *Store) LeaveChat(ctx context.Context, chatID, userID string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM chat_members WHERE chat_id = $1 AND user_id = $2`, chatID, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE chat_members SET role = 'admin'
		WHERE chat_id = $1
		  AND (SELECT is_group FROM chats WHERE id = $1)
		  AND NOT EXISTS (SELECT 1 FROM chat_members WHERE chat_id = $1 AND role = 'admin')
		  AND user_id = (SELECT user_id FROM chat_members WHERE chat_id = $1 ORDER BY joined_at ASC LIMIT 1)`,
		chatID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) UpdateChat(ctx context.Context, chatID string, name *string, clearIcon bool, iconMediaID *string) error {
	_, err := s.DB.Exec(ctx, `UPDATE chats SET
		name = coalesce($2, name),
		icon_media_id = CASE WHEN $3 THEN NULL WHEN $4::uuid IS NOT NULL THEN $4::uuid ELSE icon_media_id END
		WHERE id = $1 AND is_group`,
		chatID, name, clearIcon, iconMediaID)
	return err
}

func (s *Store) RemoveChatMember(ctx context.Context, chatID, targetID string) error {
	t, err := s.DB.Exec(ctx, `DELETE FROM chat_members WHERE chat_id = $1 AND user_id = $2`, chatID, targetID)
	if err == nil && t.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// SetChatRole updates targetID's role ("admin" or "member") in a group chat,
// refusing to demote the last remaining admin.
func (s *Store) SetChatRole(ctx context.Context, chatID, targetID, role string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if role == "member" {
		var otherAdmins int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM chat_members WHERE chat_id = $1 AND role = 'admin' AND user_id <> $2`,
			chatID, targetID).Scan(&otherAdmins); err != nil {
			return err
		}
		if otherAdmins == 0 {
			return ErrLastAdmin
		}
	}
	t, err := tx.Exec(ctx, `UPDATE chat_members SET role = $3 WHERE chat_id = $1 AND user_id = $2`, chatID, targetID, role)
	if err != nil {
		return err
	}
	if t.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

// InChat: userID is in the chat.
func (s *Store) InChat(ctx context.Context, chatID, userID string) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM chat_members WHERE chat_id = $1 AND user_id = $2)`,
		chatID, userID).Scan(&ok)
	return ok, err
}

func (s *Store) ChatMemberIDs(ctx context.Context, chatID string) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT user_id::text FROM chat_members WHERE chat_id = $1`, chatID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// UnreadCounts: how many unread messages each of userIDs has in all their
// chats (for the number on the app's icon). Anyone left out has none.
func (s *Store) UnreadCounts(ctx context.Context, userIDs []string) (map[string]int, error) {
	rows, err := s.DB.Query(ctx, `SELECT me.user_id::text, count(*) FROM chat_members me
		JOIN messages m ON m.chat_id = me.chat_id AND m.created_at > me.read_at AND m.author_id <> me.user_id
			AND m.deleted_at IS NULL
		WHERE me.user_id = ANY($1::uuid[]) AND `+notMuted+` GROUP BY 1`, userIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// Chats: userID's chats, most recently active first.
func (s *Store) Chats(ctx context.Context, userID string) ([]Chat, error) {
	rows, err := s.DB.Query(ctx, `SELECT c.id, c.name, c.icon_media_id, c.is_group, CASE WHEN c.is_group THEN me.role ELSE '' END, c.active_at,
			(SELECT count(*) FROM messages m WHERE m.chat_id = c.id AND m.created_at > me.read_at AND m.author_id <> $1
				AND m.deleted_at IS NULL),
			coalesce(me.closed_at >= c.active_at, false), `+mutedColumns+`
		FROM chats c JOIN chat_members me ON me.chat_id = c.id AND me.user_id = $1
		ORDER BY c.active_at DESC LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	chats, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Chat, error) {
		var c Chat
		err := r.Scan(&c.ID, &c.Name, &c.IconMediaID, &c.IsGroup, &c.MyRole, &c.ActiveAt, &c.Unread, &c.Closed, &c.MutedUntil, &c.MutedForever)
		return c, err
	})
	if err != nil {
		return nil, err
	}
	for i := range chats {
		if err := s.fillChat(ctx, &chats[i]); err != nil {
			return nil, err
		}
	}
	return chats, nil
}

func (s *Store) Chat(ctx context.Context, chatID, userID string) (*Chat, error) {
	var c Chat
	err := s.DB.QueryRow(ctx, `SELECT c.id, c.name, c.icon_media_id, c.is_group, CASE WHEN c.is_group THEN me.role ELSE '' END, c.active_at, `+mutedColumns+` FROM chats c
		JOIN chat_members me ON me.chat_id = c.id AND me.user_id = $2 WHERE c.id = $1`, chatID, userID).
		Scan(&c.ID, &c.Name, &c.IconMediaID, &c.IsGroup, &c.MyRole, &c.ActiveAt, &c.MutedUntil, &c.MutedForever)
	if err != nil {
		return nil, notFound(err)
	}
	return &c, s.fillChat(ctx, &c)
}

func (s *Store) fillChat(ctx context.Context, c *Chat) error {
	rows, err := s.DB.Query(ctx, `SELECT `+userColumns+`, CASE WHEN c.is_group THEN m.role ELSE '' END FROM chat_members m
		JOIN chats c ON c.id = m.chat_id
		JOIN users u ON u.id = m.user_id JOIN organisations o ON o.id = u.organisation_id
		WHERE m.chat_id = $1 ORDER BY m.joined_at`, c.ID)
	if err != nil {
		return err
	}
	members := []ChatMember{}
	for rows.Next() {
		var m ChatMember
		if err := scanUserInto(rows, &m.User, &m.Role); err != nil {
			rows.Close()
			return err
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	c.Members = members
	last, err := s.messages(ctx, `m.chat_id = $1`, c.ID, nil, 1)
	if err != nil {
		return err
	}
	if len(last) > 0 {
		c.Last = &last[0]
	}
	return nil
}

func (s *Store) MarkChatRead(ctx context.Context, chatID, userID string) error {
	_, err := s.DB.Exec(ctx, `UPDATE chat_members SET read_at = now() WHERE chat_id = $1 AND user_id = $2`, chatID, userID)
	return err
}

// ── Messages ────────────────────────────────────────────────────────────

type Message struct {
	ID          string          `json:"id"`
	ChatID      *string         `json:"chatId,omitempty"`
	ChannelID   *string         `json:"channelId,omitempty"`
	Author      *User           `json:"author"`
	Body        string          `json:"body"`
	Attachments json.RawMessage `json:"attachments"`
	CreatedAt   time.Time       `json:"createdAt"`
	EditedAt    *time.Time      `json:"editedAt,omitempty"`
	Deleted     bool            `json:"deleted,omitempty"`
	// Who it mentions (IDs, then filled in by the API).
	MentionIDs []string `json:"-"`
	Mentions   []User   `json:"mentions"`
	// Filled in by the API, for whoever's looking.
	Reactions []Reaction `json:"reactions"`
	// Voice messages: how much of them people have heard (as viewer may see).
	Listens []Listen `json:"listens,omitempty"`
	// The message this one replies to (a quote of it), if any.
	ReplyTo *Reply `json:"replyTo,omitempty"`
}

// Reply: the message one replies to, as a quote: who wrote it and the start
// of what they wrote (or that it was a picture, voice message…).
type Reply struct {
	ID          string `json:"id"`
	AuthorID    string `json:"authorId,omitempty"`
	AuthorName  string `json:"authorName,omitempty"`
	Body        string `json:"body"`
	Attachments bool   `json:"attachments,omitempty"`
	Deleted     bool   `json:"deleted,omitempty"`
}

const messageColumns = `m.id, m.chat_id, m.channel_id, m.body, m.attachments, m.created_at, m.edited_at, m.deleted_at IS NOT NULL, m.mentions::text[],
	u.id, u.organisation_id, u.name, u.handle, u.email, u.picture, o.name, o.personal,
	rm.id, ru.id, ru.name, left(rm.body, 200), coalesce(rm.attachments <> '[]', false), rm.deleted_at IS NOT NULL`

// messages: newest first, before a time (nil: the newest).
func (s *Store) messages(ctx context.Context, where string, id string, before *time.Time, limit int) ([]Message, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+messageColumns+` FROM messages m
		LEFT JOIN users u ON u.id = m.author_id LEFT JOIN organisations o ON o.id = u.organisation_id
		LEFT JOIN messages rm ON rm.id = m.reply_to LEFT JOIN users ru ON ru.id = rm.author_id
		WHERE `+where+` AND ($2::timestamptz IS NULL OR m.created_at < $2)
		ORDER BY m.created_at DESC LIMIT $3`, id, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Message, error) {
		var m Message
		var uid, org, name, handle, email, pic, orgName *string
		var personal *bool
		var rid, ruid, runame, rbody *string
		var ratt, rdel bool
		err := r.Scan(&m.ID, &m.ChatID, &m.ChannelID, &m.Body, &m.Attachments, &m.CreatedAt, &m.EditedAt, &m.Deleted, &m.MentionIDs,
			&uid, &org, &name, &handle, &email, &pic, &orgName, &personal,
			&rid, &ruid, &runame, &rbody, &ratt, &rdel)
		if rid != nil {
			m.ReplyTo = &Reply{ID: *rid, Attachments: ratt, Deleted: rdel}
			if ruid != nil {
				m.ReplyTo.AuthorID, m.ReplyTo.AuthorName = *ruid, *runame
			}
			if rbody != nil && !rdel {
				m.ReplyTo.Body = *rbody
			}
			if rdel {
				m.ReplyTo.Attachments = false
			}
		}
		if uid != nil {
			m.Author = &User{ID: *uid, OrganisationID: *org, Name: *name, Picture: *pic, Organisation: *orgName,
				Personal: *personal}
			if handle != nil {
				m.Author.Handle = *handle
			}
		}
		if m.Deleted {
			m.Body, m.Attachments, m.MentionIDs = "", json.RawMessage("[]"), nil
		}
		return m, err
	})
}

func (s *Store) ChatMessages(ctx context.Context, chatID string, before *time.Time, limit int) ([]Message, error) {
	return s.messages(ctx, `m.chat_id = $1`, chatID, before, limit)
}

func (s *Store) ChannelMessages(ctx context.Context, channelID string, before *time.Time, limit int) ([]Message, error) {
	return s.messages(ctx, `m.channel_id = $1`, channelID, before, limit)
}

func (s *Store) MessageByID(ctx context.Context, id string) (*Message, error) {
	ms, err := s.messages(ctx, `m.id = $1`, id, nil, 1)
	if err != nil {
		return nil, err
	}
	if len(ms) == 0 {
		return nil, ErrNotFound
	}
	return &ms[0], nil
}

// AddMessage posts a message in a chat (chatID) or a channel (channelID).
func (s *Store) AddMessage(ctx context.Context, chatID, channelID *string, authorID, body string,
	attachments json.RawMessage, mentions []string, replyTo string) (*Message, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var id string
	// A reply only to a message in the same chat or channel (anything else: not a reply).
	if err := tx.QueryRow(ctx, `INSERT INTO messages (chat_id, channel_id, author_id, body, attachments, mentions, reply_to)
		VALUES ($1, $2, $3, $4, $5, $6::uuid[], (SELECT id FROM messages WHERE id = nullif($7, '')::uuid
			AND chat_id IS NOT DISTINCT FROM $1 AND channel_id IS NOT DISTINCT FROM $2)) RETURNING id`,
		chatID, channelID, authorID, body, attachments, nonNil(mentions), replyTo).Scan(&id); err != nil {
		return nil, err
	}
	if chatID != nil {
		if _, err := tx.Exec(ctx, `UPDATE chats SET active_at = now() WHERE id = $1`, *chatID); err != nil {
			return nil, err
		}
		// Sending a message means you've read the chat.
		if _, err := tx.Exec(ctx, `UPDATE chat_members SET read_at = now() WHERE chat_id = $1 AND user_id = $2`,
			*chatID, authorID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.MessageByID(ctx, id)
}

func (s *Store) EditMessage(ctx context.Context, id, authorID, body string, mentions []string) error {
	tag, err := s.DB.Exec(ctx, `UPDATE messages SET body = $3, mentions = $4::uuid[], edited_at = now() WHERE id = $1 AND author_id = $2
		AND deleted_at IS NULL`, id, authorID, body, nonNil(mentions))
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) DeleteMessage(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `UPDATE messages SET deleted_at = now() WHERE id = $1`, id)
	return err
}
