package store

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// ── Voice messages: the parts each person has listened to ───────────────

// Span: part of a recording, [start, end] in seconds.
type Span [2]float64

// MaxSpans: how many separate parts are kept for one person and recording.
// Skipping about more than this is rare; past it, the nearest parts are
// joined (so a little that wasn't heard may count as heard).
const MaxSpans = 32

// MaxListenSeconds: nothing past this is kept (a voice message is far shorter).
const MaxListenSeconds = 6 * 60 * 60

// JoinSpans: spans sorted, kept within [0, MaxListenSeconds], rounded to a
// tenth of a second, overlapping or touching ones joined, and at most MaxSpans.
func JoinSpans(in []Span) []Span {
	out := make([]Span, 0, len(in))
	for _, s := range in {
		a, b := clampSecond(s[0]), clampSecond(s[1])
		if b-a >= 0.05 {
			out = append(out, Span{a, b})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	joined := out[:0]
	for _, s := range out {
		if n := len(joined); n > 0 && s[0] <= joined[n-1][1]+0.25 {
			joined[n-1][1] = math.Max(joined[n-1][1], s[1])
			continue
		}
		joined = append(joined, s)
	}
	// Too many: join the two with the smallest gap between them, until few enough.
	for len(joined) > MaxSpans {
		best := 0
		for i := 1; i < len(joined)-1; i++ {
			if joined[i+1][0]-joined[i][1] < joined[best+1][0]-joined[best][1] {
				best = i
			}
		}
		joined[best][1] = joined[best+1][1]
		joined = append(joined[:best+1], joined[best+2:]...)
	}
	return joined
}

func clampSecond(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	return math.Round(math.Min(v, MaxListenSeconds)*10) / 10
}

// Listen: how much of a voice message someone has heard.
type Listen struct {
	MessageID string    `json:"-"`
	MediaID   string    `json:"mediaId"`
	UserID    string    `json:"userId"`
	Ranges    []Span    `json:"ranges"`
	Position  float64   `json:"position"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// SaveListen adds spans to what userID has heard of a voice message, and
// where they are. It returns everything they've heard now.
func (s *Store) SaveListen(ctx context.Context, messageID, mediaID, userID string, spans []Span, position float64) ([]Span, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var had []Span
	err = tx.QueryRow(ctx, `SELECT ranges FROM voice_listens WHERE message_id = $1 AND media_id = $2 AND user_id = $3 FOR UPDATE`,
		messageID, mediaID, userID).Scan(&had)
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	all := JoinSpans(append(had, spans...))
	b, _ := json.Marshal(all)
	if _, err := tx.Exec(ctx, `INSERT INTO voice_listens (message_id, media_id, user_id, ranges, position, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (message_id, media_id, user_id) DO UPDATE SET ranges = $4, position = $5, updated_at = now()`,
		messageID, mediaID, userID, b, clampSecond(position)); err != nil {
		return nil, err
	}
	return all, tx.Commit(ctx)
}

// Listens on these messages that viewer may see: their own always, and
// others' when both have read receipts on (like ChatReads). By message ID.
func (s *Store) Listens(ctx context.Context, messageIDs []string, viewerID string) (map[string][]Listen, error) {
	out := map[string][]Listen{}
	if len(messageIDs) == 0 {
		return out, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT l.message_id::text, l.media_id::text, l.user_id::text, l.ranges, l.position, l.updated_at
		FROM voice_listens l JOIN users u ON u.id = l.user_id JOIN organisations o ON o.id = u.organisation_id
		WHERE l.message_id = ANY($1::uuid[])
			AND (l.user_id = $2 OR (CASE WHEN o.personal THEN u.read_receipts ELSE u.org_receipts END
				AND EXISTS (SELECT 1 FROM users v JOIN organisations vo ON vo.id = v.organisation_id
					WHERE v.id = $2 AND CASE WHEN vo.personal THEN v.read_receipts ELSE v.org_receipts END)))
		ORDER BY l.updated_at`, messageIDs, viewerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l Listen
		if err := rows.Scan(&l.MessageID, &l.MediaID, &l.UserID, &l.Ranges, &l.Position, &l.UpdatedAt); err != nil {
			return nil, err
		}
		out[l.MessageID] = append(out[l.MessageID], l)
	}
	return out, rows.Err()
}

// WithReceipts: those of ids whose read receipts are on.
func (s *Store) WithReceipts(ctx context.Context, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return []string{}, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT u.id::text FROM users u JOIN organisations o ON o.id = u.organisation_id
		WHERE u.id = ANY($1::uuid[]) AND CASE WHEN o.personal THEN u.read_receipts ELSE u.org_receipts END`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
