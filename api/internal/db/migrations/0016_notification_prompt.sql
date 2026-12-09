-- "No, don't ask me again" on the app's "Turn on notifications" prompt: it's
-- asked once on each device, and never again on any once this is set.
ALTER TABLE users ADD COLUMN no_notification_prompt boolean NOT NULL DEFAULT false;
