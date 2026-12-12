package store

import (
	"context"
	"errors"
	"fmt"
)

// nonNil: an empty list rather than nil (NULL), for array columns.
func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// UsersByHandles: the people with these usernames (the ones Keston Social
// knows about).
func (s *Store) UsersByHandles(ctx context.Context, handles []string) ([]User, error) {
	if len(handles) == 0 {
		return nil, nil
	}
	return scanUsers(s.DB.Query(ctx, `SELECT `+userColumns+` FROM users u JOIN organisations o ON o.id = u.organisation_id
		WHERE u.handle = ANY($1)`, handles))
}

// UsersByIDs: these people, in no particular order.
func (s *Store) UsersByIDs(ctx context.Context, ids []string) ([]User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return scanUsers(s.DB.Query(ctx, `SELECT `+userColumns+` FROM users u JOIN organisations o ON o.id = u.organisation_id
		WHERE u.id = ANY($1::uuid[])`, ids))
}

// Who may mention a personal account (Settings → Privacy). Friends: people
// who follow each other.
const (
	MentionsNoOne            = "no_one"
	MentionsFriends          = "friends"
	MentionsFriendsOfFriends = "friends_of_friends" // the default
	MentionsEveryone         = "everyone"
)

func ValidMentions(v string) bool {
	return v == MentionsNoOne || v == MentionsFriends || v == MentionsFriendsOfFriends || v == MentionsEveryone
}

// Mentions: who may mention userID.
func (s *Store) Mentions(ctx context.Context, userID string) (string, error) {
	var v string
	err := s.DB.QueryRow(ctx, `SELECT mentions FROM users WHERE id = $1`, userID).Scan(&v)
	return v, notFound(err)
}

func (s *Store) SetMentions(ctx context.Context, userID, v string) error {
	if !ValidMentions(v) {
		return errors.New("store: mentions: " + v)
	}
	_, err := s.DB.Exec(ctx, `UPDATE users SET mentions = $2 WHERE id = $1`, userID, v)
	return err
}

// mutual(a, b): a and b follow each other (they're friends).
const mutual = `EXISTS (SELECT 1 FROM follows f1 JOIN follows f2 ON f2.follower_id = f1.followee_id AND f2.followee_id = f1.follower_id
	WHERE f1.follower_id = %[1]s AND f1.followee_id = %[2]s)`

// MayMention: from may @mention to. A personal account decides who may
// (Settings → Privacy); someone in an organisation can be mentioned by
// anyone who can see them (their organisation decides that).
func (s *Store) MayMention(ctx context.Context, from, to *User) (bool, error) {
	if from.ID == to.ID {
		return true, nil
	}
	if blocked, err := s.BlockedBetween(ctx, from.ID, to.ID); err != nil {
		return false, err
	} else if blocked {
		return false, nil
	}
	if !to.Personal {
		return true, nil
	}
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT CASE t.mentions
		WHEN 'everyone' THEN true
		WHEN 'no_one' THEN false
		WHEN 'friends' THEN `+fmt.Sprintf(mutual, "$1", "$2")+`
		ELSE `+fmt.Sprintf(mutual, "$1", "$2")+` OR EXISTS (
			-- A friend of a friend: from and z are friends, and z and to are.
			SELECT 1 FROM follows a JOIN follows a2 ON a2.follower_id = a.followee_id AND a2.followee_id = a.follower_id
			JOIN follows b ON b.follower_id = a.followee_id
			JOIN follows b2 ON b2.follower_id = b.followee_id AND b2.followee_id = b.follower_id
			WHERE a.follower_id = $1 AND b.followee_id = $2)
		END FROM users t WHERE t.id = $2`, from.ID, to.ID).Scan(&ok)
	return ok, notFound(err)
}
