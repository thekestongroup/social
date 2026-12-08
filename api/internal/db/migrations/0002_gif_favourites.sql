-- GIFs someone has starred, to find again quickly (like Discord's
-- favourites). Giphy links, as they came from GET /api/gifs.
CREATE TABLE gif_favourites (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    url        text NOT NULL,
    preview    text NOT NULL DEFAULT '',
    width      int NOT NULL DEFAULT 0,
    height     int NOT NULL DEFAULT 0,
    title      text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, url)
);
CREATE INDEX gif_favourites_newest ON gif_favourites (user_id, created_at DESC);
