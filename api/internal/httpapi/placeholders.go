package httpapi

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/thekestongroup/social/api/internal/media"
	"github.com/thekestongroup/social/api/internal/store"
)

// ── Blurry placeholders ─────────────────────────────────────────────────

// A ThumbHash for each picture and video poster (media.Placeholder), made
// when a picture's uploaded, or the first time an older one's shown.

var (
	placeholdersMaking sync.Map // media ID → struct{}: being made
	placeholderSlots   = make(chan struct{}, 2)
)

// The biggest file a placeholder's made from (bigger ones go without).
const placeholderMaxBytes = 40 << 20

// makePlaceholder: in the background, once at a time per file, a few at a time.
func (a *API) makePlaceholder(m *store.Media) {
	key := m.ID
	switch {
	case m.Kind == "image" && m.ContentType != "image/gif":
	case m.Kind == "video" && m.Poster:
		key = m.ID + "/poster.jpg"
	default:
		return
	}
	if _, busy := placeholdersMaking.LoadOrStore(m.ID, struct{}{}); busy {
		return
	}
	go func() {
		defer placeholdersMaking.Delete(m.ID)
		placeholderSlots <- struct{}{}
		defer func() { <-placeholderSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		hash := ""
		if body, err := a.files.Get(ctx, key, nil); err == nil {
			b, err := io.ReadAll(io.LimitReader(body, placeholderMaxBytes+1))
			body.Close()
			if err == nil && len(b) <= placeholderMaxBytes {
				if h, err := media.Placeholder(b); err == nil {
					hash = h
				} else {
					slog.Info("placeholder", "media", m.ID, "error", err)
				}
			}
		} else {
			// Not there (yet): try again another time.
			slog.Warn("placeholder", "media", m.ID, "error", err)
			return
		}
		if err := a.st.SetPlaceholder(ctx, m.ID, hash); err != nil {
			slog.Warn("placeholder", "media", m.ID, "error", err)
		}
	}()
}
