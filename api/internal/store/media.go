package store

import (
	"context"
	"time"
)

// Media is an uploaded file: a picture, voice message or video.
type Media struct {
	ID          string    `json:"id"`
	OwnerID     string    `json:"-"`
	Kind        string    `json:"kind"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
	Duration    *float32  `json:"duration,omitempty"`
	Width       int       `json:"width,omitempty"`
	Height      int       `json:"height,omitempty"`
	CreatedAt   time.Time `json:"-"`
	// uploading, processing, ready or failed (see migration 0008).
	Status string `json:"status"`
	// A video's HLS stream and poster have been made; Original: the file as
	// uploaded is still kept.
	Stream   bool `json:"-"`
	Poster   bool `json:"-"`
	Original bool `json:"-"`
	Attempts int  `json:"-"`
	// A ThumbHash (base64) of the picture or video poster; nil: not made yet.
	Placeholder *string `json:"-"`
	// A voice message's loudness, media.WaveformBars levels from 0 to 1; nil:
	// not made yet, empty: couldn't be.
	Waveform []float32 `json:"-"`
}

const mediaColumns = `id, owner_id, kind, content_type, size, duration, coalesce(width, 0), coalesce(height, 0), created_at,
	status, stream, poster, original, attempts, placeholder, waveform`

func scanMedia(row interface{ Scan(...any) error }, m *Media) error {
	return row.Scan(&m.ID, &m.OwnerID, &m.Kind, &m.ContentType, &m.Size, &m.Duration, &m.Width, &m.Height, &m.CreatedAt,
		&m.Status, &m.Stream, &m.Poster, &m.Original, &m.Attempts, &m.Placeholder, &m.Waveform)
}

// CreateMedia: a new file, its status m.Status ("" for ready).
func (s *Store) CreateMedia(ctx context.Context, m *Media) error {
	if m.Status == "" {
		m.Status = "ready"
	}
	return s.DB.QueryRow(ctx, `INSERT INTO media (owner_id, kind, content_type, size, duration, width, height, status)
		VALUES ($1, $2, $3, $4, $5, nullif($6, 0), nullif($7, 0), $8)
		RETURNING id, created_at`, m.OwnerID, m.Kind, m.ContentType, m.Size, m.Duration, m.Width, m.Height, m.Status).
		Scan(&m.ID, &m.CreatedAt)
}

func (s *Store) Media(ctx context.Context, id string) (*Media, error) {
	var m Media
	err := scanMedia(s.DB.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE id = $1`, id), &m)
	return &m, notFound(err)
}

// MediaByID: the files with these IDs (missing ones left out).
func (s *Store) MediaByID(ctx context.Context, ids []string) (map[string]*Media, error) {
	out := map[string]*Media{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT `+mediaColumns+` FROM media WHERE id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m Media
		if err := scanMedia(rows, &m); err != nil {
			return nil, err
		}
		out[m.ID] = &m
	}
	return out, rows.Err()
}

func (s *Store) DeleteMedia(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM media WHERE id = $1`, id)
	return err
}

// ── Uploads in parts ────────────────────────────────────────────────────

// AddPart: part n of an upload has arrived.
func (s *Store) AddPart(ctx context.Context, id string, n int, size int64) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO media_parts (media_id, n, size) VALUES ($1, $2, $3)
		ON CONFLICT (media_id, n) DO UPDATE SET size = excluded.size`, id, n, size)
	return err
}

// Parts: the parts of an upload received so far, and how many bytes.
func (s *Store) Parts(ctx context.Context, id string) (parts []int, total int64, err error) {
	rows, err := s.DB.Query(ctx, `SELECT n, size FROM media_parts WHERE media_id = $1 ORDER BY n`, id)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	parts = []int{}
	for rows.Next() {
		var n int
		var size int64
		if err := rows.Scan(&n, &size); err != nil {
			return nil, 0, err
		}
		parts = append(parts, n)
		total += size
	}
	return parts, total, rows.Err()
}

// Uploaded: an upload's parts are all in and joined: on to processing.
func (s *Store) Uploaded(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `UPDATE media SET status = 'processing' WHERE id = $1 AND status = 'uploading'`, id)
	if err == nil {
		_, err = s.DB.Exec(ctx, `DELETE FROM media_parts WHERE media_id = $1`, id)
	}
	return err
}

// AbandonedUploads: uploads not finished within a day, removed; their IDs
// and how many parts they had (to remove those too).
func (s *Store) AbandonedUploads(ctx context.Context) (map[string]int, error) {
	rows, err := s.DB.Query(ctx, `DELETE FROM media m WHERE status = 'uploading' AND created_at < now() - interval '1 day'
		RETURNING id, (SELECT coalesce(max(n) + 1, 0) FROM media_parts p WHERE p.media_id = m.id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var parts int
		if err := rows.Scan(&id, &parts); err != nil {
			return nil, err
		}
		out[id] = parts
	}
	return out, rows.Err()
}

// OrphanedMedia removes and returns up to limit finished media records older
// than 24 hours that are no longer referenced by any non-deleted post, message,
// or group chat icon.
func (s *Store) OrphanedMedia(ctx context.Context, limit int) ([]Media, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.DB.Query(ctx, `DELETE FROM media m
		WHERE m.id IN (
			SELECT m2.id FROM media m2
			WHERE m2.status <> 'uploading'
			  AND m2.created_at < now() - interval '24 hours'
			  AND NOT EXISTS (
				  SELECT 1 FROM posts p, jsonb_array_elements(p.attachments) a
				  WHERE p.deleted_at IS NULL AND a->>'mediaId' = m2.id::text
			  )
			  AND NOT EXISTS (
				  SELECT 1 FROM messages msg, jsonb_array_elements(msg.attachments) a
				  WHERE msg.deleted_at IS NULL AND a->>'mediaId' = m2.id::text
			  )
			  AND NOT EXISTS (
				  SELECT 1 FROM chats c WHERE c.icon_media_id = m2.id
			  )
			ORDER BY m2.created_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING `+mediaColumns, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Media
	for rows.Next() {
		var m Media
		if err := scanMedia(rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ── Processing ──────────────────────────────────────────────────────────

// MaxAttempts: processing a file is tried this many times, then given up.
const MaxAttempts = 3

// TakeMedia: the oldest file waiting to be processed, now this worker's for
// an hour (then another may take it). Nil when there's none.
func (s *Store) TakeMedia(ctx context.Context) (*Media, error) {
	var m Media
	err := scanMedia(s.DB.QueryRow(ctx, `UPDATE media SET processing_at = now(), attempts = attempts + 1
		WHERE id = (SELECT id FROM media WHERE status = 'processing'
			AND (processing_at IS NULL OR processing_at < now() - interval '1 hour')
			ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+mediaColumns), &m)
	if err = notFound(err); err == ErrNotFound {
		return nil, nil
	}
	return &m, err
}

// StillProcessing: the worker processing id still has it (another hour),
// so a long video isn't taken by a second worker part-way through.
func (s *Store) StillProcessing(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `UPDATE media SET processing_at = now() WHERE id = $1 AND status = 'processing'`, id)
	return err
}

// Processed: a video's stream and poster are made (the original is now
// gone), and its real size and length.
func (s *Store) Processed(ctx context.Context, id string, width, height int, duration float32, size int64) error {
	_, err := s.DB.Exec(ctx, `UPDATE media SET status = 'ready', stream = true, poster = true, original = false,
		width = nullif($2, 0), height = nullif($3, 0), duration = coalesce(nullif($4, 0), duration), size = $5,
		processing_at = NULL WHERE id = $1`, id, width, height, duration, size)
	return err
}

// ProcessingFailed: try again in five minutes, or give up (the original
// stays and plays) after MaxAttempts.
func (s *Store) ProcessingFailed(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `UPDATE media SET
		status = CASE WHEN attempts >= $2 THEN 'failed' ELSE status END,
		processing_at = CASE WHEN attempts >= $2 THEN NULL ELSE now() - interval '55 minutes' END
		WHERE id = $1`, id, MaxAttempts)
	return err
}

// Unprocessed: nothing to process: ready as it is.
func (s *Store) Unprocessed(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `UPDATE media SET status = 'ready', processing_at = NULL WHERE id = $1`, id)
	return err
}

// HandBack: a worker stopped part-way; another can take it now (and it
// doesn't count as a try).
func (s *Store) HandBack(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `UPDATE media SET processing_at = NULL, attempts = greatest(attempts - 1, 0)
		WHERE id = $1 AND status = 'processing'`, id)
	return err
}

// SetPlaceholder: a picture's ThumbHash ("" if it couldn't be made).
func (s *Store) SetPlaceholder(ctx context.Context, id, hash string) error {
	_, err := s.DB.Exec(ctx, `UPDATE media SET placeholder = $2 WHERE id = $1`, id, hash)
	return err
}

// SetWaveform: a voice message's waveform (empty if it couldn't be made), and
// its length if it didn't have one (recordings made in a browser often don't
// say).
func (s *Store) SetWaveform(ctx context.Context, id string, levels []float32, seconds float64) error {
	if levels == nil {
		levels = []float32{}
	}
	_, err := s.DB.Exec(ctx, `UPDATE media SET waveform = $2,
		duration = coalesce(duration, nullif($3, 0)::real) WHERE id = $1`, id, levels, seconds)
	return err
}
