-- Usernames (@handle), from Keston ID: the same in every Keston app. A copy,
-- like names: kept up to date when someone uses Keston Social, or their
-- organisation's directory is read. Unique in Keston ID; here a username
-- that's moved to someone else is taken off whoever had it.
ALTER TABLE users ADD COLUMN handle TEXT;
CREATE UNIQUE INDEX users_handle ON users (handle);

-- Who may mention someone (@them), for personal accounts (Settings →
-- Privacy). Friends: people who follow each other.
ALTER TABLE users ADD COLUMN mentions TEXT NOT NULL DEFAULT 'friends_of_friends'
    CHECK (mentions IN ('no_one', 'friends', 'friends_of_friends', 'everyone'));

-- Hashtags in posts (#keston): lowercase, without the #.
CREATE TABLE post_tags (
    post_id UUID NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    tag     TEXT NOT NULL,
    PRIMARY KEY (post_id, tag)
);
CREATE INDEX post_tags_tag ON post_tags (tag);

-- Who a message or post mentions: the people its @usernames were when it was
-- written (and edited), and only those its author was allowed to mention.
ALTER TABLE messages ADD COLUMN mentions UUID[] NOT NULL DEFAULT '{}';
ALTER TABLE posts ADD COLUMN mentions UUID[] NOT NULL DEFAULT '{}';
