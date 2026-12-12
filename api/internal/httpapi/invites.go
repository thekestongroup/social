package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/thekestongroup/social/api/internal/store"
)

func (a *API) serverInvites(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverAdmin(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	list, err := a.st.ServerInvites(r.Context(), s.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) createServerInvite(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverAdmin(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	var in struct {
		MaxUses        int `json:"maxUses"`
		ExpiresInHours int `json:"expiresInHours"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &in) {
		return
	}
	if in.MaxUses < 0 || in.MaxUses > 10000 {
		invalid(w, "badRequest", "Max uses must be between 0 and 10,000.")
		return
	}
	if in.ExpiresInHours < 0 || in.ExpiresInHours > 24*365 {
		invalid(w, "badRequest", "Expiry must be within a year.")
		return
	}
	var expiresAt *time.Time
	if in.ExpiresInHours > 0 {
		t := time.Now().UTC().Add(time.Duration(in.ExpiresInHours) * time.Hour)
		expiresAt = &t
	}
	inv, err := a.st.CreateServerInvite(r.Context(), s.ID, c.user.ID, in.MaxUses, expiresAt)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}

func (a *API) revokeServerInvite(w http.ResponseWriter, r *http.Request, c *caller) {
	s, ok := a.serverAdmin(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	if err := a.st.RevokeServerInvite(r.Context(), s.ID, r.PathValue("code")); err != nil {
		storeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) invitePreview(w http.ResponseWriter, r *http.Request, c *caller) {
	p, err := a.st.ServerInvitePreview(r.Context(), r.PathValue("code"), c.user.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			problem(w, http.StatusNotFound, "not_found", "inviteInvalid", "This invite link isn't valid or has expired.", nil)
			return
		}
		serverError(w, r, err)
		return
	}
	if p.Server.OrganisationID != c.org.ID {
		forbidden(w, "inviteOrgOnly", "This invite link belongs to another organisation.")
		return
	}
	p.Server.Channels = nil
	writeJSON(w, http.StatusOK, p)
}

func (a *API) joinByInvite(w http.ResponseWriter, r *http.Request, c *caller) {
	serverID, err := a.st.RedeemServerInvite(r.Context(), r.PathValue("code"), c.user.ID, c.org.ID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			problem(w, http.StatusNotFound, "not_found", "inviteInvalid", "This invite link isn't valid or has expired.", nil)
		case errors.Is(err, store.ErrForbidden):
			forbidden(w, "inviteOrgOnly", "This invite link belongs to another organisation.")
		default:
			serverError(w, r, err)
		}
		return
	}
	a.publishServer(r.Context(), serverID)
	a.writeServer(w, r, c, serverID, http.StatusOK)
}
