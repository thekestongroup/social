-- How much each member hears about a server: every new message, only
-- @mentions and replies to them (the default), or nothing.
ALTER TABLE server_members ADD COLUMN notify TEXT NOT NULL DEFAULT 'mentions'
    CHECK (notify IN ('all', 'mentions', 'none'));
