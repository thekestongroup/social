package httpapi

import (
	"net/http"

	"github.com/thekestongroup/social/api/internal/text"
)

// PUT /api/me/preferences {autoContinueVoice?, doubleTapReaction?}: their own
// choices for how the app works, whatever kind of account. What's given
// changes; returns them all.
func (a *API) setPreferences(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		AutoContinueVoice *bool   `json:"autoContinueVoice"`
		DoubleTapReaction *string `json:"doubleTapReaction"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.DoubleTapReaction != nil && !text.Emoji(*in.DoubleTapReaction) {
		invalid(w, "reactionEmoji", "React with an emoji.")
		return
	}
	if in.AutoContinueVoice != nil {
		if err := a.st.SetAutoContinueVoice(r.Context(), c.user.ID, *in.AutoContinueVoice); err != nil {
			serverError(w, r, err)
			return
		}
	}
	if in.DoubleTapReaction != nil {
		if err := a.st.SetDoubleTapReaction(r.Context(), c.user.ID, *in.DoubleTapReaction); err != nil {
			serverError(w, r, err)
			return
		}
	}
	p, err := a.st.Preferences(r.Context(), c.user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
