package store

import (
	"context"

	"github.com/thekestongroup/social/api/internal/linkpreview"
)

// LinkPreview returns a cached OpenGraph preview fetched within the last 24 hours.
func (s *Store) LinkPreview(ctx context.Context, rawURL string) (*linkpreview.Preview, error) {
	var p linkpreview.Preview
	err := s.DB.QueryRow(ctx, `SELECT url, title, description, image_url, site_name, fetched_at
		FROM link_previews
		WHERE url = $1 AND fetched_at > now() - interval '24 hours'`, rawURL).
		Scan(&p.URL, &p.Title, &p.Description, &p.ImageURL, &p.SiteName, &p.FetchedAt)
	if err != nil {
		return nil, notFound(err)
	}
	return &p, nil
}

// SaveLinkPreview inserts or refreshes a cached link preview.
func (s *Store) SaveLinkPreview(ctx context.Context, p linkpreview.Preview) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO link_previews (url, title, description, image_url, site_name, fetched_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (url) DO UPDATE SET
			title = EXCLUDED.title,
			description = EXCLUDED.description,
			image_url = EXCLUDED.image_url,
			site_name = EXCLUDED.site_name,
			fetched_at = now()`,
		p.URL, p.Title, p.Description, p.ImageURL, p.SiteName)
	return err
}
