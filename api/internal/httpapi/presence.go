package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/thekestongroup/social/api/internal/live"
	"github.com/thekestongroup/social/api/internal/store"
)

// ── Online, away and last seen ──────────────────────────────────────────

// active: the caller has Keston Social open. Coming online tells the people
// they chat with, so their dot goes green straight away.
func (a *API) active(ctx context.Context, c *caller) {
	was, err := a.st.Active(ctx, c.user.ID)
	if err != nil {
		slog.Warn("presence", "user", c.user.ID, "error", err)
		return
	}
	if !was {
		a.presenceChanged(ctx, c)
	}
}

// inactiveSoon: the caller's stream closed. Unless they've the app open
// again shortly (a reconnect with a new token, another tab), they're offline.
func (a *API) inactiveSoon(c *caller) {
	go func() {
		time.Sleep(5 * time.Second)
		if a.hub.Connected(c.user.ID) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.st.Offline(ctx, c.user.ID); err != nil {
			slog.Warn("presence", "user", c.user.ID, "error", err)
			return
		}
		a.presenceChanged(ctx, c)
	}()
}

func (a *API) presenceChanged(ctx context.Context, c *caller) {
	if c.user.SharesPresence() == store.LastSeenNoOne {
		return
	}
	ids, err := a.st.Contacts(ctx, c.user.ID)
	if err != nil || len(ids) == 0 {
		return
	}
	a.hub.Publish(ctx, live.Event{To: ids, Type: "presence", UserID: c.user.ID})
}

// POST /api/me/presence: this device is in use (shown, with input in the
// last few minutes), sent every 25 seconds while it is. Online while any of
// their devices is; open but none in use for a little over a minute: away.
// (An old app's {away: true} is ignored: one device can't speak for all.)
func (a *API) setPresence(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Away bool `json:"away"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !in.Away {
		was, err := a.st.InUse(r.Context(), c.user.ID)
		if err != nil {
			serverError(w, r, err)
			return
		}
		if !was {
			a.presenceChanged(r.Context(), c)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/presence?ids=a,b,c: [{userId, status: online|away|offline,
// lastSeen?}] for those the caller may see (others are left out).
func (a *API) presence(w http.ResponseWriter, r *http.Request, c *caller) {
	var ids []string
	for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if id = strings.TrimSpace(id); id != "" && len(id) == 36 {
			ids = append(ids, id)
		}
	}
	if len(ids) > 200 {
		ids = ids[:200]
	}
	list, err := a.st.PresenceOf(r.Context(), c.user, ids)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
