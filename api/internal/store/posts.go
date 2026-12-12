package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ── Posts: the feed, videos and Shorts ──────────────────────────────────

type Post struct {
	ID          string          `json:"id"`
	Author      User            `json:"author"`
	Kind        string          `json:"kind"` // post, video, short
	Title       string          `json:"title,omitempty"`
	Body        string          `json:"body"`
	Attachments json.RawMessage `json:"attachments"`
	Public      bool            `json:"public"`
	ReplyTo     *string         `json:"replyTo,omitempty"`
	// Whose post it replies to ("Replying to @ben"), when the viewer may
	// see that post.
	ReplyingTo *ReplyingTo `json:"replyingTo,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
	EditedAt   *time.Time  `json:"editedAt,omitempty"`
	Likes      int         `json:"likes"`
	Liked      bool        `json:"liked"`
	Replies    int         `json:"replies"`
	Reposts    int         `json:"reposts"`
	Reposted   bool        `json:"reposted"`
	Bookmarked bool        `json:"bookmarked"`
	// RepostedBy: the viewer (first) and people they follow who reposted
	// it, most recent first (a few), for "Bob reposted".
	RepostedBy []ReplyingTo `json:"repostedBy"`
	// FeedAt: when it reached the viewer's feed (its time, or when someone
	// they follow reposted it), for loading older ones.
	FeedAt time.Time `json:"feedAt"`
	// Who it mentions (IDs, then filled in by the API).
	MentionIDs []string `json:"-"`
	Mentions   []User   `json:"mentions"`
	// Filled in by the API, for whoever's looking.
	Reactions []Reaction `json:"reactions"`
}

type ReplyingTo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Handle string `json:"handle,omitempty"`
}

// Viewer is who's looking: what they may see depends on their organisation.
type Viewer struct {
	UserID, OrganisationID string
	// Their organisation lets them see public posts.
	Public bool
}

// visible: posts from the viewer's organisation, and public ones if they may
// see those. $1 is the viewer, $2 their organisation, $3 whether they see
// public posts. A video or Short still being processed isn't live yet: only
// its author sees it (they're told when it's live).
const visible = `p.deleted_at IS NULL AND (p.organisation_id = $2 OR (p.public AND $3))
	AND (p.author_id = $1 OR NOT EXISTS (SELECT 1 FROM jsonb_array_elements(p.attachments) pa
		JOIN media pm ON pm.id::text = pa->>'mediaId' WHERE pm.status = 'processing'))
	AND NOT EXISTS (SELECT 1 FROM user_blocks ub
		WHERE (ub.blocker_id = $1 AND ub.blocked_id = p.author_id) OR (ub.blocker_id = p.author_id AND ub.blocked_id = $1))`

// LivePost: a post whose video has just finished processing, for telling
// its author it's live.
type LivePost struct {
	ID, Kind, Title, Body, AuthorID string
}

// PostsUsingMedia: the posts with mediaID attached (normally one).
func (s *Store) PostsUsingMedia(ctx context.Context, mediaID string) ([]LivePost, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, kind, coalesce(title, ''), body, author_id FROM posts
		WHERE deleted_at IS NULL AND attachments @> jsonb_build_array(jsonb_build_object('mediaId', $1::text))`, mediaID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (LivePost, error) {
		var p LivePost
		return p, r.Scan(&p.ID, &p.Kind, &p.Title, &p.Body, &p.AuthorID)
	})
}

// followed: people the viewer ($1) follows.
const followed = `(SELECT followee_id FROM follows WHERE follower_id = $1)`

// postCols: a post's columns, with feedAt (when it reached the viewer).
func postCols(feedAt string) string {
	return `p.id, p.kind, p.title, p.body, p.attachments, p.public, p.reply_to, p.created_at, p.edited_at, p.mentions::text[],
	(SELECT count(*) FROM post_likes l WHERE l.post_id = p.id),
	EXISTS (SELECT 1 FROM post_likes l WHERE l.post_id = p.id AND l.user_id = $1),
	(SELECT count(*) FROM posts r WHERE r.reply_to = p.id AND r.deleted_at IS NULL),
	(SELECT count(*) FROM post_reposts rp WHERE rp.post_id = p.id),
	EXISTS (SELECT 1 FROM post_reposts rp WHERE rp.post_id = p.id AND rp.user_id = $1),
	(SELECT coalesce(json_agg(json_build_object('id', x.id, 'name', x.name, 'handle', coalesce(x.handle, ''))), '[]')
		FROM (SELECT ru.id, ru.name, ru.handle FROM post_reposts rp JOIN users ru ON ru.id = rp.user_id
			WHERE rp.post_id = p.id AND (rp.user_id = $1 OR rp.user_id IN ` + followed + `)
			ORDER BY rp.user_id = $1 DESC, rp.created_at DESC LIMIT 3) x),
	EXISTS (SELECT 1 FROM post_bookmarks b WHERE b.post_id = p.id AND b.user_id = $1),
	` + feedAt + `,` + postColumnsRest
}

var postColumns = postCols("p.created_at")

const postColumnsRest = `
	u.id, u.organisation_id, u.name, coalesce(u.handle, ''), u.picture, o.name, o.personal,
	(SELECT json_build_object('id', pu.id, 'name', pu.name, 'handle', coalesce(pu.handle, ''))
		FROM posts pp JOIN users pu ON pu.id = pp.author_id
		WHERE pp.id = p.reply_to AND pp.deleted_at IS NULL AND (pp.organisation_id = $2 OR (pp.public AND $3)))`

func scanPosts(rows pgx.Rows, err error) ([]Post, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Post, error) {
		var p Post
		var replyingTo, repostedBy []byte
		err := r.Scan(&p.ID, &p.Kind, &p.Title, &p.Body, &p.Attachments, &p.Public, &p.ReplyTo, &p.CreatedAt, &p.EditedAt, &p.MentionIDs,
			&p.Likes, &p.Liked, &p.Replies, &p.Reposts, &p.Reposted, &repostedBy, &p.Bookmarked, &p.FeedAt, &p.Author.ID, &p.Author.OrganisationID, &p.Author.Name, &p.Author.Handle, &p.Author.Picture,
			&p.Author.Organisation, &p.Author.Personal, &replyingTo)
		if err == nil {
			err = json.Unmarshal(repostedBy, &p.RepostedBy)
		}
		if err == nil && replyingTo != nil {
			p.ReplyingTo = new(ReplyingTo)
			err = json.Unmarshal(replyingTo, p.ReplyingTo)
		}
		return p, err
	})
}

// FeedQuery: which posts.
type FeedQuery struct {
	Kind string // post, video or short
	// Following: only from people the viewer follows (and themselves).
	Following bool
	// Author: only theirs.
	Author string
	// Tag: only with this hashtag (lowercase, no #). Replies too.
	Tag    string
	Before *time.Time
	Limit  int
}

// Feed: posts the viewer may see, newest first (not replies). Following:
// theirs and their followees', and what they or their followees reposted,
// at the time it reached them.
func (s *Store) Feed(ctx context.Context, v Viewer, q FeedQuery) ([]Post, error) {
	at := "p.created_at"
	if q.Following {
		at = `greatest(CASE WHEN p.author_id = $1 OR p.author_id IN ` + followed + ` THEN p.created_at END,
			(SELECT max(rp.created_at) FROM post_reposts rp WHERE rp.post_id = p.id AND (rp.user_id = $1 OR rp.user_id IN ` + followed + `)))`
	}
	where := visible + ` AND p.kind = $4 AND ($5::timestamptz IS NULL OR ` + at + ` < $5)`
	args := []any{v.UserID, v.OrganisationID, v.Public, q.Kind, q.Before, q.Limit}
	if q.Tag != "" {
		args = append(args, q.Tag)
		where += fmt.Sprintf(` AND p.id IN (SELECT post_id FROM post_tags WHERE tag = $%d)`, len(args))
	} else {
		where += ` AND p.reply_to IS NULL`
	}
	if q.Following {
		where += ` AND ` + at + ` IS NOT NULL`
	}
	if q.Author != "" {
		args = append(args, q.Author)
		where += fmt.Sprintf(` AND p.author_id = $%d`, len(args))
	}
	return scanPosts(s.DB.Query(ctx, `SELECT `+postCols(at)+` FROM posts p
		JOIN users u ON u.id = p.author_id JOIN organisations o ON o.id = u.organisation_id
		WHERE `+where+` ORDER BY `+at+` DESC LIMIT $6`, args...))
}

// Post, if the viewer may see it.
func (s *Store) Post(ctx context.Context, v Viewer, id string) (*Post, error) {
	list, err := scanPosts(s.DB.Query(ctx, `SELECT `+postColumns+` FROM posts p
		JOIN users u ON u.id = p.author_id JOIN organisations o ON o.id = u.organisation_id
		WHERE `+visible+` AND p.id = $4`, v.UserID, v.OrganisationID, v.Public, id))
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// Replies to a post the viewer may see, oldest first.
func (s *Store) Replies(ctx context.Context, v Viewer, id string) ([]Post, error) {
	return scanPosts(s.DB.Query(ctx, `SELECT `+postColumns+` FROM posts p
		JOIN users u ON u.id = p.author_id JOIN organisations o ON o.id = u.organisation_id
		WHERE `+visible+` AND p.reply_to = $4 ORDER BY p.created_at LIMIT 500`, v.UserID, v.OrganisationID, v.Public, id))
}

type NewPost struct {
	AuthorID, OrganisationID, Kind, Title, Body string
	Attachments                                 json.RawMessage
	Public                                      bool
	ReplyTo                                     *string
	// The people it mentions, and its hashtags.
	Mentions, Tags []string
}

func (s *Store) CreatePost(ctx context.Context, p NewPost) (string, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO posts (author_id, organisation_id, kind, title, body, attachments, public, reply_to, mentions)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::uuid[]) RETURNING id`, p.AuthorID, p.OrganisationID, p.Kind, p.Title, p.Body,
		p.Attachments, p.Public, p.ReplyTo, nonNil(p.Mentions)).Scan(&id); err != nil {
		return "", err
	}
	if len(p.Tags) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO post_tags (post_id, tag) SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING`,
			id, p.Tags); err != nil {
			return "", err
		}
	}
	return id, tx.Commit(ctx)
}

// PostAuthor: who wrote it, and their organisation.
func (s *Store) PostAuthor(ctx context.Context, id string) (author, org string, err error) {
	err = s.DB.QueryRow(ctx, `SELECT author_id, organisation_id FROM posts WHERE id = $1 AND deleted_at IS NULL`, id).
		Scan(&author, &org)
	return author, org, notFound(err)
}

func (s *Store) DeletePost(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `UPDATE posts SET deleted_at = now() WHERE id = $1`, id)
	return err
}

// EditPost updates a post's title, body, mentions, and hashtags, setting
// edited_at to now.
func (s *Store) EditPost(ctx context.Context, id, title, body string, mentions, tags []string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE posts SET title = $2, body = $3, mentions = $4::uuid[], edited_at = now()
		WHERE id = $1 AND deleted_at IS NULL`, id, title, body, nonNil(mentions))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM post_tags WHERE post_id = $1`, id); err != nil {
		return err
	}
	if len(tags) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO post_tags (post_id, tag) SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING`,
			id, tags); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Repost: userID shares (or stops sharing) postID with their followers.
func (s *Store) Repost(ctx context.Context, postID, userID string, on bool) error {
	var err error
	if on {
		_, err = s.DB.Exec(ctx, `INSERT INTO post_reposts (post_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			postID, userID)
	} else {
		_, err = s.DB.Exec(ctx, `DELETE FROM post_reposts WHERE post_id = $1 AND user_id = $2`, postID, userID)
	}
	return err
}

func (s *Store) Like(ctx context.Context, postID, userID string, on bool) error {
	var err error
	if on {
		_, err = s.DB.Exec(ctx, `INSERT INTO post_likes (post_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			postID, userID)
	} else {
		_, err = s.DB.Exec(ctx, `DELETE FROM post_likes WHERE post_id = $1 AND user_id = $2`, postID, userID)
	}
	return err
}

// Bookmark saves or removes postID in userID's bookmarks.
func (s *Store) Bookmark(ctx context.Context, postID, userID string, on bool) error {
	var err error
	if on {
		_, err = s.DB.Exec(ctx, `INSERT INTO post_bookmarks (post_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			postID, userID)
	} else {
		_, err = s.DB.Exec(ctx, `DELETE FROM post_bookmarks WHERE post_id = $1 AND user_id = $2`, postID, userID)
	}
	return err
}

// BookmarkedPosts lists posts the viewer has bookmarked, most recently bookmarked first.
func (s *Store) BookmarkedPosts(ctx context.Context, v Viewer, before *time.Time, limit int) ([]Post, error) {
	return scanPosts(s.DB.Query(ctx, `SELECT `+postCols("b.created_at")+` FROM posts p
		JOIN post_bookmarks b ON b.post_id = p.id AND b.user_id = $1
		JOIN users u ON u.id = p.author_id JOIN organisations o ON o.id = u.organisation_id
		WHERE `+visible+` AND ($4::timestamptz IS NULL OR b.created_at < $4)
		ORDER BY b.created_at DESC LIMIT $5`,
		v.UserID, v.OrganisationID, v.Public, before, limit))
}
