package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"

	"github.com/thekestongroup/social/api/internal/store"
)

// ── Voice messages: who's heard how much ────────────────────────────────
//
//	PUT /api/messages/{id}/listens/{mediaId}   {ranges, position, playing, rate}
//
// The listener's app calls it about once a second while a voice message
// plays (and when it pauses, seeks or ends). The parts heard are saved and
// come back with the message. The others in the chat or server see them,
// and the listener's position live (a "listen" event), the way they see read
// receipts: only when both have read receipts on.

// listens: best effort (none if it can't tell).
func (a *API) listens(ctx context.Context, messageIDs []string, viewer string) map[string][]store.Listen {
	out, err := a.st.Listens(ctx, messageIDs, viewer)
	if err != nil {
		slog.WarnContext(ctx, "listens", "error", err)
	}
	return out
}

type listenUpdate struct {
	Ranges   []store.Span `json:"ranges"`
	Position float64      `json:"position"`
	Playing  bool         `json:"playing"`
	Rate     float64      `json:"rate"`
}

func (a *API) listenToMessage(w http.ResponseWriter, r *http.Request, c *caller) {
	var in listenUpdate
	if !readJSON(w, r, &in) {
		return
	}
	// The app sends what's heard since it last said, so a few parts at most.
	if len(in.Ranges) > 4*store.MaxSpans {
		invalid(w, "tooManyRanges", "That's too many parts of the recording.")
		return
	}
	m, _, e, ok := a.messageFor(w, r, c)
	if !ok {
		return
	}
	mediaID := r.PathValue("mediaId")
	if m.Deleted || !hasVoice(m.Attachments, mediaID) {
		storeError(w, r, store.ErrNotFound)
		return
	}
	ranges, err := a.st.SaveListen(r.Context(), m.ID, mediaID, c.user.ID, in.Ranges, in.Position)
	if err != nil {
		serverError(w, r, err)
		return
	}

	// Live: to their own other devices, and to the others in the chat or
	// server whose read receipts are on, if theirs are.
	to := []string{c.user.ID}
	if c.user.SendsReceipts() {
		if ids, err := a.st.WithReceipts(r.Context(), others(e.To, c.user.ID)); err == nil {
			to = append(to, ids...)
		}
	}
	position := math.Max(0, math.Min(in.Position, store.MaxListenSeconds))
	rate := in.Rate
	if rate < 0.25 || rate > 4 {
		rate = 1
	}
	e.Type, e.To = "listen", to
	e.UserID, e.UserName = c.user.ID, c.user.Name
	e.MediaID, e.Position, e.Playing, e.Rate = mediaID, &position, in.Playing, rate
	e.Ranges = make([][2]float64, len(ranges))
	for i, s := range ranges {
		e.Ranges[i] = s
	}
	a.hub.Publish(r.Context(), e)
	writeJSON(w, http.StatusOK, map[string]any{"ranges": ranges})
}

// hasVoice: the message has this voice message attached.
func hasVoice(raw json.RawMessage, mediaID string) bool {
	var list []attachment
	if mediaID == "" || json.Unmarshal(raw, &list) != nil {
		return false
	}
	for _, at := range list {
		if at.Kind == "voice" && at.MediaID == mediaID {
			return true
		}
	}
	return false
}
