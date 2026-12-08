-- What each person can do, from their organisation's Keston Social settings
-- in Keston Admin (Keston ID works them out; see internal/appsettings),
-- refreshed as they use Social. Until then: Social's defaults. Personal
-- accounts can always message people outside and post publicly.
ALTER TABLE users
    ADD COLUMN can_edit    BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN edit_window TEXT NOT NULL DEFAULT '1h',
    ADD COLUMN outside     BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN public      BOOLEAN NOT NULL DEFAULT FALSE;

-- Set per person in Keston Admin now, not per organisation in Social.
ALTER TABLE organisations
    DROP COLUMN allow_outside,
    DROP COLUMN allow_public;
