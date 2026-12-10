package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/thekestongroup/social/api/internal/push"
	"github.com/thekestongroup/social/api/internal/store"
)

// ── Notifications (Web Push) ────────────────────────────────────────────

// GET /api/push: {publicKey} to subscribe with ("" when notifications
// aren't set up here).
func (a *API) pushKey(w http.ResponseWriter, r *http.Request, c *caller) {
	writeJSON(w, http.StatusOK, map[string]string{"publicKey": a.push.PublicKey()})
}

// POST /api/push/subscriptions {endpoint, keys: {p256dh, auth}}: notifications
// on for this device (the browser's PushSubscription, as JSON).
func (a *API) subscribePush(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u, err := url.Parse(in.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(in.Endpoint) > 2000 || in.Keys.P256dh == "" || in.Keys.Auth == "" ||
		len(in.Keys.P256dh) > 200 || len(in.Keys.Auth) > 100 {
		invalid(w, "badRequest", "That isn't a push subscription.")
		return
	}
	if err := a.st.SavePush(r.Context(), store.PushSubscription{Endpoint: in.Endpoint, UserID: c.user.ID,
		P256dh: in.Keys.P256dh, Auth: in.Keys.Auth}); err != nil {
		serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/push/subscriptions {endpoint}: notifications off for this device.
func (a *API) unsubscribePush(w http.ResponseWriter, r *http.Request, c *caller) {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := a.st.DeletePush(r.Context(), in.Endpoint, c.user.ID); err != nil {
		serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// What a message says, for a notification: its text (shortened), or what
// it sent instead.
func preview(m *store.Message) (text, attachment string) {
	text = strings.Join(strings.Fields(m.Body), " ")
	if r := []rune(text); len(r) > 140 {
		text = string(r[:139]) + "…"
	}
	if text == "" {
		var att []struct {
			Kind string `json:"kind"`
		}
		_ = json.Unmarshal(m.Attachments, &att)
		attachment = "picture"
		if len(att) > 0 && att[0].Kind != "" && att[0].Kind != "image" {
			attachment = att[0].Kind
		}
	}
	return text, attachment
}

var attachmentWords = map[string]string{"picture": "Sent a picture", "video": "Sent a video", "voice": "Sent a voice message", "gif": "Sent a GIF"}

func englishText(text, attachment string) string {
	if text != "" {
		return text
	}
	if w, ok := attachmentWords[attachment]; ok {
		return w
	}
	return attachmentWords["picture"]
}

// notifyChat: everyone else in the chat who hasn't read a new message within
// a few seconds (push.ReadWithin); those it mentions are told about it as a
// message, like any other.
func (a *API) notifyChat(ctx context.Context, c *caller, chatID string, m *store.Message, memberIDs []string) {
	if a.push == nil {
		return
	}
	ch, err := a.st.Chat(ctx, chatID, c.user.ID)
	if err != nil {
		return
	}
	text, att := preview(m)
	n := push.Notification{Kind: "message", From: c.user.Name, Text: text, Attachment: att,
		Title: c.user.Name, Body: englishText(text, att), URL: "/messages/" + chatID, Tag: "chat-" + chatID,
		Icon: c.user.Picture}
	if ch.IsGroup {
		n.Where = ch.Name
		if n.Where != "" {
			n.Title = n.Where
			n.Body = c.user.Name + ": " + n.Body
		}
	}
	a.push.SendUnread(chatID, m.CreatedAt, uniqueIDs(memberIDs, c.user.ID), n)
}

// notifyMentions: those a channel message or a post mentions.
func (a *API) notifyMentions(c *caller, ids []string, where, text, url, tag string) {
	if a.push == nil || len(ids) == 0 {
		return
	}
	title := c.user.Name + " mentioned you"
	if where != "" {
		title += " in " + where
	}
	a.push.Send(uniqueIDs(ids, c.user.ID), push.Notification{Kind: "mention", From: c.user.Name, Where: where, Text: text,
		Title: title, Body: text, URL: url, Tag: tag, Icon: c.user.Picture})
}

func intersect(a, b []string) []string {
	in := map[string]bool{}
	for _, id := range b {
		in[id] = true
	}
	var out []string
	for _, id := range a {
		if in[id] {
			out = append(out, id)
		}
	}
	return out
}

// canSeePost: those of ids who can see a post: anyone, if it's public;
// otherwise those in its organisation.
func (a *API) canSeePost(ctx context.Context, ids []string, public bool, orgID string) []string {
	if public {
		return ids
	}
	var out []string
	for _, id := range ids {
		if u, err := a.st.User(ctx, id); err == nil && u.OrganisationID == orgID {
			out = append(out, id)
		}
	}
	return out
}
