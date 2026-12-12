CREATE TABLE IF NOT EXISTS server_invites (
    code       text PRIMARY KEY,
    server_id  uuid NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    max_uses   integer NOT NULL DEFAULT 0 CHECK (max_uses >= 0),
    uses       integer NOT NULL DEFAULT 0 CHECK (uses >= 0),
    expires_at timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS server_invites_server_idx ON server_invites (server_id, created_at DESC);
