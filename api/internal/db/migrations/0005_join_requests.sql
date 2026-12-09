-- Servers that need an admin's approval to join: listed for everyone in the
-- organisation (open), who ask to join; an owner or admin says yes or no.
ALTER TABLE servers ADD COLUMN approval BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE server_join_requests (
    server_id  UUID NOT NULL REFERENCES servers (id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (server_id, user_id)
);
