-- Notifications (Web Push): each device someone's turned them on for. The
-- endpoint is the push service's address for that device (Apple's, Google's,
-- Mozilla's); p256dh and auth encrypt what's sent, so only it can read it.
CREATE TABLE push_subscriptions (
    endpoint   TEXT PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    p256dh     TEXT NOT NULL,
    auth       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX push_subscriptions_user ON push_subscriptions (user_id);
