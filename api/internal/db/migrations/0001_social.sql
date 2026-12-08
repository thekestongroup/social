-- Keston Social. People and organisations come from Keston ID; this keeps a
-- copy of what Social needs (refreshed when they sign in), and everything
-- people make here: chats, servers, posts and the files in them.

-- The server's own secrets, made on first start (e.g. the key media links
-- are signed with), so every replica has the same ones.
CREATE TABLE secrets (
    name  TEXT PRIMARY KEY,
    value BYTEA NOT NULL
);

-- An organisation in Keston ID, and what it allows its people to do here.
-- Personal accounts all belong to Keston ID's one personal organisation.
CREATE TABLE organisations (
    id            UUID PRIMARY KEY,
    name          TEXT NOT NULL DEFAULT '',
    personal      BOOLEAN NOT NULL DEFAULT false,
    -- Chat with people outside the organisation (other organisations'
    -- people and personal accounts), where their side allows it too.
    allow_outside BOOLEAN NOT NULL DEFAULT false,
    -- See and post public posts, Shorts and videos (everyone on Social).
    allow_public  BOOLEAN NOT NULL DEFAULT false,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id              UUID PRIMARY KEY, -- Keston ID's user ID
    organisation_id UUID NOT NULL REFERENCES organisations (id),
    name            TEXT NOT NULL DEFAULT '',
    email           TEXT NOT NULL DEFAULT '',
    picture         TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    seen_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX users_organisation ON users (organisation_id);
CREATE INDEX users_search ON users (lower(name) text_pattern_ops);
CREATE INDEX users_email ON users (lower(email));

-- Files people upload: pictures, voice messages, videos.
CREATE TABLE media (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK (kind IN ('image', 'voice', 'video')),
    content_type TEXT NOT NULL,
    size         BIGINT NOT NULL,
    -- Seconds, for voice messages and videos (as the uploader's browser says).
    duration     REAL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Servers: groups with channels, like Discord. An organisation's are for its
-- own people; a personal account's are for anyone it invites (or anyone at
-- all, if public).
CREATE TABLE servers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organisation_id UUID NOT NULL REFERENCES organisations (id),
    name            TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    -- Anyone who can see it may join (in an organisation: anyone there).
    open            BOOLEAN NOT NULL DEFAULT false,
    created_by      UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE server_members (
    server_id UUID NOT NULL REFERENCES servers (id) ON DELETE CASCADE,
    user_id   UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role      TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('owner', 'admin', 'member')),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (server_id, user_id)
);
CREATE INDEX server_members_user ON server_members (user_id);

CREATE TABLE channels (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    server_id  UUID NOT NULL REFERENCES servers (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    position   INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX channels_server ON channels (server_id, position);

-- Chats: one-to-one and groups.
CREATE TABLE chats (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL DEFAULT '', -- groups only
    is_group   BOOLEAN NOT NULL DEFAULT false,
    created_by UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- When its newest message was sent, to list chats newest first.
    active_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE chat_members (
    chat_id   UUID NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    user_id   UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Up to when they've read it.
    read_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (chat_id, user_id)
);
CREATE INDEX chat_members_user ON chat_members (user_id);

-- Messages, in a chat or a server's channel. attachments: what's attached,
-- [{"kind": "image"|"voice"|"video", "mediaId": …} | {"kind": "gif", "url": …,
-- "width": …, "height": …, "title": …}].
CREATE TABLE messages (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    chat_id     UUID REFERENCES chats (id) ON DELETE CASCADE,
    channel_id  UUID REFERENCES channels (id) ON DELETE CASCADE,
    author_id   UUID REFERENCES users (id) ON DELETE SET NULL,
    body        TEXT NOT NULL DEFAULT '',
    attachments JSONB NOT NULL DEFAULT '[]',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    edited_at   TIMESTAMPTZ,
    deleted_at  TIMESTAMPTZ,
    CHECK ((chat_id IS NULL) <> (channel_id IS NULL))
);
CREATE INDEX messages_chat ON messages (chat_id, created_at DESC) WHERE chat_id IS NOT NULL;
CREATE INDEX messages_channel ON messages (channel_id, created_at DESC) WHERE channel_id IS NOT NULL;

-- Posts: the feed (text, pictures, GIFs), videos and Shorts, and replies to
-- any of them (reply_to). public: everyone on Social can see it; otherwise
-- only the author's organisation (personal accounts' posts are always public).
CREATE TABLE posts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    author_id       UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    organisation_id UUID NOT NULL REFERENCES organisations (id),
    kind            TEXT NOT NULL DEFAULT 'post' CHECK (kind IN ('post', 'video', 'short')),
    title           TEXT NOT NULL DEFAULT '', -- videos
    body            TEXT NOT NULL DEFAULT '',
    attachments     JSONB NOT NULL DEFAULT '[]',
    public          BOOLEAN NOT NULL DEFAULT false,
    reply_to        UUID REFERENCES posts (id) ON DELETE CASCADE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ
);
CREATE INDEX posts_feed ON posts (created_at DESC) WHERE reply_to IS NULL AND deleted_at IS NULL;
CREATE INDEX posts_author ON posts (author_id, created_at DESC);
CREATE INDEX posts_replies ON posts (reply_to, created_at) WHERE reply_to IS NOT NULL;

CREATE TABLE post_likes (
    post_id    UUID NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);

CREATE TABLE follows (
    follower_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    followee_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (follower_id, followee_id),
    CHECK (follower_id <> followee_id)
);
CREATE INDEX follows_followee ON follows (followee_id);
