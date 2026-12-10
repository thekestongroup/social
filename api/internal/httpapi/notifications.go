package httpapi

import (
	"net/http"

	"github.com/thekestongroup/social/api/internal/live"
)

// ── The bell: new messages, mentions, replies and reactions ─────────────

// GET /api/notifications: your latest 50, newest first. Each one's data is
// what your devices were sent (who, where, the text, the emoji), for the
// app to word in your language.
func (a *API) notifications(w http.ResponseWriter, r *http.Request, c *caller) {
	list, err := a.st.Notifications(r.Context(), c.user.ID, 50)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNilList(list))
}

// POST /api/notifications/read: you've opened the bell (all seen).
func (a *API) readNotifications(w http.ResponseWriter, r *http.Request, c *caller) {
	if err := a.st.ReadNotifications(r.Context(), c.user.ID, ""); err != nil {
		serverError(w, r, err)
		return
	}
	a.hub.Publish(r.Context(), live.Event{To: []string{c.user.ID}, Type: "notification"})
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/notifications: Clear all.
func (a *API) clearNotifications(w http.ResponseWriter, r *http.Request, c *caller) {
	if err := a.st.ClearNotifications(r.Context(), c.user.ID); err != nil {
		serverError(w, r, err)
		return
	}
	a.hub.Publish(r.Context(), live.Event{To: []string{c.user.ID}, Type: "notification"})
	w.WriteHeader(http.StatusNoContent)
}

func nonNilList[T any](l []T) []T {
	if l == nil {
		return []T{}
	}
	return l
}
