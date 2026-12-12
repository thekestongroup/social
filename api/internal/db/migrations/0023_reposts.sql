-- Reposts, like TikTok: sharing someone's post (a post, video or Short)
-- with your followers. It shows in their Following feed, labelled with who
-- they follow that reposted it.
CREATE TABLE post_reposts (
    post_id    UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);
CREATE INDEX post_reposts_user ON post_reposts (user_id, created_at DESC);
