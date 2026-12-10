package httpapi

import "net/http"

// PUT /api/me/preferences {autoContinueVoice?}: their own choices for how
// the app works, whatever kind of account. What's given changes; returns
// them all.
func (a *API) setPreferences(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		AutoContinueVoice *bool `json:"autoContinueVoice"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.AutoContinueVoice != nil {
		if err := a.st.SetAutoContinueVoice(r.Context(), c.user.ID, *in.AutoContinueVoice); err != nil {
			serverError(w, r, err)
			return
		}
	}
	on, err := a.st.AutoContinueVoice(r.Context(), c.user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"autoContinueVoice": on})
}
