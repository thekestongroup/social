-- Muting a chat: no notifications from it (on the bell or devices), and it
-- doesn't count towards the number on the app's icon, until muted_until
-- ('infinity': until it's turned back on).
ALTER TABLE chat_members ADD COLUMN muted_until TIMESTAMPTZ;
