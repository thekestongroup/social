-- Voice messages one after another play on by themselves (Settings → Voice
-- messages). On unless turned off.
ALTER TABLE users ADD COLUMN auto_continue_voice BOOLEAN NOT NULL DEFAULT true;
