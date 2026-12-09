-- Limited reactions (Keston Admin → Apps → Keston Social): react only with
-- a set list of emoji. Kept like can_edit; personal accounts never are.
ALTER TABLE users ADD COLUMN limit_reactions BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE users ADD COLUMN reaction_set TEXT NOT NULL DEFAULT 'work';
