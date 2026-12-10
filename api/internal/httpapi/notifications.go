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

// PUT /api/servers/{id}/notifications {notify}: what you're told about a
// server you're in: "all" (every message), "mentions" or "none".
func (a *API) setServerNotify(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Notify string `json:"notify"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Notify != "all" && in.Notify != "mentions" && in.Notify != "none" {
		invalid(w, "notify", "Choose all, mentions or none.")
		return
	}
	if err := a.st.SetServerNotify(r.Context(), r.PathValue("id"), c.user.ID, in.Notify); err != nil {
		storeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/channels/{id}/read: you've opened a channel; its notifications
// (new messages, mentions, replies, reactions there) have been seen.
func (a *API) readChannel(w http.ResponseWriter, r *http.Request, c *caller) {
	ch, _, ok := a.channelFor(w, r, c)
	if !ok {
		return
	}
	if err := a.st.ReadNotifications(r.Context(), c.user.ID, "channel-"+ch.ID); err != nil {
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
