package httpapi

import (
	"net/http"

	"github.com/thekestongroup/social/api/internal/linkpreview"
)

func (a *API) linkPreview(w http.ResponseWriter, r *http.Request, _ *caller) {
	u, err := linkpreview.ValidateURL(r.URL.Query().Get("url"))
	if err != nil {
		invalid(w, "badRequest", "That isn't a valid web address.")
		return
	}
	if cached, err := a.st.LinkPreview(r.Context(), u.String()); err == nil {
		if cached.Empty() {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, cached)
		return
	}
	p, err := a.previewer.Fetch(r.Context(), u.String())
	if err != nil || p.Empty() {
		// Cache misses briefly too so bad or un-unfurlable URLs aren't retried
		// on every scroll.
		_ = a.st.SaveLinkPreview(r.Context(), linkpreview.Preview{URL: u.String()})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_ = a.st.SaveLinkPreview(r.Context(), p)
	writeJSON(w, http.StatusOK, p)
}
