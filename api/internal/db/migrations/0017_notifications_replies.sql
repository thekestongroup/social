-- Replies: a message can answer an earlier one in the same chat or channel
-- (shown as a quote above it). Kept if the original's deleted (it shows as
-- deleted); gone with it if it's removed altogether.
ALTER TABLE messages ADD COLUMN reply_to UUID REFERENCES messages (id) ON DELETE SET NULL;

-- Notifications: what the bell lists for someone. New messages (one per
-- chat, the latest, with how many), mentions, replies and reactions to
-- their messages. data: what to show (who, where, the text, the emoji),
-- the same as the notification sent to their devices.
CREATE TABLE notifications (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    -- What it's about: chat-…, channel-…, post-…, or message-… (reactions).
    tag        TEXT NOT NULL,
    actor_id   UUID REFERENCES users (id) ON DELETE CASCADE,
    message_id UUID REFERENCES messages (id) ON DELETE CASCADE,
    emoji      TEXT NOT NULL DEFAULT '',
    data       JSONB NOT NULL,
    count      INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at    TIMESTAMPTZ
);
CREATE INDEX notifications_user ON notifications (user_id, created_at DESC);
-- New messages: one per chat, brought to the top by each new one.
CREATE UNIQUE INDEX notifications_chat_messages ON notifications (user_id, tag) WHERE kind = 'message';
