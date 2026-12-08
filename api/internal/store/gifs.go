package store

import (
	"context"
	"time"
)

// GifFavourite is a GIF someone has starred.
type GifFavourite struct {
	URL       string
	Preview   string
	Width     int
	Height    int
	Title     string
	CreatedAt time.Time
}

// MaxGifFavourites: how many GIFs one person can star.
const MaxGifFavourites = 500

// GifFavourites: someone's starred GIFs, newest first.
func (s *Store) GifFavourites(ctx context.Context, userID string) ([]GifFavourite, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT url, preview, width, height, title, created_at FROM gif_favourites
		WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`, userID, MaxGifFavourites)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []GifFavourite{}
	for rows.Next() {
		var g GifFavourite
		if err := rows.Scan(&g.URL, &g.Preview, &g.Width, &g.Height, &g.Title, &g.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, g)
	}
	return list, rows.Err()
}

// FavouriteGif stars a GIF (again: it moves to the top). False if they
// already have the most they can.
func (s *Store) FavouriteGif(ctx context.Context, userID string, g GifFavourite) (bool, error) {
	tag, err := s.DB.Exec(ctx, `
		INSERT INTO gif_favourites (user_id, url, preview, width, height, title)
		SELECT $1, $2, $3, $4, $5, $6
		WHERE (SELECT count(*) FROM gif_favourites WHERE user_id = $1 AND url <> $2) < $7
		ON CONFLICT (user_id, url) DO UPDATE SET created_at = now()`,
		userID, g.URL, g.Preview, g.Width, g.Height, g.Title, MaxGifFavourites)
	return tag.RowsAffected() > 0, err
}

// UnfavouriteGif takes a GIF's star off.
func (s *Store) UnfavouriteGif(ctx context.Context, userID, url string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM gif_favourites WHERE user_id = $1 AND url = $2`, userID, url)
	return err
}
