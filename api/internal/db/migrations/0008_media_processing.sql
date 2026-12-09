-- Videos are processed after upload, like YouTube and TikTok do: turned into
-- a ladder of sizes (1080p down to 360p) streamed with HLS, with a poster
-- picture, and the original then removed. Big videos are uploaded in parts,
-- so an upload that drops on a slow connection carries on where it stopped.
--
--   status: uploading (parts still coming), processing (waiting for or in
--   the worker; the original plays meanwhile), ready, or failed (processing
--   gave up: the original is kept and plays).
ALTER TABLE media
    ADD COLUMN status        TEXT NOT NULL DEFAULT 'ready'
        CHECK (status IN ('uploading', 'processing', 'ready', 'failed')),
    -- An HLS ladder at <id>/hls/master.m3u8, and a poster at <id>/poster.jpg.
    ADD COLUMN stream        BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN poster        BOOLEAN NOT NULL DEFAULT false,
    -- The uploaded file itself is still kept (at <id>).
    ADD COLUMN original      BOOLEAN NOT NULL DEFAULT true,
    -- The worker that took it, and when (taken again after an hour).
    ADD COLUMN processing_at TIMESTAMPTZ,
    ADD COLUMN attempts      INT NOT NULL DEFAULT 0;

-- The parts of an upload received so far.
CREATE TABLE media_parts (
    media_id UUID NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    n        INT NOT NULL,
    size     BIGINT NOT NULL,
    PRIMARY KEY (media_id, n)
);

CREATE INDEX media_to_process ON media (created_at) WHERE status = 'processing';
CREATE INDEX media_uploading ON media (created_at) WHERE status = 'uploading';

-- Videos already uploaded get processed too.
UPDATE media SET status = 'processing' WHERE kind = 'video';
