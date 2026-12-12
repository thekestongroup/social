-- Double-tapping a message reacts with this (set by holding an emoji in the
-- message's menu on a phone).
ALTER TABLE users ADD COLUMN double_tap_reaction TEXT NOT NULL DEFAULT '❤️';
