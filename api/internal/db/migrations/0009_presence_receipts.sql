-- Online, away and last seen (like Teams and WhatsApp), and read receipts.
--
-- active_at: the last moment Keston Social was open (its live events stream
-- connected). online_until: while the stream's open, a minute ahead, renewed
-- every 25 seconds; when it closes, now. away: open but not in use (hidden,
-- or no input for 5 minutes), as the app says.
ALTER TABLE users ADD COLUMN active_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN online_until TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN away BOOLEAN NOT NULL DEFAULT false;

-- A personal account's own choices (Settings → Privacy). In an organisation,
-- its settings in Keston Admin decide instead (the columns below).
ALTER TABLE users ADD COLUMN last_seen TEXT NOT NULL DEFAULT 'everyone'
    CHECK (last_seen IN ('no_one', 'friends', 'everyone'));
ALTER TABLE users ADD COLUMN read_receipts BOOLEAN NOT NULL DEFAULT true;

-- Their organisation's settings (Keston Admin → Apps → Keston Social), kept
-- like can_edit. emails was never kept, so colleagues' addresses weren't
-- shown even where the organisation allowed it.
ALTER TABLE users ADD COLUMN emails BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN org_presence BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN org_receipts BOOLEAN NOT NULL DEFAULT true;
