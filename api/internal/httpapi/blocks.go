package httpapi

import (
	"net/http"

	"github.com/thekestongroup/social/api/internal/store"
)

func (a *API) blocks(w http.ResponseWriter, r *http.Request, c *caller) {
	users, err := a.st.BlockedUsers(r.Context(), c.user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	for i := range users {
		users[i].ShowEmailTo(c.user, c.org.Personal)
	}
	writeJSON(w, http.StatusOK, users)
}

func (a *API) block(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	if id == c.user.ID {
		invalid(w, "blockYourself", "You can't block yourself.")
		return
	}
	if _, err := a.st.User(r.Context(), id); err != nil {
		storeError(w, r, err)
		return
	}
	if err := a.st.Block(r.Context(), c.user.ID, id, in.On); err != nil {
		serverError(w, r, err)
		return
	}
	if !in.On {
		writeJSON(w, http.StatusOK, map[string]any{"blocked": false})
		return
	}
	// If blocking someone, verify they're visible or just allow blocking by ID so
	// anyone encountered in a group/post can always be blocked cleanly.
	_ = store.ErrNotFound
	writeJSON(w, http.StatusOK, map[string]any{"blocked": true})
}
