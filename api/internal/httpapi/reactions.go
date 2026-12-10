package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/thekestongroup/social/api/internal/store"
	"github.com/thekestongroup/social/api/internal/text"
)

// ── Reactions ────────────────────────────────────────────────────────────
//
//	PUT    /api/messages/{id}/reactions/{emoji}   react
//	DELETE /api/messages/{id}/reactions/{emoji}   take it back
//	PUT    /api/posts/{id}/reactions/{emoji}
//	DELETE /api/posts/{id}/reactions/{emoji}
//	GET    /api/me/reactions                      the ones they use most
//
// Each answers with the reactions now. Messages tell everyone in the chat
// or server (a "message" event, so they fetch it again).

// reactions: best effort (none if it can't tell).
func (a *API) reactions(ctx context.Context, on store.ReactionsOn, ids []string, viewer string) map[string][]store.Reaction {
	out, err := a.st.Reactions(ctx, on, ids, viewer)
	if err != nil {
		slog.WarnContext(ctx, "reactions", "error", err)
	}
	return out
}

func nonNilReactions(r []store.Reaction) []store.Reaction {
	if r == nil {
		return []store.Reaction{}
	}
	return r
}

func reactionEmoji(w http.ResponseWriter, r *http.Request) (string, bool) {
	e := r.PathValue("emoji")
	if !text.Emoji(e) {
		invalid(w, "reactionEmoji", "React with an emoji.")
		return "", false
	}
	return e, true
}

func (a *API) react(w http.ResponseWriter, r *http.Request, c *caller, on store.ReactionsOn, id, emoji string) bool {
	// Their organisation may limit them to a set list (taking one back is fine).
	if r.Method == http.MethodPut && !c.user.Abilities.MayReact(emoji) {
		invalid(w, "reactionNotAllowed", "Your organisation doesn't allow that reaction.")
		return false
	}
	err := a.st.React(r.Context(), on, id, c.user.ID, emoji, r.Method == http.MethodPut)
	if errors.Is(err, store.ErrTooMany) {
		invalid(w, "tooManyReactions", "That has as many different reactions as it can have.")
		return false
	}
	if err != nil {
		serverError(w, r, err)
		return false
	}
	return true
}

// favouriteReactions: the emoji they react with most (up to 8), for the
// picker's quick row.
func (a *API) favouriteReactions(w http.ResponseWriter, r *http.Request, c *caller) {
	list, err := a.st.FavouriteReactions(r.Context(), c.user.ID, 8)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) reactToMessage(w http.ResponseWriter, r *http.Request, c *caller) {
	emoji, ok := reactionEmoji(w, r)
	if !ok {
		return
	}
	m, _, e, ok := a.messageFor(w, r, c)
	if !ok {
		return
	}
	if m.Deleted {
		storeError(w, r, store.ErrNotFound)
		return
	}
	if !a.react(w, r, c, store.OnMessages, m.ID, emoji) {
		return
	}
	a.hub.Publish(r.Context(), e)
	a.notifyReaction(r.Context(), c, m, emoji, r.Method == http.MethodPut)
	writeJSON(w, http.StatusOK, nonNilReactions(a.reactions(r.Context(), store.OnMessages, []string{m.ID}, c.user.ID)[m.ID]))
}

func (a *API) reactToPost(w http.ResponseWriter, r *http.Request, c *caller) {
	emoji, ok := reactionEmoji(w, r)
	if !ok {
		return
	}
	p, err := a.st.Post(r.Context(), c.viewer(), r.PathValue("id"))
	if err != nil {
		storeError(w, r, err)
		return
	}
	if !a.react(w, r, c, store.OnPosts, p.ID, emoji) {
		return
	}
	writeJSON(w, http.StatusOK, nonNilReactions(a.reactions(r.Context(), store.OnPosts, []string{p.ID}, c.user.ID)[p.ID]))
}
