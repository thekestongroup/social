package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/thekestongroup/social/api/internal/store"
)

// ── Privacy (personal accounts) ─────────────────────────────────────────

// GET /api/me/privacy: {mentions: no_one|friends|friends_of_friends|everyone,
// lastSeen: no_one|friends|everyone, readReceipts, personal}. In an
// organisation, lastSeen and readReceipts are what its settings say.
func (a *API) privacy(w http.ResponseWriter, r *http.Request, c *caller) {
	v, err := a.st.Mentions(r.Context(), c.user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mentions": v, "lastSeen": c.user.SharesPresence(),
		"readReceipts": c.user.SendsReceipts(), "personal": c.org.Personal})
}

// PUT /api/me/privacy {mentions?, lastSeen?, readReceipts?}: what's given
// changes. Personal accounts only: in an organisation, it decides.
func (a *API) setPrivacy(w http.ResponseWriter, r *http.Request, c *caller) {
	if !c.org.Personal {
		forbidden(w, "personalOnly", "Your organisation decides this.")
		return
	}
	var in struct {
		Mentions     *string `json:"mentions"`
		LastSeen     *string `json:"lastSeen"`
		ReadReceipts *bool   `json:"readReceipts"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Mentions != nil && !store.ValidMentions(*in.Mentions) {
		invalid(w, "badRequest", "mentions is no_one, friends, friends_of_friends or everyone.")
		return
	}
	if in.LastSeen != nil && !store.ValidLastSeen(*in.LastSeen) {
		invalid(w, "badRequest", "lastSeen is no_one, friends or everyone.")
		return
	}
	if in.Mentions != nil {
		if err := a.st.SetMentions(r.Context(), c.user.ID, *in.Mentions); err != nil {
			serverError(w, r, err)
			return
		}
	}
	if in.LastSeen != nil {
		if err := a.st.SetLastSeen(r.Context(), c.user.ID, *in.LastSeen); err != nil {
			serverError(w, r, err)
			return
		}
		c.user.LastSeen = *in.LastSeen
	}
	if in.ReadReceipts != nil {
		if err := a.st.SetReadReceipts(r.Context(), c.user.ID, *in.ReadReceipts); err != nil {
			serverError(w, r, err)
			return
		}
		c.user.ReadReceipts = *in.ReadReceipts
	}
	a.privacy(w, r, c)
}

// ── Nicknames ───────────────────────────────────────────────────────────

// Nicknames live in Keston ID, so they're the same in every Keston app (and,
// in time, Keston's emails). These pass them through, with the caller's own
// token.

// GET /api/nicknames: [{userId, nickname}].
func (a *API) nicknames(w http.ResponseWriter, r *http.Request, c *caller) {
	var list []map[string]string
	if err := a.idGet(r, "/v1/me/nicknames", &list); err != nil {
		problem(w, http.StatusServiceUnavailable, "unavailable", "idUnavailable", "We couldn't reach Keston ID. Try again in a moment.", nil)
		return
	}
	if list == nil {
		list = []map[string]string{}
	}
	writeJSON(w, http.StatusOK, list)
}

// PUT /api/nicknames/{id} {nickname} ("": take it off). Only for someone the
// caller can see.
func (a *API) setNickname(w http.ResponseWriter, r *http.Request, c *caller) {
	id := r.PathValue("id")
	if _, ok, err := a.visibleUser(r, c, id); err != nil || !ok {
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			serverError(w, r, err)
			return
		}
		problem(w, http.StatusNotFound, "not_found", "noOne", "There's no one here.", nil)
		return
	}
	var in struct {
		Nickname string `json:"nickname"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPut, a.idURL+"/v1/me/nicknames/"+id, bytes.NewReader(b))
	if err != nil {
		serverError(w, r, err)
		return
	}
	req.Header.Set("Authorization", r.Header.Get("Authorization"))
	req.Header.Set("Content-Type", "application/json")
	forwardClient(req, r)
	res, err := a.client.Do(req)
	if err != nil {
		problem(w, http.StatusServiceUnavailable, "unavailable", "idUnavailable", "We couldn't reach Keston ID. Try again in a moment.", nil)
		return
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusOK:
		var out map[string]string
		_ = json.NewDecoder(res.Body).Decode(&out)
		writeJSON(w, http.StatusOK, out)
	case res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnprocessableEntity:
		invalid(w, "nicknameTooLong", "Nicknames can be up to 64 characters.")
	default:
		problem(w, http.StatusBadGateway, "unavailable", "idUnavailable", "We couldn't reach Keston ID. Try again in a moment.", nil)
	}
}
