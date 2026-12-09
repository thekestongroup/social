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
