CREATE TABLE IF NOT EXISTS link_previews (
    url         text PRIMARY KEY,
    title       text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    image_url   text NOT NULL DEFAULT '',
    site_name   text NOT NULL DEFAULT '',
    fetched_at  timestamptz NOT NULL DEFAULT now()
);
