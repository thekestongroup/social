-- Which parts of a voice message each person has listened to, so the app
-- shows what they heard (and, like read receipts, the others in the chat see
-- how far they got). ranges: [[start, end], …] in seconds, sorted and joined
-- up, kept short by the API. position: where they were last.
CREATE TABLE voice_listens (
    message_id UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    media_id   UUID NOT NULL,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ranges     JSONB NOT NULL DEFAULT '[]',
    position   REAL NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (message_id, media_id, user_id)
);
